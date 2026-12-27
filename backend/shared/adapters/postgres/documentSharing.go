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
	type grant struct {
		Owner   uuid.UUID
		UserID  *uuid.UUID
		Mailbox *string
	}
	shared, err := queryAll(ctx, r, byName[grant], `
 SELECT coalesce(b.user_id,'00000000-0000-0000-0000-000000000000'::uuid) AS owner,s.user_id,s.mailbox FROM budgets b
 LEFT JOIN (document_sharing s JOIN budget_members m USING(budget_id,user_id)) ON s.budget_id=b.id AND s.shared AND m.role IN ('owner','editor')
 AND (s.mailbox IN ('','sms') OR EXISTS (SELECT FROM mail_connections c WHERE c.account=s.mailbox AND c.deleted_at IS NULL AND b.id=ANY(c.budget_ids)))
 WHERE b.id=$1`, b)
	if err != nil {
		return uuid.Nil, nil, err
	}
	var owner uuid.UUID
	grants := map[uuid.UUID]map[string]bool{}
	for _, g := range shared {
		owner = g.Owner
		if g.UserID == nil {
			continue
		}
		if grants[*g.UserID] == nil {
			grants[*g.UserID] = map[string]bool{}
		}
		grants[*g.UserID][*g.Mailbox] = true
	}
	return owner, grants, nil
}

func (r *documentSharing) SetShared(ctx context.Context, b, u uuid.UUID, mailbox string, value bool) error {
	return r.exec(ctx, `INSERT INTO document_sharing(budget_id,user_id,mailbox,shared) VALUES ($1,$2,$3,$4)
 ON CONFLICT (budget_id,user_id,mailbox) DO UPDATE SET shared=excluded.shared,version=document_sharing.version+1
 WHERE document_sharing.shared IS DISTINCT FROM excluded.shared`, b, u, mailbox, value)
}

func (r *documentSharing) MailOwners(ctx context.Context, b uuid.UUID) (map[string]uuid.UUID, error) {
	return queryMap[string, uuid.UUID](ctx, r, "SELECT account,user_id FROM mailbox_links WHERE budget_id=$1", b)
}
