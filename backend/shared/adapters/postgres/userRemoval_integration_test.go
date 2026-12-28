package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestRemoveUserAndOwnedBudgets(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	user, other, owned, shared, account, txn := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	email := user.String() + "@example.test"
	key := owned.String() + "/file"
	exec := func(q string, args ...any) { t.Helper(); _, err := pool.Exec(ctx, q, args...); require.NoError(t, err) }
	exec("INSERT INTO auth_users(id) VALUES($1),($2)", user, other)
	exec("INSERT INTO auth_providers(auth_user_id,provider_type,provider_id) VALUES($1,'google',$2)", user, email)
	exec("INSERT INTO google_provider_users(id,name,picture,email) VALUES($1,'Test','',$1)", email)
	exec("INSERT INTO budgets(id,user_id,name) VALUES($1,$2,'owned'),($3,$4,'shared')", owned, user, shared, other)
	exec("INSERT INTO budget_members(budget_id,user_id,role) VALUES($1,$2,'owner'),($3,$4,'owner'),($3,$2,'editor')", owned, user, shared, other)
	exec("INSERT INTO accounts(id,budget_id,name,type) VALUES($1,$2,'Car','loan')", account, owned)
	exec("INSERT INTO loan_metadata(account_id,interest_rate,original_balance,monthly_payment,loan_start_date) VALUES($1,7,5000,300,'2026-01-01')", account)
	exec("INSERT INTO transactions(id,budget_id,account_id,date,amount) VALUES($1,$2,$3,'2026-01-15',300)", txn, owned, account)
	exec("INSERT INTO transaction_documents(budget_id,transaction_id,file_name,mime_type,size_bytes,storage_path) VALUES($1,$2,'file','image/png',1,$3)", owned, txn, key)
	exec("INSERT INTO document_blobs(key,body) VALUES($1,'x')", key)
	exec("INSERT INTO mail_connections(provider,account,budget_ids,credentials,connected_by) VALUES('gmail',$1,ARRAY[$2::uuid],'x',$3)", email, owned, user)
	exec("INSERT INTO mailbox_links(budget_id,account,user_id) VALUES($1,$2,$3)", shared, email, user)
	exec(`INSERT INTO refund_notices(budget_id,party,amount,source_key,received_on)
 VALUES ($1,'Shop',10,'refund',current_date), ($2,'Shop',10,'refund',current_date)`, owned, shared)
	exec(`INSERT INTO memory_notes(budget_id,private_to,kind,body,subject_key)
 VALUES ($1,$2,'preference','Personal note','shop'), ($1,$3,'preference','Other note','shop')`, shared, user, other)
	billKey := owned.String() + "/bills/file.pdf"
	exec("INSERT INTO bill_files(budget_id,source_key,position,mailbox,file_name,size_bytes,storage_path) VALUES($1,'bill',0,$2,'bill.pdf',1,$3)", owned, email, billKey)
	exec("INSERT INTO document_blobs(key,body) VALUES($1,'x')", billKey)
	repo := NewUserRemoval(pool)
	require.ErrorIs(t, repo.RemoveUser(ctx, user, "wrong@example.test", true), repository.ErrNotFound)
	_, err := pool.Exec(ctx, "DELETE FROM audit_history WHERE budget_id=$1", owned)
	require.ErrorContains(t, err, "append only")
	require.NoError(t, repo.RemoveUser(ctx, user, email, true))
	for _, q := range []string{"auth_users WHERE id=$1", "auth_providers WHERE auth_user_id=$1", "budget_members WHERE user_id=$1", "mail_connections WHERE connected_by=$1", "mailbox_links WHERE user_id=$1", "budgets WHERE user_id=$1"} {
		var n int
		require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM "+q, user).Scan(&n))
		require.Zero(t, n, q)
	}
	var ok bool
	require.NoError(t, pool.QueryRow(ctx, `SELECT EXISTS (SELECT FROM budget_members WHERE budget_id=$1 AND user_id=$2 AND role='owner')
 AND EXISTS (SELECT FROM refund_notices WHERE budget_id=$1)
 AND NOT EXISTS (SELECT FROM refund_notices WHERE budget_id=$3)
 AND EXISTS (SELECT FROM memory_notes WHERE budget_id=$1 AND private_to=$2)
 AND NOT EXISTS (SELECT FROM memory_notes WHERE private_to=$5)
 AND NOT EXISTS (SELECT FROM audit_operations WHERE budget_id=$3)
 AND NOT EXISTS (SELECT FROM audit_history WHERE budget_id=$3)
 AND NOT EXISTS (SELECT FROM document_blobs WHERE key IN ($4,$6))`, shared, other, owned, key, user, billKey).Scan(&ok))
	require.True(t, ok)
	files, err := repo.PendingFiles(ctx)
	require.NoError(t, err)
	require.Contains(t, files, key)
	require.Contains(t, files, billKey)
	require.NoError(t, repo.FileDeleted(ctx, billKey))
	require.NoError(t, repo.FileDeleted(ctx, key))
}
