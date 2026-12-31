package bankexport

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTypeHeader(t *testing.T) {
	for _, h := range []string{"Direction", "Type", "Transaction Type"} {
		t.Run(h, func(t *testing.T) {
			csv := "Date,Description,Amount," + h + ",Balance\n01/11/26,Corner shop,10,Debit,90\n02/11/26,Refund,20,Credit,110"
			res, err := New().ExtractStatement(context.Background(), []byte(csv), nil)
			require.NoError(t, err)
			require.Len(t, res.Sections, 1)
			s := res.Sections[0]
			require.Len(t, s.Rows, 2)
			require.NotNil(t, s.OpeningBalance)
			require.NotNil(t, s.ClosingBalance)
			t.Logf("first=%+.2f second=%+.2f opening=%.2f closing=%.2f", s.Rows[0].SignedAmount(), s.Rows[1].SignedAmount(), *s.OpeningBalance, *s.ClosingBalance)
			require.Equal(t, -10.0, s.Rows[0].SignedAmount())
			require.Equal(t, 20.0, s.Rows[1].SignedAmount())
			require.Equal(t, 100.0, *s.OpeningBalance)
			require.Equal(t, 110.0, *s.ClosingBalance)
		})
	}
}

func TestAmbiguousAmounts(t *testing.T) {
	for name, csv := range map[string]string{
		"no direction": "Date,Description,Amount\n01/11/26,Shop,10",
		"methods":      "Date,Description,Amount,Type\n01/11/26,Shop,10,UPI\n02/11/26,Refund,20,Card",
		"partial":      "Date,Description,Amount,Transaction Type\n01/11/26,Shop,10,Debit\n02/11/26,Refund,20,",
		"mixed":        "Date,Description,Amount,Type\n01/11/26,Shop,10,UPI\n02/11/26,Refund,20,Credit",
	} {
		t.Run(name, func(t *testing.T) {
			res, err := New().ExtractStatement(context.Background(), []byte(csv), nil)
			t.Logf("sections=%d error=%v", len(res.Sections), err)
			require.ErrorContains(t, err, "direction")
			require.Empty(t, res.Sections)
		})
	}
}

func TestTypeControls(t *testing.T) {
	for name, csv := range map[string]string{
		"methods with later sign": "Date,Description,Amount,Type\n01/11/26,Refund,20,UPI\n02/11/26,Shop,-10,Card",
		"explicit direction wins": "Date,Description,Amount,Type,Direction\n01/11/26,Refund,20,Debit,Credit\n02/11/26,Shop,10,Credit,Debit",
		"split wins":              "Date,Description,Debit,Credit,Type\n01/11/26,Refund,,20,Debit\n02/11/26,Shop,10,,Credit",
		"abbreviations":           "Date,Description,Amount,TRANSACTION_TYPE\n01/11/26,Refund,20,Cr.\n02/11/26,Shop,10,DR",
	} {
		t.Run(name, func(t *testing.T) {
			res, err := New().ExtractStatement(context.Background(), []byte(csv), nil)
			require.NoError(t, err)
			require.Len(t, res.Sections, 1)
			rows := res.Sections[0].Rows
			require.Len(t, rows, 2)
			require.Equal(t, 20.0, rows[0].SignedAmount())
			require.Equal(t, -10.0, rows[1].SignedAmount())
		})
	}
}

func TestExplicitCredits(t *testing.T) {
	for _, amount := range []string{"+20", "20 Cr", "INR +20"} {
		csv := "Date,Description,Amount,Type\n01/11/26,Refund," + amount + ",UPI"
		res, err := New().ExtractStatement(context.Background(), []byte(csv), nil)
		require.NoError(t, err)
		require.Len(t, res.Sections, 1)
		require.Len(t, res.Sections[0].Rows, 1)
		require.Equal(t, 20.0, res.Sections[0].Rows[0].SignedAmount())
	}
}

func TestConflictingAmountDirection(t *testing.T) {
	for _, header := range []string{"Type", "Transaction Type", "Direction", "Dr/Cr"} {
		for _, fields := range []string{"-10,Credit", "10 Cr,Debit", "INR +10,Debit", "(10),Credit", "10 Dr,Credit"} {
			t.Run(header+"/"+fields, func(t *testing.T) {
				csv := "Date,Description,Amount," + header + "\n01/11/26,Refund,20,Credit\n02/11/26,Shop," + fields
				res, err := New().ExtractStatement(context.Background(), []byte(csv), nil)
				if err == nil {
					t.Fatalf("%s parsed as %+.2f", fields, res.Sections[0].Rows[1].SignedAmount())
				}
				t.Log(err)
				require.ErrorContains(t, err, "conflicting payment direction at CSV record 3")
				require.Empty(t, res.Sections)
			})
		}
	}
}

func TestMatchingAmountDirection(t *testing.T) {
	for _, header := range []string{"Type", "Direction"} {
		csv := "Date,Description,Amount," + header + "\n01/11/26,Shop,-10,Debit\n02/11/26,Refund,10 Cr,Credit"
		res, err := New().ExtractStatement(context.Background(), []byte(csv), nil)
		require.NoError(t, err)
		require.Len(t, res.Sections, 1)
		rows := res.Sections[0].Rows
		require.Len(t, rows, 2)
		require.Equal(t, -10.0, rows[0].SignedAmount())
		require.Equal(t, 10.0, rows[1].SignedAmount())
	}
}
