package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type householdRepo struct{ BaseRepository }

func NewHousehold(pool *pgxpool.Pool) repository.HouseholdRepository {
	return &householdRepo{NewBaseRepository(pool)}
}

const attributable = ` NOT t.deleted AND t.transfer_account_id IS NULL AND t.transfer_transaction_id IS NULL
 AND NOT EXISTS (SELECT FROM budgets b WHERE b.id=t.budget_id AND b.metadata->>'startingBalPayeeId'=t.payee_id::text)`

func (r *householdRepo) Get(ctx context.Context, budget uuid.UUID, id *uuid.UUID) (model.Household, error) {
	h := model.Household{People: []model.Person{}, Accounts: []model.HouseholdAccount{}}
	people, err := queryList(ctx, r, byName[model.Person], `
 SELECT p.id,p.name,coalesce(m.role='owner',false) AS owner,p.user_id,p.automatic
 FROM budget_people p LEFT JOIN budget_members m USING(budget_id,user_id)
 WHERE p.budget_id=$1 ORDER BY 3 DESC,p.name,p.id`, budget)
	if err != nil {
		return h, err
	}
	h.People = people
	if id != nil {
		h.Attribution, err = queryOne(ctx, r, byName[model.Attribution], `
 SELECT t.version,t.attribution_type AS type,t.person_id,coalesce(t.attribution_source,'') AS source,t.amount>0 AS income
 FROM transactions t WHERE t.budget_id=$1 AND t.id=$2 AND`+attributable, budget, *id)
		return h, orNotFound(err, nil)
	}
	accounts, err := queryList(ctx, r, byName[model.HouseholdAccount], `
 SELECT a.id AS account_id,a.name,a.ownership_version AS version,
 ARRAY(SELECT person_id FROM account_owners WHERE budget_id=$1 AND account_id=a.id ORDER BY person_id) AS owners,
 CASE WHEN a.ownership_version=0 THEN (SELECT count(*) FROM transactions t WHERE t.budget_id=$1 AND t.account_id=a.id
 AND t.attribution_source IS NULL AND`+attributable+`) ELSE 0 END AS eligible
 FROM accounts a WHERE a.budget_id=$1 AND NOT a.deleted ORDER BY a.closed,a.name,a.id`, budget)
	if err != nil {
		return h, err
	}
	h.Accounts = accounts
	return h, nil
}

func (r *householdRepo) AddPerson(ctx context.Context, budget uuid.UUID, name string) error {
	return r.execOne(ctx, repository.ErrAuditConflict, `INSERT INTO budget_people(budget_id,name)
 SELECT $1,$2 WHERE NOT EXISTS(SELECT FROM budget_people WHERE budget_id=$1 AND lower(name)=lower($2))`, budget, name)
}

// SetOwners runs inside one audited transaction for the whole confirmation.
func (r *householdRepo) SetOwners(ctx context.Context, op model.AuditOperation, a model.Ownership) error {
	before, err := queryValue[[]uuid.UUID](ctx, r, `UPDATE accounts SET ownership_version=ownership_version+1,updated_at=now()
 WHERE budget_id=$1 AND id=$2 AND NOT deleted AND ownership_version=$3
 AND (SELECT count(*) FROM budget_people WHERE budget_id=$1 AND id=ANY($4::uuid[]))=cardinality($4)
 RETURNING ARRAY(SELECT person_id FROM account_owners WHERE budget_id=$1 AND account_id=$2 ORDER BY person_id)`,
		op.BudgetID, a.AccountID, a.Version, a.Owners)
	if err != nil {
		return orNotFound(err, repository.ErrAuditConflict)
	}
	if err = r.exec(ctx, "DELETE FROM account_owners WHERE budget_id=$1 AND account_id=$2", op.BudgetID, a.AccountID); err != nil {
		return err
	}
	if err = r.exec(ctx, "INSERT INTO account_owners(budget_id,account_id,person_id) SELECT $1,$2,unnest($3::uuid[])", op.BudgetID, a.AccountID, a.Owners); err != nil {
		return err
	}
	// Keep one event per transaction for conflict detection but send only the
	// account summary to the history feed, even for years of imported entries.
	var count int64
	if a.Version == 0 && len(a.Owners) == 1 {
		tag, err := r.Executor(ctx).Exec(ctx, `UPDATE transactions t SET person_id=$3,attribution_type='INDIVIDUAL',attribution_source='ACCOUNT_OWNER',
 version=version+1,updated_at=now() WHERE t.budget_id=$1 AND t.account_id=$2 AND t.attribution_source IS NULL AND`+attributable, op.BudgetID, a.AccountID, a.Owners[0])
		if err != nil {
			return err
		}
		count = tag.RowsAffected()
	}
	return r.exec(ctx, `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 VALUES($1,$2,'account_owners',$3,$4,'UPDATE',jsonb_build_object('owners',
 jsonb_build_object('type','set','from',$5::uuid[],'to',$6::uuid[])) ||
 CASE WHEN $7::bigint>0 THEN jsonb_build_object('past_entries',jsonb_build_object('type','set','from',null,'to',($7::bigint)::text))
 ELSE '{}'::jsonb END)`, op.BudgetID, op.ID, a.AccountID, a.Version+1, before, a.Owners, count)
}

