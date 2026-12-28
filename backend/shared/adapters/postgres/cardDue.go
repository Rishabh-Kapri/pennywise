package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// cardDueRepo reads what card statements ask to be paid.
type cardDueRepo struct {
	BaseRepository
}

func (r *cardDueRepo) CardDues(ctx context.Context, b uuid.UUID, today string) ([]model.CardDue, error) {
	return queryValue[[]model.CardDue](ctx, r, `SELECT coalesce(jsonb_agg(jsonb_build_object('statementId',d.statement_id,'accountId',d.account_id,'card',d.name,
  'dueDate',d.due_date,'total',d.total,'minimum',d.minimum,'paid',d.paid,'remaining',greatest(d.total-d.paid,0),'newSpending',d.new_spending,
  'status',CASE WHEN d.confirmed OR d.paid>=d.total THEN 'paid' WHEN d.due_date<$2::text::date THEN 'unconfirmed' ELSE 'due' END,'confirmed',d.confirmed)
  ORDER BY d.due_date,d.name),'[]') FROM card_dues d WHERE d.budget_id=$1`, b, today)
}

func (r *cardDueRepo) ConfirmCardDue(ctx context.Context, op model.AuditOperation, statement, account uuid.UUID, paid bool) error {
	sql := `INSERT INTO card_due_confirmations(statement_id,account_id) SELECT statement_id,account_id FROM card_dues
 WHERE budget_id=$1 AND statement_id=$2 AND account_id=$3 ON CONFLICT DO NOTHING`
	if !paid {
		sql = `DELETE FROM card_due_confirmations c USING statement_imports i WHERE i.id=c.statement_id AND i.budget_id=$1 AND c.statement_id=$2 AND c.account_id=$3`
	}
	if err := r.execOne(ctx, notFoundError("card statement"), sql, op.BudgetID, statement, account); err != nil {
		return err
	}
	return r.recordChange(ctx, op, "card_due", account, 1, "UPDATE", map[string]any{"paid": setTo(paid)})
}
