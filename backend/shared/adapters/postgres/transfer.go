package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
)

// Never infer confirmation from the other side's status or its bank evidence.
func (r *auditRepo) Transfer(ctx context.Context, budget, id uuid.UUID) (model.TransferStatus, error) {
	var result model.TransferStatus
	rows, err := r.Executor(ctx).Query(ctx, `
 WITH pair AS (
 SELECT t.id, o.id AS other_id,
 CASE WHEN o.id IS NULL THEN 'Missing counterpart'
 WHEN o.transfer_transaction_id IS DISTINCT FROM t.id OR t.account_id=o.account_id
   OR t.transfer_account_id IS DISTINCT FROM o.account_id OR o.transfer_account_id IS DISTINCT FROM t.account_id
   THEN 'Inconsistent transfer links'
 WHEN t.amount<>-o.amount OR t.amount=0 THEN 'Transfer amounts do not balance'
 WHEN t.status='REJECTED' OR o.status='REJECTED' THEN 'Rejected transfer entry'
 ELSE '' END AS problem
 FROM transactions t LEFT JOIN transactions o ON o.id=t.transfer_transaction_id
 AND o.budget_id=t.budget_id AND NOT o.deleted
 WHERE t.budget_id=$1 AND t.id=$2 AND NOT t.deleted
 AND (t.transfer_account_id IS NOT NULL OR t.transfer_transaction_id IS NOT NULL)
 )
 SELECT p.problem,t.id,a.name,t.version,
 coalesce((SELECT s.kind FROM transaction_sources s
 WHERE s.budget_id=t.budget_id AND s.transaction_id=t.id AND s.amount=abs(t.amount)
 AND s.direction=CASE WHEN t.amount<0 THEN 'DEBIT' ELSE 'CREDIT' END
 AND (s.currency IS NULL OR s.currency='INR')
 AND (s.account_hint IS NULL OR a.suffix IS NULL OR right(s.account_hint,4)=a.suffix)
 AND (s.kind<>'STATEMENT_LINE' OR EXISTS (SELECT FROM statement_imports i WHERE i.id=s.statement_import_id
 AND i.budget_id=t.budget_id AND NOT i.deleted AND i.status='ready'))
 ORDER BY (s.kind='STATEMENT_LINE') DESC,s.id LIMIT 1),
 (SELECT 'MANUAL' FROM audit_history h WHERE h.budget_id=t.budget_id AND h.entity_type='transfer_confirmations'
 AND h.entity_id=t.id AND h.entity_version=t.version LIMIT 1),''),
 coalesce((SELECT max(c.cutoff)::text FROM valid_balance_checkpoints c
 WHERE c.budget_id=t.budget_id AND c.account_id=t.account_id AND c.cutoff>=t.date::date),'')
 FROM pair p JOIN transactions t ON t.id=p.id OR (p.problem='' AND t.id=p.other_id)
 JOIN accounts a ON a.id=t.account_id AND a.budget_id=$1 AND NOT a.deleted
 ORDER BY (t.id=$2) DESC`, budget, id)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var entry model.TransferEntry
		if err := rows.Scan(&result.Problem, &entry.ID, &entry.Account, &entry.Version, &entry.Confirmation, &entry.Cutoff); err != nil {
			return result, err
		}
		switch {
		case entry.Confirmation != "":
			entry.Cutoff = ""
		case entry.Cutoff != "":
			entry.Confirmation = "RECONCILIATION"
		default:
			entry.Confirmation = "PENDING"
		}
		result.Entries = append(result.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		return result, err
	}
	if len(result.Entries) == 0 || result.Entries[0].ID != id {
		return result, repository.ErrNotFound
	}
	if result.Problem == "" && len(result.Entries) != 2 {
		result.Problem = "Missing transfer account"
	}
	if result.Problem != "" {
		result.Entries = nil
	}
	return result, nil
}

// Serialize confirmations with transfer edits. The audit entry is the manual
// evidence for this revision only. No approval or ledger status is changed.
func (r *auditRepo) ConfirmTransfer(ctx context.Context, op model.AuditOperation, id uuid.UUID, version int64) error {
	db := r.Executor(ctx)
	if _, err := db.Exec(ctx, `SELECT id FROM transactions WHERE budget_id=$1 AND
 (id=$2 OR id=(SELECT transfer_transaction_id FROM transactions WHERE budget_id=$1 AND id=$2))
 ORDER BY id FOR UPDATE`, op.BudgetID, id); err != nil {
		return err
	}
	status, err := r.Transfer(ctx, op.BudgetID, id)
	if err != nil {
		return err
	}
	if status.Problem != "" || status.Entries[0].Version != version || status.Entries[0].Confirmation != "PENDING" {
		return repository.ErrAuditConflict
	}
	_, err = db.Exec(ctx, `INSERT INTO audit_history(budget_id,operation_id,entity_type,entity_id,entity_version,action,changes)
 VALUES($1,$2,'transfer_confirmations',$3,$4,'CREATE','{"confirmation":{"type":"set","from":"PENDING","to":"MANUAL"}}')`, op.BudgetID, op.ID, id, version)
	return err
}
