package postgres

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	db := r.Executor(ctx)
	rows, err := db.Query(ctx, `SELECT p.id,p.name,coalesce(m.role='owner',false),p.user_id,p.automatic
 FROM budget_people p LEFT JOIN budget_members m USING(budget_id,user_id)
 WHERE p.budget_id=$1 ORDER BY 3 DESC,p.name,p.id`, budget)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var p model.Person
		if err := rows.Scan(&p.ID, &p.Name, &p.Owner, &p.UserID, &p.Automatic); err != nil {
			return h, err
		}
		h.People = append(h.People, p)
	}
	if err := rows.Err(); err != nil {
		return h, err
	}
	if id != nil {
		var a model.Attribution
		err = db.QueryRow(ctx, `SELECT t.version,t.attribution_type,t.person_id,coalesce(t.attribution_source,''),t.amount>0
 FROM transactions t WHERE t.budget_id=$1 AND t.id=$2 AND`+attributable, budget, *id).Scan(&a.Version, &a.Type, &a.PersonID, &a.Source, &a.Income)
		if errors.Is(err, pgx.ErrNoRows) {
			return h, nil
		}
		if err == nil {
			h.Attribution = &a
		}
		return h, err
	}
	rows, err = db.Query(ctx, `SELECT a.id,a.name,a.ownership_version,
 ARRAY(SELECT person_id FROM account_owners WHERE budget_id=$1 AND account_id=a.id ORDER BY person_id),
 CASE WHEN a.ownership_version=0 THEN (SELECT count(*) FROM transactions t WHERE t.budget_id=$1 AND t.account_id=a.id
 AND t.attribution_source IS NULL AND`+attributable+`) ELSE 0 END
 FROM accounts a WHERE a.budget_id=$1 AND NOT a.deleted ORDER BY a.closed,a.name,a.id`, budget)
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var a model.HouseholdAccount
		if err := rows.Scan(&a.AccountID, &a.Name, &a.Version, &a.Owners, &a.Eligible); err != nil {
			return h, err
		}
		h.Accounts = append(h.Accounts, a)
	}
	return h, rows.Err()
}

func (r *householdRepo) AddPerson(ctx context.Context, budget uuid.UUID, name string) error {
	tag, err := r.Executor(ctx).Exec(ctx, `INSERT INTO budget_people(budget_id,name)
 SELECT $1,$2 WHERE NOT EXISTS(SELECT FROM budget_people WHERE budget_id=$1 AND lower(name)=lower($2))`, budget, name)
	if err == nil && tag.RowsAffected() != 1 {
		return repository.ErrAuditConflict
	}
	return err
}

