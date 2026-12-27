package postgres

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/google/uuid"
)

func TestPastStatementChoices(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	sources := NewTransactionSourceRepository(pool)

	userID, budgetID, accountID := uuid.New(), uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO auth_users (id) VALUES ($1)`, userID)
	exec(`INSERT INTO budgets (id, user_id, name) VALUES ($1, $2, 'B')`, budgetID, userID)
	exec(`INSERT INTO accounts (id, budget_id, name, type) VALUES ($1, $2, 'Card', 'creditCard')`, accountID, budgetID)
	ids := map[string]uuid.UUID{}
	for _, name := range []string{"Swiggy", "Zomato"} {
		ids[name] = uuid.New()
		exec(`INSERT INTO payees (id, budget_id, name) VALUES ($1, $2, $3)`, ids[name], budgetID, name)
	}
	for _, name := range []string{"food", "gifts", "fun"} {
		ids[name] = uuid.New()
		exec(`INSERT INTO categories (id, budget_id, name) VALUES ($1, $2, $3)`, ids[name], budgetID, name)
	}
	type paid struct{ payee, category, status string } // category "" is none
	ok := func(category string) paid { return paid{"Swiggy", category, "APPROVED"} }
	cases := map[string]struct {
		oldestFirst     []paid
		payee, category string
	}{
		"onlyonechoice":     {[]paid{ok("food")}, "Swiggy", "food"},
		"thesametwice":      {[]paid{ok("gifts"), ok("food"), ok("food")}, "Swiggy", "food"},
		"backtotheusual":    {[]paid{ok("food"), ok("gifts"), ok("food")}, "Swiggy", "food"},
		"oneoddpayment":     {[]paid{ok("food"), ok("food"), {"Zomato", "gifts", "MANUAL"}}, "Zomato", ""},
		"threeways":         {[]paid{ok("gifts"), ok("food"), ok("fun"), ok("gifts")}, "Swiggy", ""},
		"nocategorylast":    {[]paid{ok("food"), ok("")}, "Swiggy", ""},
		"nocategorybefore":  {[]paid{ok(""), ok("food")}, "Swiggy", ""},
		"waitingorrejected": {[]paid{ok("food"), {"Zomato", "gifts", "UNAPPROVED"}, {"Zomato", "gifts", "REJECTED"}}, "Swiggy", "food"},
		"onlywaiting":       {[]paid{{"Zomato", "gifts", "UNAPPROVED"}}, "", ""},
		"onlydeleted":       {[]paid{{"Zomato", "gifts", "deleted"}}, "", ""},
	}
	var keys []string
	for text, c := range cases {
		keys = append(keys, model.StatementTextKey(text))
		for i, p := range c.oldestFirst {
			id := uuid.New()
			status, deleted := p.status, p.status == "deleted"
			if deleted {
				status = "APPROVED"
			}
			var category *uuid.UUID
			if p.category != "" {
				at := ids[p.category]
				category = &at
			}
			day := time.Date(2026, time.Month(i+1), 5, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
			exec(`INSERT INTO transactions (id, budget_id, account_id, amount, date, payee_id, category_id, status, deleted)
				VALUES ($1, $2, $3, -30, $4, $5, $6, $7, $8)`, id, budgetID, accountID, day, ids[p.payee], category, status, deleted)
			exec(`INSERT INTO transaction_sources (budget_id, transaction_id, kind, raw_text, origin)
				VALUES ($1, $2, 'STATEMENT_LINE', $3, 'PIPELINE')`, budgetID, id, fmt.Sprintf("10%% %s 04%d", text, i))
		}
	}
	got, err := sources.PastStatementChoices(ctx, budgetID, append(keys, "unknownline"))
	if err != nil {
		t.Fatal(err)
	}
	if _, found := got["unknownline"]; found {
		t.Error("a line never seen has no choice")
	}
	for text, c := range cases {
		choice, found := got[text]
		var want *uuid.UUID
		if c.category != "" {
			at := ids[c.category]
			want = &at
		}
		if found != (c.payee != "") || choice.PayeeName != c.payee || (want == nil) != (choice.CategoryID == nil) ||
			want != nil && *want != *choice.CategoryID {
			t.Errorf("%s: %+v (found %v), want %q %q", text, choice, found, c.payee, c.category)
		}
	}
}

func TestReplaceStatementLinesKeepsTime(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	sources := NewTransactionSourceRepository(pool)

	userID, budgetID, accountID, importID, txnID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO auth_users (id) VALUES ($1)`, userID)
	exec(`INSERT INTO budgets (id, user_id, name) VALUES ($1, $2, 'B')`, budgetID, userID)
	exec(`INSERT INTO accounts (id, budget_id, name, type) VALUES ($1, $2, 'Card', 'creditCard')`, accountID, budgetID)
	exec(`INSERT INTO statement_imports (id, budget_id, file_name, file_hash) VALUES ($1, $2, 's.pdf', 'h')`, importID, budgetID)
	exec(`INSERT INTO transactions (id, budget_id, account_id, amount, date) VALUES ($1, $2, $3, -100, '2026-08-06')`,
		txnID, budgetID, accountID)

	at := time.Date(2026, 8, 6, 15, 19, 0, 0, time.UTC)
	points := 12
	err := sources.ReplaceStatementLines(ctx, budgetID, importID, []model.StatementLineSource{{
		TransactionID: txnID, RawText: "ACME", Direction: "DEBIT", Amount: 100, OccurredOn: "2026-08-06", OccurredAt: &at,
		RewardsPoints: &points,
	}})
	if err != nil {
		t.Fatal(err)
	}
	// The transactions list shows a transaction's time from its first source
	// that has one.
	var got *time.Time
	if err := pool.QueryRow(ctx, `SELECT occurred_at FROM transaction_sources
		WHERE transaction_id = $1 AND kind = 'STATEMENT_LINE'`, txnID).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got == nil || !got.Equal(at) {
		t.Fatalf("occurred_at = %v, want %v from the statement line", got, at)
	}
	// The detail panel's sources carry the points the statement printed.
	listed, err := sources.ListByTransaction(ctx, budgetID, txnID)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].RewardPoints == nil || *listed[0].RewardPoints != points {
		t.Fatalf("sources = %+v, want one with %d reward points", listed, points)
	}
}
