package bankexport

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const splitColumns = "Date,Narration,Debit Amount,Credit Amount,Closing Balance\n"

// The balances still check out without the lost payment, so nothing later
// would catch it.
func TestUnreadableDate(t *testing.T) {
	const shop = "08/11/26,Stationery,100,0,900\n"
	for name, tc := range map[string]struct {
		csv    string
		record string
	}{
		"last row":              {splitColumns + shop + "31/11/26,Market,300,0,600\n", "3"},
		"first row":             {splitColumns + "31/11/26,Market,300,0,600\n" + "01/12/26,Shop,100,0,500\n", "2"},
		"middle row":            {splitColumns + shop + "31/11/26,Market,300,0,600\n01/12/26,Shop,100,0,500\n", "3"},
		"before the footer":     {splitColumns + shop + "31/11/26,Market,300,0,600\nTotal,,400,0,600\n", "3"},
		"after a footer":        {splitColumns + shop + "Page total,,100,0,900\n31/11/26,Market,300,0,600\n", "4"},
		"unknown format":        {splitColumns + shop + "09.11.2026,Market,300,0,600\n", "3"},
		"month name":            {splitColumns + shop + "Nov 9 2026,Market,300,0,600\n", "3"},
		"no such ISO day":       {splitColumns + shop + "2026-11-31T10:00:00,Market,300,0,600\n", "3"},
		"commas":                {splitColumns + shop + "\"31,11,2026\",Market,300,0,600\n", "3"},
		"amount unreadable too": {splitColumns + shop + "31/11/26,Market,3x0,0,600\n", "3"},
		"no balance column":     {"Date,Description,Amount\n08/11/26,Stationery,-100\n31/11/26,Market,-300\n", "3"},
		"empty":                 {splitColumns + shop + ",Market,300,0,600\n", "3"},
		"too narrow in Excel":   {splitColumns + shop + "########,Market,300,0,600\n", "3"},
		"newest first":          {splitColumns + "09/11/26,Market,300,0,600\n,Stationery,100,0,900\n", "3"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := New().ExtractStatement(context.Background(), []byte(tc.csv), nil)
			assert.ErrorContains(t, err, "unreadable date at CSV record "+tc.record)
		})
	}
}

func TestISOTimestamp(t *testing.T) {
	for stamp, clock := range map[string]string{
		"2026-11-09T13:45:12":           "13:45",
		"2026-11-09T09:10:12":           "09:10",
		"2026-11-09T13:45":              "13:45",
		"2026-11-09T13:45:12.123+05:30": "13:45",
		"2026-11-09T13:45:12Z":          "13:45",
		"2026-11-09T00:00:00":           "",
	} {
		t.Run(stamp, func(t *testing.T) {
			res, err := New().ExtractStatement(context.Background(),
				[]byte(splitColumns+"08/11/26,Stationery,100,0,900\n"+stamp+",Market,300,0,600\n"), nil)
			require.NoError(t, err)
			s := res.Sections[0]
			require.Len(t, s.Rows, 2)
			assert.Equal(t, "2026-11-09", s.Rows[1].Date)
			assert.Equal(t, clock, s.Rows[1].Time)
			assert.Equal(t, 600.0, *s.ClosingBalance)
		})
	}
}

// Lines after the rows that carry amounts but aren't payments.
func TestFooters(t *testing.T) {
	const rows = "01/11/26,Salary,0,100,1100\n02/11/26,Market,100,0,1000\n"
	const newestFirst = "02/11/26,Market,100,0,1000\n01/11/26,Salary,0,100,1100\n"
	for name, csv := range map[string]string{
		"total":               rows + "Total,,100,100,1000\n",
		"total, newest first": newestFirst + "Total,,100,100,1000\n",
		"one-sided total":     rows + "Total debits,,100,,1000\n",
		"total in narration":  rows + ",Total,100,100,1000\n",
		"closing balance":     rows + ",Closing Balance,,,1000\n",
		"period":              rows + "Nov 2026,Monthly total,100,100,1000\n",
		"date without money":  rows + "As on 30/11/2026,,,,1000\n30.11.2026,Generated,,,\n",
		"summary table": rows + "STATEMENT SUMMARY :-\n" +
			"Opening Balance,Dr Count,Cr Count,Debits,Credits,Closing Bal\n" +
			"\"1,00,00,000.00\",1,1,100.00,100.00,1000.00\n",
	} {
		t.Run(name, func(t *testing.T) {
			res, err := New().ExtractStatement(context.Background(), []byte(splitColumns+csv), nil)
			require.NoError(t, err)
			require.Len(t, res.Sections[0].Rows, 2)
			assert.Equal(t, 1000.0, *res.Sections[0].OpeningBalance)
		})
	}
}
