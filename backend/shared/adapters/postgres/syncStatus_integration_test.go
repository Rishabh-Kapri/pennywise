package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSyncStatus(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	user := uuid.New()
	_, err := m.pool.Exec(ctx, `INSERT INTO auth_users(id) VALUES($1)`, user)
	require.NoError(t, err)
	repo := NewSyncStatusRepository(m.pool)
	got, err := repo.SyncStatus(ctx, m.budgetID, user)
	require.NoError(t, err)
	require.False(t, got.Connected)
	require.Nil(t, got.IncompleteSince, "no mailbox means nothing to miss")

	account := user.String() + "@example.com"
	_, err = m.pool.Exec(ctx, `INSERT INTO mail_connections(provider,account,budget_ids,credentials,connected_by,last_sync_at) VALUES('gmail',$1,ARRAY[$2::uuid],'',$3,now()-interval '1 day')`, account, m.budgetID, user)
	require.NoError(t, err)
	_, err = m.pool.Exec(ctx, `INSERT INTO inbound_messages(budget_id,source,provider,external_id,status,outcome,report_job_id,reported_at,mail_account)
 VALUES($1,'email','gmail','a','done','transaction_created',gen_random_uuid(),now()-interval '3 days',$2),($1,'email','gmail','b','done','not_transaction',gen_random_uuid(),now(),$2)`, m.budgetID, account)
	require.NoError(t, err)
	got, err = repo.SyncStatus(ctx, m.budgetID, user)
	require.NoError(t, err)
	require.True(t, got.Connected)
	require.Nil(t, got.IncompleteSince)
	require.Len(t, got.Mailboxes, 1)
	require.NotNil(t, got.Mailboxes[0].LastImportAt)
	require.Equal(t, got.LastImportAt, got.Mailboxes[0].LastImportAt, "the skipped email isn't an import")

	for _, set := range []string{`status='needs_reconnect'`, `paused_at=now()`, `last_sync_at=now()-interval '3 days'`} {
		tx, err := m.pool.Exec(ctx, `UPDATE mail_connections SET status='active',paused_at=NULL,last_sync_at=now()-interval '1 day' WHERE account=$1`, account)
		require.NoError(t, err)
		require.EqualValues(t, 1, tx.RowsAffected())
		_, err = m.pool.Exec(ctx, `UPDATE mail_connections SET `+set+` WHERE account=$1`, account)
		require.NoError(t, err)
		got, err = repo.SyncStatus(ctx, m.budgetID, uuid.New())
		require.NoError(t, err)
		require.NotNil(t, got.IncompleteSince, set)
		require.Empty(t, got.Mailboxes, "another member's mailbox stays private")
	}
}
