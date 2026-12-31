package bankexport

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/statementcheck"
	"github.com/stretchr/testify/require"
)

func TestSingleDayOrder(t *testing.T) {
	const header = "Date,Narration,Debit Amount,Credit Amount,Closing Balance\n"
	const early = "05/11/26 09:30:00,North Cafe,100,0,900\n"
	const late = "05/11/26 13:30:00,Travel refund,0,300,1200\n"
	for _, tc := range []struct {
		name, rows string
		firstLine  int
	}{
		{"chronological", early + late, 2},
		{"newest first", late + early, 3},
		{"balances only", "05/11/26,Travel refund,0,300,1200\n05/11/26,North Cafe,100,0,900\n", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := New().ExtractStatement(context.Background(), []byte(header+tc.rows), nil)
			require.NoError(t, err)
			s := res.Sections[0]
			check := statementcheck.Check(res)
			t.Logf("opening=%.2f closing=%.2f first line=%d verified=%t", *s.OpeningBalance, *s.ClosingBalance, s.Rows[0].Line, check.OK())
			require.Equal(t, tc.firstLine, s.Rows[0].Line)
			require.Equal(t, 1000.0, *s.OpeningBalance)
			require.Equal(t, 1200.0, *s.ClosingBalance)
			require.True(t, check.OK())
		})
	}
}

func TestSingleDayAmbiguousOrder(t *testing.T) {
	const csv = "Date,Description,Amount,Balance\n05/11/26,First,-100,900\n05/11/26,Second,100,1000\n"
	res, err := New().ExtractStatement(context.Background(), []byte(csv), nil)
	require.NoError(t, err)
	require.Equal(t, 2, res.Sections[0].Rows[0].Line, "both balance sequences fit")
}
