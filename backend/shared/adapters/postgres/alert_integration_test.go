package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAlerts(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	me, other := uuid.New(), uuid.New()
	mustExec(t, m.pool, `INSERT INTO auth_users(id) VALUES($1),($2)`, me, other)
	repo, b := NewAlertRepository(m.pool), m.budgetID
	bill := model.Alert{Key: "bill:1:due", Kind: "bill", Title: "Power", Body: "₹100"}
	mine := model.Alert{Key: "sync:1", Kind: "sync", Title: "Gmail", Body: "Reconnect", UserID: &me}
	list := func(user uuid.UUID) []model.Alert {
		t.Helper()
		got, err := repo.Alerts(ctx, b, user)
		require.NoError(t, err)
		return got
	}
	pushed := func() int {
		t.Helper()
		got, err := repo.ClaimPushes(ctx, b)
		require.NoError(t, err)
		return len(got)
	}
	sync := func(changed bool, current []model.Alert) {
		t.Helper()
		got, err := repo.SyncAlerts(ctx, b, current)
		require.NoError(t, err)
		require.Equal(t, changed, got)
	}
	sync(true, []model.Alert{bill, mine})
	sync(false, []model.Alert{bill, mine})
	require.Len(t, list(me), 2)
	require.Len(t, list(other), 1)
	require.Equal(t, 2, pushed())

	// A partial payment rewords it without another push, and keeps it read.
	require.NoError(t, repo.ReadAlerts(ctx, b, other, nil))
	bill.Body = "₹40"
	sync(true, []model.Alert{bill})
	require.Zero(t, pushed())
	require.Equal(t, "₹40", list(other)[0].Body)
	require.True(t, list(other)[0].Read)
	require.False(t, list(me)[0].Read)
	require.Len(t, list(me), 1, "the reconnected mailbox is resolved")

	sync(true, nil)
	require.Empty(t, list(me))
	sync(true, []model.Alert{bill})
	require.Len(t, list(me), 1, "an unlinked payment brings it back")
	require.Zero(t, pushed(), "but quietly")
}
