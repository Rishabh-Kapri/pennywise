package postgres

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type documentSharing struct{ BaseRepository }

func NewDocumentSharing(pool *pgxpool.Pool) *documentSharing {
	return &documentSharing{NewBaseRepository(pool)}
}

func (r *documentSharing) Shared(ctx context.Context, b uuid.UUID) (uuid.UUID, map[uuid.UUID]map[string]bool, error) {
	grants := map[uuid.UUID]map[string]bool{}
	var owner uuid.UUID
	rows, err := r.Executor(ctx).Query(ctx, `SELECT coalesce(b.user_id,'00000000-0000-0000-0000-000000000000'::uuid),s.user_id,s.mailbox FROM budgets b
 LEFT JOIN (document_sharing s JOIN budget_members m USING(budget_id,user_id)) ON s.budget_id=b.id AND s.shared AND m.role IN ('owner','editor')
 AND (s.mailbox IN ('','sms') OR EXISTS (SELECT FROM mail_connections c WHERE c.account=s.mailbox AND c.deleted_at IS NULL AND b.id=ANY(c.budget_ids)))
 WHERE b.id=$1`, b)
	if err != nil {
		return owner, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u *uuid.UUID
		var mailbox *string
		if err = rows.Scan(&owner, &u, &mailbox); err != nil {
			return owner, nil, err
		}
		if u != nil {
			if grants[*u] == nil {
				grants[*u] = map[string]bool{}
			}
			grants[*u][*mailbox] = true
		}
	}
	return owner, grants, rows.Err()
}

func (r *documentSharing) SetShared(ctx context.Context, b, u uuid.UUID, mailbox string, value bool) error {
	_, err := r.Executor(ctx).Exec(ctx, `INSERT INTO document_sharing(budget_id,user_id,mailbox,shared) VALUES ($1,$2,$3,$4)
 ON CONFLICT (budget_id,user_id,mailbox) DO UPDATE SET shared=excluded.shared,version=document_sharing.version+1
 WHERE document_sharing.shared IS DISTINCT FROM excluded.shared`, b, u, mailbox, value)
	return err
}

func (r *documentSharing) MailOwners(ctx context.Context, b uuid.UUID) (map[string]uuid.UUID, error) {
	rows, err := r.Executor(ctx).Query(ctx, "SELECT account,user_id FROM mailbox_links WHERE budget_id=$1", b)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]uuid.UUID{}
	for rows.Next() {
		var account string
		var u uuid.UUID
		if err := rows.Scan(&account, &u); err != nil {
			return nil, err
		}
		out[account] = u
	}
	return out, rows.Err()
}
