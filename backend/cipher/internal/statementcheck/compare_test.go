package statementcheck

import (
	"testing"

	"github.com/stretchr/testify/require"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func line(date, text string, amount float64, dir sharedModel.StatementDirection, balance *float64) sharedModel.StatementRow {
	return sharedModel.StatementRow{Date: date, Description: text, Amount: amount, Direction: dir, Balance: balance}
}

func statementOf(rows ...sharedModel.StatementRow) sharedModel.StatementExtractResponse {
	return res(sharedModel.StatementSection{Kind: bank, Rows: rows})
}

func TestCompare(t *testing.T) {
	rent := line("2026-12-01", "UPI-RAMESH PATIL-RENT DECEMBER-ramesh@okbank", 20000, debit, f(80000))
	tea := line("2026-12-03", "UPI-TEA STALL-tea@ybl", 20, debit, f(79980))
	tea2 := line("2026-12-03", "UPI-TEA STALL-tea@ybl", 20, debit, f(79960))
	salary := line("2026-12-05", "NEFT CR-ACME LTD-SALARY", 90000, credit, f(169960))
	truth := statementOf(rent, tea, tea2, salary)

	t.Run("all right, though worded differently and in two sections", func(t *testing.T) {
		short := rent
		short.Description = "UPI-RAMESH PATIL-RENT DEC"
		noBalance := salary
		noBalance.Balance = nil
		got := Compare(truth, res(sharedModel.StatementSection{Rows: []sharedModel.StatementRow{short, tea}}, sharedModel.StatementSection{Rows: []sharedModel.StatementRow{tea2, noBalance}}))
		require.Equal(t, 4, got.Right)
		require.Empty(t, got.Wrong)
		require.Empty(t, got.Missing)
		require.Empty(t, got.Extra)
		require.Equal(t, [2]string{"2026-12-01", "2026-12-05"}, [2]string{got.BankFrom, got.BankTo})
	})
	t.Run("each mistake is told as what it is", func(t *testing.T) {
		cheaper, flipped, invented := rent, salary, line("2026-12-04", "CLOSING BALANCE", 555, debit, nil)
		cheaper.Amount, flipped.Direction, flipped.Date = 2000, debit, "2026-12-06"
		got := Compare(truth, statementOf(cheaper, tea, invented, flipped))
		require.Equal(t, 1, got.Right)
		require.Equal(t, []Difference{
			{Bank: rent, Read: cheaper, Wrong: []string{"amount"}},
			{Bank: salary, Read: flipped, Wrong: []string{"date", "direction"}},
		}, got.Wrong)
		require.Equal(t, []sharedModel.StatementRow{tea2}, got.Missing, "one of two equal payments was left out")
		require.Equal(t, []sharedModel.StatementRow{invented}, got.Extra)
	})
	t.Run("a row read twice is one too many", func(t *testing.T) {
		got := Compare(statementOf(rent), statementOf(rent, rent))
		require.Equal(t, 1, got.Right)
		require.Len(t, got.Extra, 1)
	})
	t.Run("the same amount weeks apart is another payment", func(t *testing.T) {
		other := line("2026-12-25", "ATM WITHDRAWAL", 20000, debit, nil)
		got := Compare(statementOf(rent), statementOf(other))
		require.Zero(t, got.Right)
		require.Len(t, got.Missing, 1)
		require.Len(t, got.Extra, 1)
	})
	t.Run("rows of nothing don't count", func(t *testing.T) {
		require.Equal(t, 1, Compare(statementOf(rent), statementOf(line("2026-12-01", "OPENING", 0, credit, f(100000)), rent)).Right)
	})
	t.Run("nothing was read", func(t *testing.T) {
		got := Compare(truth, res())
		require.Len(t, got.Missing, 4)
		require.Equal(t, 4, got.Rows)
	})
	t.Run("reward points are compared when both files have them", func(t *testing.T) {
		points := func(r sharedModel.StatementRow, n int) sharedModel.StatementRow {
			r.RewardPoints = &n
			return r
		}
		bank := statementOf(points(rent, 400), points(tea, 0), points(salary, -12))
		got := Compare(bank, statementOf(points(rent, 40), tea, points(salary, -12)))
		require.Equal(t, 2, got.Right, "none and zero are the same")
		require.Equal(t, []string{"points"}, got.Wrong[0].Wrong)
		got = Compare(bank, statementOf(rent, tea, salary))
		require.Equal(t, 3, got.Right)
		require.Equal(t, 2, got.PointsUnread, "told once, not on every row")
		require.Zero(t, Compare(statementOf(rent), statementOf(points(rent, 400))).PointsUnread)
	})
}
