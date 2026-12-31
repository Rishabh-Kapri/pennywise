package bankexport

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSplitAmountColumns(t *testing.T) {
	const header = "Date,Narration,Debit Amount,Credit Amount,Closing Balance\n"
	const conflict = "12/11/26,Bookstore,200,50,850\n"
	const valid = "11/11/26,Postage,25,0,1000\n"
	for _, tc := range []struct{ rows, record string }{
		{conflict + valid, "CSV record 2"},
		{valid + conflict, "CSV record 3"},
	} {
		t.Run(tc.record, func(t *testing.T) {
			_, err := New().ExtractStatement(context.Background(), []byte(header+tc.rows), nil)
			require.ErrorContains(t, err, tc.record)
			t.Log(err)
		})
	}
	for _, unused := range []string{"", "0.00", "-"} {
		rows := "12/11/26,Bookstore,200," + unused + ",800\n13/11/26,Refund," + unused + ",50,850\n"
		res, err := New().ExtractStatement(context.Background(), []byte(header+rows), nil)
		require.NoError(t, err)
		require.Len(t, res.Sections, 1)
		section := res.Sections[0]
		require.Len(t, section.Rows, 2)
		require.Equal(t, -200.0, section.Rows[0].SignedAmount())
		require.Equal(t, 50.0, section.Rows[1].SignedAmount())
	}
}
