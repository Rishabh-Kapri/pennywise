package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type undoRepo struct {
	BaseRepository
}

func (r *undoRepo) OriginalKind(ctx context.Context, budget, id uuid.UUID) (string, error) {
	kind, err := queryValue[string](ctx, r, `SELECT operation_type FROM audit_operations o
 WHERE budget_id=$1 AND id=$2 AND NOT EXISTS(SELECT FROM audit_operations u WHERE u.budget_id=$1 AND u.reverses_operation_id=o.id)`, budget, id)
	return kind, orNotFound(err, repository.ErrAuditConflict)
}

// Collapse repeated writes (e.g. inserting and then linking a transfer).
// Lock by UUID before inspecting later history so a waiting reader sees
// the newly committed revisions in the second statement.
func (r *undoRepo) TransactionInverse(ctx context.Context, budget, id uuid.UUID) ([]model.UndoStep, error) {
	steps, err := queryAll(ctx, r, byName[model.UndoStep], `
 SELECT t.id AS transaction_id,t.version,coalesce(p.name,'Transaction')||' · '||t.date||' · ₹'||t.amount AS label
 FROM transactions t LEFT JOIN payees p ON p.budget_id=t.budget_id AND p.id=t.payee_id
 WHERE t.budget_id=$1 AND t.id IN (SELECT entity_id FROM audit_history WHERE budget_id=$1 AND operation_id=$2 AND entity_type='transactions')
 ORDER BY t.id FOR UPDATE OF t`, budget, id)
	if err != nil {
		return nil, err
	}
	count, err := queryValue[int](ctx, r, `SELECT count(DISTINCT entity_id) FROM audit_history WHERE budget_id=$1 AND operation_id=$2`, budget, id)
	if err != nil {
		return nil, err
	}
	if count == 0 || count != len(steps) {
		return nil, repository.ErrAuditConflict
	}
	kept := steps[:0]
	for _, s := range steps {
		var conflict, unchanged bool
		err = r.Executor(ctx).QueryRow(ctx, `
 WITH original AS (
 SELECT * FROM audit_history WHERE budget_id=$1 AND operation_id=$2 AND entity_id=$3 AND entity_type='transactions'
 ), fields AS (
 SELECT DISTINCT ON(k) k,v->'from' AS prior FROM original,jsonb_each(changes) AS f(k,v) ORDER BY k,id
 ), summary AS (
 SELECT max(id) AS last_event,max(entity_version) AS last, bool_or(action='CREATE') AS created, bool_or(action='DELETE') AS removed FROM original
 ), live_tags AS (
 -- A tag deleted since isn't put back.
 SELECT coalesce(jsonb_agg(tag ORDER BY pos),'[]') AS prior
 FROM fields,jsonb_array_elements(CASE jsonb_typeof(prior) WHEN 'array' THEN prior ELSE '[]' END) WITH ORDINALITY AS x(tag,pos)
 WHERE k='tag_ids' AND EXISTS(SELECT FROM tags WHERE budget_id=$1 AND id=(tag#>>'{}')::uuid AND NOT deleted)
 ), inverse AS (
 SELECT CASE WHEN created THEN '{"deleted":true}'::jsonb ELSE
 (SELECT jsonb_object_agg(k,CASE WHEN k='tag_ids' THEN (SELECT prior FROM live_tags) ELSE prior END) FROM fields) END AS patch FROM summary
 )
 SELECT patch, (SELECT to_jsonb(t)||patch=to_jsonb(t) FROM transactions t WHERE budget_id=$1 AND id=$3),
 (created OR removed) AND last<>$4 OR EXISTS (
 SELECT FROM audit_history h WHERE budget_id=$1 AND entity_type='transactions' AND entity_id=$3 AND h.id>last_event
 AND (action<>'UPDATE' OR changes ?| ARRAY(SELECT k FROM fields)))
 OR (SELECT count(DISTINCT entity_version) FROM audit_history WHERE budget_id=$1 AND entity_type='transactions' AND entity_id=$3 AND entity_version>last)<>$4-last
 FROM summary,inverse`, budget, id, s.Key(), s.Version).Scan(&s.Patch, &unchanged, &conflict)
		if err != nil {
			return nil, err
		}
		if conflict {
			return nil, repository.ErrAuditConflict
		}
		// Writing a row that stays the same raises its version without any
		// history, which would block every later undo.
		if !unchanged {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return nil, repository.ErrAuditConflict
	}
	// Preview and confirmation both come through here. Lock both sides of
	// account moves in a consistent order, including accounts still open.
	// A note or category edit leaves the ledger posting unchanged.
	closed, err := queryValue[bool](ctx, r, `WITH affected AS (
 SELECT t.account_id AS current_account, prior.account_id AS restored_account
 FROM jsonb_to_recordset($2::jsonb) AS step("transactionId" uuid, patch jsonb)
 JOIN transactions t ON t.budget_id=$1 AND t.id=step."transactionId"
 CROSS JOIN LATERAL jsonb_populate_record(t,step.patch) AS prior
 WHERE (t.account_id,t.amount,t.date,t.deleted,t.status='REJECTED')
 IS DISTINCT FROM (prior.account_id,prior.amount,prior.date,prior.deleted,prior.status='REJECTED')
 AND ((NOT t.deleted AND t.status<>'REJECTED') OR (NOT prior.deleted AND prior.status<>'REJECTED'))
 ), locked AS (
 SELECT a.closed FROM accounts a WHERE a.budget_id=$1 AND a.id IN (
 SELECT current_account FROM affected UNION SELECT restored_account FROM affected)
 ORDER BY a.id FOR SHARE
 )
 SELECT coalesce(bool_or(closed),false) FROM locked`, budget, kept)
	if err != nil {
		return nil, err
	}
	if closed {
		return nil, repository.ErrUndoClosedAccount
	}
	return kept, nil
}

func (r *undoRepo) RestoreTransactions(ctx context.Context, budget uuid.UUID, steps []model.UndoStep) error {
	ids := make([]uuid.UUID, 0, len(steps))
	for _, s := range steps {
		ids = append(ids, s.Key())
		// The delete paths stamp both rows with the same transaction time.
		// Only revive predictions that were deleted with this transaction.
		if string(s.Patch["deleted"]) == "false" {
			err := r.exec(ctx, `UPDATE cipher_predictions p SET deleted=false,updated_at=now()
 FROM transactions t WHERE t.id=$1 AND t.budget_id=$2 AND t.deleted AND p.transaction_id=t.id
 AND p.budget_id=t.budget_id AND p.deleted AND p.updated_at=t.updated_at`, s.Key(), budget)
			if err != nil {
				return err
			}
		}
		patch, err := json.Marshal(s.Patch)
		if err != nil {
			return err
		}
		// Explicit column list keeps history from changing identity, ownership,
		// dedupe keys or unrelated ingestion metadata.
		err = r.execOne(ctx, repository.ErrAuditConflict, `UPDATE transactions t SET
 (amount,date,category_id,category_parts,account_id,payee_id,note,status,tag_ids,deleted,transfer_account_id,transfer_transaction_id,
 location_lat,location_lng,location_name,location_source,person_id,attribution_type,attribution_source)=
 (SELECT amount,date,category_id,category_parts,account_id,payee_id,note,status,tag_ids,deleted,transfer_account_id,transfer_transaction_id,
 location_lat,location_lng,location_name,location_source,person_id,attribution_type,attribution_source FROM jsonb_populate_record(t,$4::jsonb)),
 version=t.version+1,updated_at=now()
 WHERE t.budget_id=$1 AND t.id=$2 AND t.version=$3`, budget, s.Key(), s.Version, patch)
		var pg *pgconn.PgError
		if errors.As(err, &pg) && (pg.Code == "23505" || pg.Code == "23503" || pg.Code == "23514") {
			return repository.ErrAuditConflict
		}
		if err != nil {
			return err
		}
	}
	// Validate the final group as a whole, after both transfer halves have
	// been restored. Any conflict rolls the entire operation back. Deleting a
	// tag leaves its id on transactions, so a deleted tag isn't a conflict.
	invalid, err := queryValue[bool](ctx, r, `SELECT EXISTS(
 SELECT FROM transactions t JOIN budgets b ON b.id=t.budget_id
 LEFT JOIN accounts a ON a.id=t.account_id AND a.budget_id=b.id AND NOT a.deleted
 LEFT JOIN payees p ON p.id=t.payee_id AND p.budget_id=b.id AND NOT p.deleted
 LEFT JOIN categories c ON c.id=t.category_id AND c.budget_id=b.id AND NOT c.deleted
 LEFT JOIN transactions other ON other.id=t.transfer_transaction_id AND other.budget_id=b.id AND NOT other.deleted
 LEFT JOIN accounts dest ON dest.id=t.transfer_account_id AND dest.budget_id=b.id AND NOT dest.deleted
 WHERE t.budget_id=$1 AND (t.id=ANY($2) OR t.transfer_transaction_id=ANY($2)) AND NOT t.deleted AND (
 a.id IS NULL OR (t.payee_id IS NOT NULL AND p.id IS NULL)
 OR (t.category_id IS NOT NULL AND (c.id IS NULL OR a.type NOT IN ('savings','checking','creditCard')
 OR dest.type IN ('savings','checking','creditCard') OR (t.amount<0 AND t.category_id=(b.metadata->>'inflowCategoryId')::uuid)))
 OR EXISTS(SELECT FROM jsonb_array_elements(t.category_parts) part WHERE NOT EXISTS(SELECT FROM categories WHERE budget_id=$1 AND id=(part->>'categoryId')::uuid AND NOT deleted))
 OR p.transfer_account_id IS DISTINCT FROM t.transfer_account_id
 OR (t.transfer_account_id IS NULL)<>(t.transfer_transaction_id IS NULL)
 OR (t.transfer_transaction_id IS NOT NULL AND (dest.id IS NULL OR other.id IS NULL OR other.transfer_transaction_id IS DISTINCT FROM t.id
 OR other.amount<>-t.amount OR other.account_id<>dest.id OR other.transfer_account_id IS DISTINCT FROM a.id))
 ))`, budget, ids)
	if err != nil {
		return err
	}
	if invalid {
		return repository.ErrAuditConflict
	}
	return r.exec(ctx, `UPDATE cipher_predictions p SET deleted=true,updated_at=now() FROM transactions t
 WHERE p.transaction_id=t.id AND t.budget_id=$1 AND p.budget_id=$1 AND t.id=ANY($2) AND t.deleted AND NOT p.deleted`, budget, ids)
}
