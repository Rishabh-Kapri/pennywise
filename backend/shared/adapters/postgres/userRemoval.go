package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type userRemovalRepo struct{ BaseRepository }

func NewUserRemoval(pool *pgxpool.Pool) repository.UserRemovalRepository {
	return &userRemovalRepo{NewBaseRepository(pool)}
}

// Lock the login and owned budgets before collecting files. Membership in
// someone else's budget never grants ownership of its financial history.
func (r *userRemovalRepo) RemoveUser(ctx context.Context, user uuid.UUID, email string, localFiles bool) error {
	return r.InTx(ctx, func(ctx context.Context) error {
		db := r.Executor(ctx)
		var locked uuid.UUID
		if err := db.QueryRow(ctx, `SELECT u.id FROM auth_users u WHERE u.id=$1 AND NOT u.deleted
 AND EXISTS (SELECT FROM auth_providers p JOIN google_provider_users g ON g.id=p.provider_id AND g.oauth_client_type=p.oauth_client_type
 WHERE p.auth_user_id=u.id AND NOT p.deleted AND NOT g.deleted AND lower(g.email)=lower($2) AND g.email<>'')
 FOR UPDATE`, user, email).Scan(&locked); err != nil {
			return err
		}
		rows, err := db.Query(ctx, `SELECT id FROM budgets WHERE user_id=$1 ORDER BY id FOR UPDATE`, user)
		if err != nil {
			return err
		}
		owned, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		// A receipt already attached to another owner's payment belongs to that
		// payment. Only unattached uploads are private to their uploader.
		const paths = `WITH files AS (
 SELECT storage_path AS key FROM transaction_documents WHERE budget_id=ANY($1)
 UNION SELECT storage_path FROM bill_files WHERE budget_id=ANY($1)
 UNION SELECT storage_path FROM emailed_receipts WHERE budget_id=ANY($1) OR (owner=$2 AND transaction_id IS NULL)
 UNION SELECT file_path FROM statement_imports WHERE budget_id=ANY($1)
 UNION SELECT storage_path FROM receipt_uploads WHERE budget_id=ANY($1) OR (uploaded_by=$2 AND document_id IS NULL)
 ) `
		if localFiles {
			if _, err = db.Exec(ctx, paths+`INSERT INTO pending_file_deletions SELECT key FROM files WHERE key<>'' ON CONFLICT DO NOTHING`, owned, user); err != nil {
				return err
			}
		}
		if _, err = db.Exec(ctx, paths+`DELETE FROM document_blobs WHERE key IN (SELECT key FROM files WHERE key<>'')`, owned, user); err != nil {
			return err
		}
		// Shared connections created by a different member are detached by
		// sync_member_mailboxes when the owner's budget goes away.
		for _, q := range []string{
			`DELETE FROM jobs j USING mail_connections c WHERE c.connected_by=$1 AND j.budget_id IS NULL
 AND j.type LIKE 'mailbox.%' AND (j.payload->>'connectionId'=c.id::text OR j.payload->>'account'=c.account)`,
			`DELETE FROM job_schedules s USING mail_connections c WHERE c.connected_by=$1 AND s.name='mailbox.watch:'||c.id::text`,
			`DELETE FROM mail_connections WHERE connected_by=$1`,
			`DELETE FROM mailbox_links WHERE user_id=$1`,
			`DELETE FROM budget_invites WHERE email IN (SELECT lower(g.email) FROM google_provider_users g JOIN auth_providers p ON g.id=p.provider_id AND g.oauth_client_type=p.oauth_client_type WHERE p.auth_user_id=$1)`,
			`DELETE FROM google_provider_users g USING auth_providers p WHERE g.id=p.provider_id AND g.oauth_client_type=p.oauth_client_type AND p.auth_user_id=$1`,
			`DELETE FROM auth_providers WHERE auth_user_id=$1`,
		} {
			if _, err = db.Exec(ctx, q, user); err != nil {
				return err
			}
		}
		if _, err = db.Exec(ctx, `SET LOCAL pennywise.removing_user='on'`); err != nil {
			return err
		}
		for _, q := range []string{
			`DELETE FROM loan_splits WHERE budget_id=ANY($1)`,
			`DELETE FROM loan_metadata WHERE account_id IN (SELECT id FROM accounts WHERE budget_id=ANY($1))`,
			`DELETE FROM budgets WHERE id=ANY($1)`,
			`DELETE FROM audit_history WHERE budget_id=ANY($1)`,
			`DELETE FROM audit_operations WHERE budget_id=ANY($1)`,
		} {
			if _, err = db.Exec(ctx, q, owned); err != nil {
				return err
			}
		}
		_, err = db.Exec(ctx, `DELETE FROM auth_users WHERE id=$1`, user)
		return err
	})
}

func (r *userRemovalRepo) PendingFiles(ctx context.Context) ([]string, error) {
	rows, err := r.Executor(ctx).Query(ctx, `SELECT storage_path FROM pending_file_deletions`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r *userRemovalRepo) FileDeleted(ctx context.Context, key string) error {
	_, err := r.Executor(ctx).Exec(ctx, `DELETE FROM pending_file_deletions WHERE storage_path=$1`, key)
	return err
}