func (r *householdRepo) Attribute(ctx context.Context, budget, id uuid.UUID, a model.Attribution) error {
	return r.execOne(ctx, repository.ErrAuditConflict, `UPDATE transactions t SET person_id=$3,attribution_type=$4,attribution_source='MANUAL',
 version=version+1,updated_at=now() WHERE t.budget_id=$1 AND t.id=$2 AND t.version=$5
 AND ($3::uuid IS NULL OR EXISTS(SELECT FROM budget_people WHERE budget_id=$1 AND id=$3))
 AND`+attributable, budget, id, a.PersonID, a.Type, a.Version)
}

// Serialize invitation reservations and links to the same person.
func lockAvailablePerson(ctx context.Context, r executor, budget, person uuid.UUID) error {
	_, err := queryValue[uuid.UUID](ctx, r,
		`SELECT id FROM budget_people WHERE budget_id=$1 AND id=$2 AND user_id IS NULL FOR UPDATE`, budget, person)
	return orNotFound(err, repository.ErrPersonUnavailable)
}

// Before joining, a login must have no person in this budget. For an existing
// member, only an unused automatic profile may be replaced. Lock it before
// checking references so a concurrent ownership write cannot be cascaded away.
func (r *householdRepo) LinkPerson(ctx context.Context, budget, user, person uuid.UUID, previous *uuid.UUID) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		if err := lockAvailablePerson(ctx, r, budget, person); err != nil {
			return err
		}
		reserved, err := queryValue[bool](ctx, r, `SELECT EXISTS(SELECT FROM budget_invites i WHERE i.budget_id=$1 AND i.person_id=$2 AND `+openInvite+`)`, budget, person)
		if err != nil {
			return err
		}
		if reserved {
			return repository.ErrPersonUnavailable
		}
		if previous != nil {
			id, err := queryValue[uuid.UUID](ctx, r, `SELECT p.id FROM budget_people p JOIN budget_members m USING(budget_id,user_id)
 WHERE p.budget_id=$1 AND p.user_id=$2 AND p.id=$3 AND p.automatic AND m.role<>'owner' FOR UPDATE OF p,m`, budget, user, *previous)
			if err != nil {
				return orNotFound(err, repository.ErrPersonUnavailable)
			}
			err = r.execOne(ctx, repository.ErrPersonUnavailable, `DELETE FROM budget_people WHERE budget_id=$1 AND id=$2
 AND NOT EXISTS (SELECT FROM account_owners WHERE budget_id=$1 AND person_id=$2)
 AND NOT EXISTS (SELECT FROM transactions WHERE budget_id=$1 AND person_id=$2)
 AND NOT EXISTS (SELECT FROM audit_history WHERE budget_id=$1 AND entity_type IN ('transactions','account_owners')
   AND (changes->'person_id'->>'from'=$2::uuid::text OR changes->'person_id'->>'to'=$2::uuid::text
     OR changes->'owners'->'from' ? $2::uuid::text OR changes->'owners'->'to' ? $2::uuid::text))`, budget, id)
			if err != nil {
				return err
			}
		}
		err = r.exec(ctx, `UPDATE budget_people SET user_id=$3,version=version+1,automatic=false WHERE budget_id=$1 AND id=$2`, budget, person, user)
		if isUniqueViolation(err) {
			return repository.ErrPersonUnavailable
		}
		return err
	})
}
