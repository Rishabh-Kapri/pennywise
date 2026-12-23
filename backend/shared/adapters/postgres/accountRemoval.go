package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type accountRemovalRepo struct{ BaseRepository }

func NewAccountRemoval(pool *pgxpool.Pool) repository.AccountRemovalRepository {
	return &accountRemovalRepo{NewBaseRepository(pool)}
}

// Statement items carry no file name: a member may see the account without
// having been given its documents.
func (r *accountRemovalRepo) Usage(ctx context.Context, budget, account uuid.UUID) (*model.AccountUsage, error) {
	u := model.AccountUsage{InUse: []model.AccountUse{}}
	err := r.Executor(ctx).QueryRow(ctx, `
 WITH acc AS (
  SELECT * FROM accounts WHERE budget_id=$1 AND id=$2 AND NOT deleted
 ), own_payees AS (
  SELECT id FROM payees WHERE budget_id=$1 AND transfer_account_id=$2
 ), uses AS (
  SELECT 1 AS rank,'transactions' AS kind,t.id,coalesce(p.name,'No payee') AS label,t.date,t.amount
  FROM transactions t LEFT JOIN payees p ON p.id=t.payee_id
  WHERE t.budget_id=$1 AND t.account_id=$2 AND NOT t.deleted
  UNION ALL
  -- The other side of a transfer already listed above isn't listed again.
  SELECT 2,'transfers',t.id,coalesce(a.name,'Another account'),t.date,t.amount
  FROM transactions t LEFT JOIN accounts a ON a.id=t.account_id
  WHERE t.budget_id=$1 AND t.account_id<>$2 AND NOT t.deleted
   AND (t.transfer_account_id=$2 OR t.payee_id IN (SELECT id FROM own_payees))
   AND NOT EXISTS (SELECT FROM transactions o WHERE o.id=t.transfer_transaction_id AND o.account_id=$2 AND NOT o.deleted)
  UNION ALL
  SELECT 3,'recurring',id,name,next_date,amount FROM recurring_transactions
  WHERE budget_id=$1 AND NOT deleted AND (account_id=$2 OR payee_id IN (SELECT id FROM own_payees))
  UNION ALL
  SELECT 4,'statements',id,'Uploaded statement',to_char(created_at,'YYYY-MM-DD'),NULL FROM statement_imports
  WHERE budget_id=$1 AND NOT deleted
   AND (default_account_id=$2 OR sections @> jsonb_build_array(jsonb_build_object('accountId',$2::text)))
  UNION ALL
  SELECT DISTINCT 5,'linkedLoans',a.id,a.name,NULL,NULL::numeric
  FROM loan_groups mine JOIN loan_groups g ON g.budget_id=$1 AND g.source_id=mine.source_id AND g.account_id<>$2
   AND g.effective_on<coalesce(mine.ended_on,'infinity') AND mine.effective_on<coalesce(g.ended_on,'infinity')
  JOIN accounts a ON a.id=g.account_id AND NOT a.deleted
  WHERE mine.budget_id=$1 AND mine.account_id=$2
  UNION ALL
  SELECT 6,'goals',id,name,NULL,NULL FROM plan_goals WHERE budget_id=$1 AND loan_id=$2
 ), ranked AS (
  SELECT *,row_number() OVER (PARTITION BY kind ORDER BY date DESC NULLS LAST,id) AS n FROM uses
 ), grouped AS (
  SELECT rank,kind,count(*) AS count,
   jsonb_agg(jsonb_strip_nulls(jsonb_build_object('id',id,'label',label,'date',date,'amount',amount)) ORDER BY n) FILTER (WHERE n<=5) AS items
  FROM ranked GROUP BY rank,kind
 )
 SELECT acc.name,
  coalesce((SELECT jsonb_agg(jsonb_build_object('kind',kind,'count',count,'items',items) ORDER BY rank) FROM grouped),'[]'),
  coalesce(acc.budget_opening_balance,0)::float8,
  EXISTS(SELECT FROM loan_metadata WHERE account_id=$2 AND NOT coalesce(deleted,FALSE)),
  EXISTS(SELECT FROM account_statement_passwords WHERE account_id=$2),
  (SELECT count(*) FROM payee_rules WHERE budget_id=$1 AND NOT coalesce(deleted,FALSE) AND payee_id IN (SELECT id FROM own_payees)),
  (SELECT count(*) FROM asset_valuations WHERE account_id=$2)
 FROM acc`, budget, account).Scan(&u.Name, &u.InUse, &u.Removes.OpeningBalance,
		&u.Removes.LoanDetails, &u.Removes.StatementPassword, &u.Removes.PayeeRules, &u.Removes.AssetValues)
	if err != nil {
		return nil, err
	}
	u.CanDelete = len(u.InUse) == 0
	return &u, nil
}

// Delete marks the account deleted rather than dropping its row: a dropped row
// would cascade into deleted transactions, which history still shows.
func (r *accountRemovalRepo) Delete(ctx context.Context, op model.AuditOperation, account uuid.UUID) error {
	db, budget := r.Executor(ctx), op.BudgetID
	// Linking loans takes the same lock, so a link can't appear mid-delete.
	if _, err := db.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('loans:'||$1::uuid::text,0))`, budget); err != nil {
		return err
	}
	// New rows need a key lock on the account, so FOR UPDATE holds them off
	// while the usage is checked again.
	if err := db.QueryRow(ctx, `SELECT id FROM accounts WHERE budget_id=$1 AND id=$2 AND NOT deleted FOR UPDATE`,
		budget, account).Scan(&account); err != nil {
		return err
	}
	u, err := r.Usage(ctx, budget, account)
	if err != nil {
		return err
	}
	if !u.CanDelete {
		return repository.ErrInUse
	}
	rows, err := db.Query(ctx, `SELECT id FROM payees WHERE budget_id=$1 AND transfer_account_id=$2 AND NOT deleted`, budget, account)
	if err != nil {
		return err
	}
	var payees []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		payees = append(payees, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range payees {
		if err := (&payeeRepo{r.BaseRepository}).DeleteById(ctx, budget, id); err != nil {
			return err
		}
	}
	if _, err := db.Exec(ctx, `DELETE FROM account_statement_passwords WHERE account_id=$1`, account); err != nil {
		return err
	}
	// The row stays, so foreign keys to it never fire. The biller still asks.
	if _, err := db.Exec(ctx, `UPDATE bills SET account_id=NULL,updated_at=now() WHERE budget_id=$1 AND account_id=$2`, budget, account); err != nil {
		return err
	}
	_, err = db.Exec(ctx, `WITH gone AS (
  UPDATE accounts SET deleted=TRUE,updated_at=now() WHERE budget_id=$1 AND id=$2 RETURNING id
 )
 INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 SELECT $1,$3,'accounts',id,1,'DELETE','{}' FROM gone`, budget, account, op.ID)
	return err
}
