package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/stretchr/testify/require"
)

// Rows written before transactions.status got its NOT NULL default
// (migrations/sql/00004_transactions.sql) hold NULL. Reading them into the
// non-pointer model field is what made every single-row lookup of such a
// transaction fail, so the fallback has to hold for each read path.
func TestTransactionStatusOfLegacyRows(t *testing.T) {
	pool := testPool(t)
	approved, empty := "APPROVED", ""
	for _, tt := range []struct {
		name string
		in   *string
		want model.TransactionStatus
	}{
		{"null legacy row", nil, model.TransactionStatusManual},
		{"empty value", &empty, model.TransactionStatusManual},
		{"stored status", &approved, model.TransactionStatusApproved},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var got model.TransactionStatus
			require.NoError(t, pool.QueryRow(context.Background(),
				`SELECT `+transactionStatus+` FROM (VALUES ($1::text)) transactions(status)`, tt.in).Scan(&got))
			require.Equal(t, tt.want, got)
		})
	}
}