// SetOwners runs inside one audited transaction for the whole confirmation.
func (r *householdRepo) SetOwners(ctx context.Context, op model.AuditOperation, a model.Ownership) error {
	db := r.Executor(ctx)
	var before []uuid.UUID
	err := db.QueryRow(ctx, `UPDATE accounts SET ownership_version=ownership_version+1,updated_at=now()
 WHERE budget_id=$1 AND id=$2 AND NOT deleted AND ownership_version=$3
 AND (SELECT count(*) FROM budget_people WHERE budget_id=$1 AND id=ANY($4::uuid[]))=cardinality($4)
 RETURNING ARRAY(SELECT person_id FROM account_owners WHERE budget_id=$1 AND account_id=$2 ORDER BY person_id)`,
		op.BudgetID, a.AccountID, a.Version, a.Owners).Scan(&before)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.ErrAuditConflict
	}
	if err != nil {
		return err
	}
	if _, err = db.Exec(ctx, "DELETE FROM account_owners WHERE budget_id=$1 AND account_id=$2", op.BudgetID, a.AccountID); err != nil {
		return err
	}
	if _, err = db.Exec(ctx, "INSERT INTO account_owners(budget_id,account_id,person_id) SELECT $1,$2,unnest($3::uuid[])", op.BudgetID, a.AccountID, a.Owners); err != nil {
		return err
	}
	// Keep one event per transaction for conflict detection but send only the
	// account summary to the history feed, even for years of imported entries.
	var count int64
	if a.Version == 0 && len(a.Owners) == 1 {
		tag, err := db.Exec(ctx, `UPDATE transactions t SET person_id=$3,attribution_type='INDIVIDUAL',attribution_source='ACCOUNT_OWNER',
 version=version+1,updated_at=now() WHERE t.budget_id=$1 AND t.account_id=$2 AND t.attribution_source IS NULL AND`+attributable, op.BudgetID, a.AccountID, a.Owners[0])
		if err != nil {
			return err
		}
		count = tag.RowsAffected()
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 VALUES($1,$2,'account_owners',$3,$4,'UPDATE',jsonb_build_object('owners',
 jsonb_build_object('type','set','from',$5::uuid[],'to',$6::uuid[])) ||
 CASE WHEN $7::bigint>0 THEN jsonb_build_object('past_entries',jsonb_build_object('type','set','from',null,'to',($7::bigint)::text))
 ELSE '{}'::jsonb END)`, op.BudgetID, op.ID, a.AccountID, a.Version+1, before, a.Owners, count)
	return err
}

func (r *householdRepo) Attribute(ctx context.Context, budget, id uuid.UUID, a model.Attribution) error {
	tag, err := r.Executor(ctx).Exec(ctx, `UPDATE transactions t SET person_id=$3,attribution_type=$4,attribution_source='MANUAL',
 version=version+1,updated_at=now() WHERE t.budget_id=$1 AND t.id=$2 AND t.version=$5
 AND ($3::uuid IS NULL OR EXISTS(SELECT FROM budget_people WHERE budget_id=$1 AND id=$3))
 AND`+attributable, budget, id, a.PersonID, a.Type, a.Version)
	if err == nil && tag.RowsAffected() != 1 {
		return repository.ErrAuditConflict
	}
	return err
}

// Serialize invitation reservations and links to the same person.
func lockAvailablePerson(ctx context.Context, db DBTX, budget, person uuid.UUID) error {
	var id uuid.UUID
	err := db.QueryRow(ctx, `SELECT id FROM budget_people WHERE budget_id=$1 AND id=$2 AND user_id IS NULL FOR UPDATE`, budget, person).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.ErrPersonUnavailable
	}
	return err
}

// Before joining, a login must have no person in this budget. For an existing
// member, only an unused automatic profile may be replaced. Lock it before
// checking references so a concurrent ownership write cannot be cascaded away.
func (r *householdRepo) LinkPerson(ctx context.Context, budget, user, person uuid.UUID, previous *uuid.UUID) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		db := r.Executor(ctx)
		if err := lockAvailablePerson(ctx, db, budget, person); err != nil {
			return err
		}
		var reserved bool
		if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT FROM budget_invites i WHERE i.budget_id=$1 AND i.person_id=$2 AND `+openInvite+`)`, budget, person).Scan(&reserved); err != nil {
			return err
		}
		if reserved {
			return repository.ErrPersonUnavailable
		}
		if previous != nil {
			var id uuid.UUID
			err := db.QueryRow(ctx, `SELECT p.id FROM budget_people p JOIN budget_members m USING(budget_id,user_id)
 WHERE p.budget_id=$1 AND p.user_id=$2 AND p.id=$3 AND p.automatic AND m.role<>'owner' FOR UPDATE OF p,m`, budget, user, *previous).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				return repository.ErrPersonUnavailable
			}
			if err != nil {
				return err
			}
			tag, err := db.Exec(ctx, `DELETE FROM budget_people WHERE budget_id=$1 AND id=$2
 AND NOT EXISTS (SELECT FROM account_owners WHERE budget_id=$1 AND person_id=$2)
 AND NOT EXISTS (SELECT FROM transactions WHERE budget_id=$1 AND person_id=$2)
 AND NOT EXISTS (SELECT FROM audit_history WHERE budget_id=$1 AND entity_type IN ('transactions','account_owners')
   AND (changes->'person_id'->>'from'=$2::uuid::text OR changes->'person_id'->>'to'=$2::uuid::text
     OR changes->'owners'->'from' ? $2::uuid::text OR changes->'owners'->'to' ? $2::uuid::text))`, budget, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return repository.ErrPersonUnavailable
			}
		}
		_, err := db.Exec(ctx, `UPDATE budget_people SET user_id=$3,version=version+1,automatic=false WHERE budget_id=$1 AND id=$2`, budget, person, user)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return repository.ErrPersonUnavailable
		}
		return err
	})
}
