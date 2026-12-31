package tools

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// fakeAPI answers as go-pennywise-api does: real names, some as free text.
type fakeAPI struct{}

func (fakeAPI) Bills(context.Context) ([]model.Bill, error) {
	return []model.Bill{
		{ID: uuid.New(), Party: "Rent to Suresh", Account: "Suresh salary", AccountID: &bank, DueDate: "2026-05-01", Amount: 28000, Status: "upcoming", Connection: "9876543210"},
		{ID: uuid.New(), Party: "Electricity", AccountID: &bank, DueDate: "2026-04-14", Amount: 2250, Status: "unconfirmed"},
		{ID: uuid.New(), Party: "Rose Villa Society", DueDate: "2026-04-20", Amount: 500, Status: "upcoming", Autopay: true},
		{ID: uuid.New(), Party: "Suresh Kumar", DueDate: "2026-04-20", Amount: 400, Status: "upcoming"},
		{ID: uuid.New(), Party: "Swiggy", DueDate: "2026-04-10", Amount: 99, Status: "paid"},
		{ID: uuid.New(), Party: "Suresh's bill", Problem: "Couldn't read 1234", Status: "upcoming"},
		{ID: uuid.New(), Party: "Airtel", DueDate: "2026-05-19", Amount: 999, Status: "upcoming"}, // the 34th day
	}, nil
}

func (fakeAPI) CardDues(context.Context) ([]model.CardDue, error) {
	minimum := 1000.
	return []model.CardDue{{AccountID: card, Card: "Nominee card 1234", DueDate: "2026-04-25", Total: 20000, Minimum: &minimum, Paid: 600, Remaining: 19400, Status: "due"}}, nil
}

func (fakeAPI) Owed(context.Context) ([]model.ExpectedPayment, error) {
	due := "2026-04-30"
	return []model.ExpectedPayment{
		{Party: "Suresh", Kind: "lent", Amount: 1000, Received: 400, DueDate: &due, Status: "waiting", Note: "private note",
			Follow: &model.ExpectedFollow{State: "found", Text: "₹600 from Suresh Kumar came in"}, Suggestion: &model.ExpectedTransaction{Payee: "Suresh Kumar"}},
		{Party: "Swiggy", Kind: "refund", Amount: 50, Received: 50, Status: "received"},
	}, nil
}

func (fakeAPI) Forecast(_ context.Context, _ int, everyday bool) (model.Forecast, error) {
	other := id("00aa09")
	rent := model.PlanItem{Date: "2026-04-17", AccountID: bank, Name: "Rent to Suresh", Amount: -28000, Kind: "bill"}
	emi := model.PlanItem{Date: "2026-04-18", AccountID: bank, Name: "Rose Villa loan EMI", Amount: -24500, Kind: "loan", Estimated: true}
	return model.Forecast{From: "2026-04-16", Until: "2026-04-19", Everyday: everyday, EverydayPerDay: 900,
		Items: []model.PlanItem{
			rent, emi,
			{Date: "2026-04-18", AccountID: bank, Name: "Nominee card 1234 bill", Amount: -19400, Kind: "card"},
			{Date: "2026-04-18", AccountID: bank, Name: "SIP for Suresh", Amount: -500, Kind: "rule"},
			{Date: "2026-04-18", AccountID: bank, ToAccountID: &other, Name: "To Suresh", Amount: -100, Kind: "rule"},
			{Date: "2026-04-19", AccountID: bank, Name: "Suresh Kumar", Amount: 90000, Kind: "income"},
		},
		Accounts: []model.AccountForecast{
			{ID: bank, Name: "Suresh salary", Balance: 50000, Minimum: 5000, Balances: []float64{50000, 22000, -22500, 67500}, Lowest: -22500, LowestOn: "2026-04-18",
				Short: &model.Shortfall{Date: "2026-04-18", Balance: -22500, Amount: 27500, NextIncome: "2026-04-19", Items: []model.PlanItem{rent, emi},
					Transfer: &model.TransferIdea{FromID: bank, From: "Suresh salary", Amount: 27500, By: "2026-04-18"}}},
			{ID: card, Name: "Nominee card 1234", Balance: 30000, Balances: []float64{30000, 30000, 30000, 30100}, Lowest: 30000, LowestOn: "2026-04-16"},
		},
		Idle: model.IdleCash{Amount: 12.345},
		Notes: []string{"Left out: 1 bill more than 10 days late with no payment seen. Check Upcoming bills.", "Left out: 2 payments that look monthly. Track them under Upcoming bills to count them.",
			"Nominee card 1234 owes ₹200. Import a statement to see when it's due.", "Something new about Suresh."}}, nil
}

func TestUpcoming(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyExact, "get_upcoming", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"period":{"start_date":"2026-04-16","end_date":"2026-05-16"}`)
	// 2250 late + 28000 + 500 + 400 + 19400 card + 24500 EMI + 500 repeating.
	require.Contains(t, out, `"total_to_pay":75550,"past_due_with_no_payment_seen":2250`)
	require.Contains(t, out, `"name":"Rose Villa loan EMI","kind":"loan","amount":24500`, "the bills page has no EMIs")
	require.Contains(t, out, `"amount":19400,"minimum":400`, "what is left of the minimum")
	require.Contains(t, out, `"bills_the_user_must_complete":1`)
	require.Contains(t, out, `"total_owed_to_user":600`)
	require.Contains(t, out, `"possible_payment_to_confirm":true`)
	require.Contains(t, out, `"left_out":["2 payments that look monthly`, "the total isn't everything")
	require.Contains(t, out, "Nominee card 1234 owes ₹200")
	require.NotContains(t, out, "days late", "late bills are listed here")
	require.NotContains(t, out, "To Suresh", "moving money between own accounts isn't a payment")
	require.NotContains(t, out, "Airtel", "past the period")
	require.NotContains(t, out, "private note")

	out, err = call(t, newFake(), model.AgentPrivacyExact, "get_upcoming", `{"days":35}`)
	require.NoError(t, err)
	require.Contains(t, out, "Airtel")

	out, err = call(t, newFake(), model.AgentPrivacyTotals, "get_upcoming", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"total_to_pay":75550`)
	require.NotContains(t, out, `"to_pay"`)
	require.NotContains(t, out, `"owed_to_user"`)
}

func TestForecast(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyExact, "get_forecast", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"expected_in":90000,"expected_out":72400`, "without the transfer")
	require.Contains(t, out, `"all_bank_accounts":{"balance_now":80000,"balance_at_end":97600,"lowest":7500,"lowest_on":"2026-04-18"}`)
	require.Contains(t, out, `"everyday_spending":{"per_day":900,"counted":false}`)
	require.Contains(t, out, `"below_minimum":{"from":"2026-04-18","amount":27500,"next_money_in":"2026-04-19"`)
	require.NotContains(t, out, "Something new")

	out, err = call(t, newFake(), model.AgentPrivacyTotals, "get_forecast", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"accounts_below_minimum":1`)
	require.NotContains(t, out, `"accounts":`)
}

func TestNamesWithoutAnID(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyRedacted, "get_upcoming", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"name":"Electricity"`, "a plain word tells nothing")
	require.Contains(t, out, `"name":"Payee 00dd02"`, "the same name as in every other answer")
	require.Contains(t, out, `"name":"Loan 00aa03 EMI"`)
	require.Regexp(t, `"name":"Rent to [0-9a-f]{6}"`, out)

	out, err = call(t, newFake(), model.AgentPrivacyRedacted, "get_goals", `{}`)
	require.NoError(t, err)
	require.Regexp(t, `"name":"Goal [0-9a-f]{6}"`, out)

	hide := func(key, name string) string {
		return newNames(nil, Viewer{Privacy: model.AgentPrivacyRedacted, AliasKey: []byte(key)}).text("Bill", name)
	}
	require.Equal(t, hide("a", "Suresh Kumar"), hide("a", "suresh kumar"), "stable from call to call")
	require.NotEqual(t, hide("a", "Suresh Kumar"), hide("b", "Suresh Kumar"), "needs the key to check a guess")
}

type fakeSources struct{}

func (fakeSources) ListByTransaction(context.Context, uuid.UUID, uuid.UUID) ([]model.TransactionSource, error) {
	return []model.TransactionSource{{Kind: "EMAIL", RawText: "RAW BANK"}, {Kind: "SMS", RawText: "RAW BANK"}, {Kind: "EMAIL"}}, nil
}

func (fakeAPI) RefundNotices(context.Context) ([]model.RefundNotice, error) {
	return []model.RefundNotice{{Party: "Suresh", Amount: 899, ReceivedOn: "2026-04-11", Reference: "1234"}}, nil
}

var goalNote = "For when Suresh is out of work"

func (fakeAPI) Goals(context.Context) (model.Goals, error) {
	return model.Goals{Asks: 100, Leaves: 50, Goals: []model.GoalProgress{
		{PlanGoal: model.PlanGoal{Name: "Goa with Suresh", Kind: "spend"}, Target: 240000, Saved: 60000, Spent: 30000, Remaining: 150000, Monthly: 15000, Planned: 15000, Projected: "2027-10", OnTrack: true},
		{PlanGoal: model.PlanGoal{Name: "Rose Villa loan", Kind: "loan", LoanID: &loan}, Target: 777, Remaining: 777},
		{PlanGoal: model.PlanGoal{Name: "Rainy day", Kind: "emergency", Description: &goalNote, Accounts: []model.GoalAccount{{Name: "Rose Villa FD", Balance: 888}}}, Target: 5000, Saved: 888, Added: 40, Suggested: 25},
	}}, nil
}

func (fakeAPI) NetWorth(_ context.Context, start, end string) (model.NetWorthReport, error) {
	return model.NetWorthReport{Months: []model.NetWorthPoint{
		{Month: start, Assets: 100, Liabilities: -300, Loans: -250, NetWorth: -200},
		{Month: end, Assets: 150, Investments: 50, Liabilities: -290, Loans: -240, NetWorth: -140},
	}}, nil
}

func (fakeAPI) LoanHistories(context.Context) ([]model.LoanHistory, error) {
	return []model.LoanHistory{{AccountID: loan, Balance: 2459679.23, PrincipalPaid: 340320.77, InterestPaid: 1105179.23}, {AccountID: id("00aa08"), InterestPaid: 10}}, nil
}

func (fakeAPI) LoanDetails(context.Context) ([]LoanDetail, error) {
	return []LoanDetail{{AccountID: loan, OriginalBalance: 2800000, StartDate: "2022-01-05"}, {AccountID: id("00aa08"), OriginalBalance: 500, StartDate: "2020-01-05"}}, nil
}

func (fakeAPI) LoanLinks(context.Context) (model.LoanLinks, error) {
	return model.LoanLinks{
		Reviews:     []model.LoanReview{{SourceID: loan, Total: 30000, Payments: []model.LoanPaymentRef{{ID: id("00ff05"), Date: "2026-02-05"}, {ID: id("00ff06"), Date: "2026-03-05"}}}},
		Settlements: []model.LoanSettlement{{AccountID: id("00aa08"), SettledOn: "2025-01-05", Reference: "1234"}},
	}, nil
}

func (fakeAPI) LoanQuote(context.Context, uuid.UUID, string) (model.LoanQuote, error) {
	return model.LoanQuote{EMI: 24500, Rate: 8.5, NextDue: "2026-05-05"}, nil
}

func (fakeAPI) GoalOptions(context.Context) (model.GoalOptions, error) {
	return model.GoalOptions{Loans: []model.LoanOutlook{{ID: loan, Name: "Rose Villa loan", Payoff: "2041-08"}}}, nil
}

func (fakeAPI) WaitingMessages(context.Context) (model.WaitingMessages, error) {
	return model.WaitingMessages{Count: 21, Items: []model.WaitingMessage{
		{Source: "email", Reason: model.ReviewReasonPossibleDuplicate, ReceivedOn: "2026-04-15", Merchant: "9876543210@ybl", Amount: 3000, Direction: "debit", Currency: "INR"}}}, nil
}

func (fakeAPI) Receipts(context.Context) ([]model.ReceiptUploadView, error) {
	return []model.ReceiptUploadView{
		{Status: model.ReceiptUploadWaiting, AccountID: bank, Problem: "Suresh 1234", Draft: &model.ReceiptDraft{Shop: "Rose Villa Stores", Amount: 4321}},
		{Status: model.ReceiptUploadAdded, AccountID: bank},
	}, nil
}

func TestTransactionDetail(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyExact, "get_transaction", `{"id":"`+id("00ff01").String()+`"}`)
	require.NoError(t, err)
	require.Contains(t, out, `"recorded_from":["bank email","bank text"]`)
	require.Contains(t, out, `"payee":"Suresh Kumar"`)
	require.NotContains(t, out, "RAW BANK")
	require.NotContains(t, out, "private note")
}

func TestLoans(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyExact, "get_loans", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"open_loans":1,"total_owed":2459679.23,"total_emi_per_month":24500,"total_interest_paid":1105189.23,"payments_the_user_must_split":2`)
	require.Contains(t, out, `"rate_percent":8.5,"emi":24500,"next_emi":"2026-05-05","principal_paid":340320.77,"interest_paid":1105179.23,"ends":"2041-08"`)
	require.Contains(t, out, `"settled_on":"2025-01-05"`)
	out, err = call(t, newFake(), model.AgentPrivacyTotals, "get_loans", `{}`)
	require.NoError(t, err)
	require.NotContains(t, out, `"loans"`)
	_, err = call(t, newFake(), model.AgentPrivacyTotals, "get_loans", `{"loans":["Loan 00aa03"]}`)
	require.ErrorContains(t, err, "totals only")
}

func TestGoalsAndNetWorth(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyTotals, "get_goals", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"remaining":150000`)
	require.NotContains(t, out, "777", "one loan's balance is one account's")
	require.NotContains(t, out, "888", "so is what a goal's account holds")
	out, err = call(t, newFake(), model.AgentPrivacyExact, "get_goals", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"added_this_month":40,"suggested_per_month":25`)
	require.NotContains(t, out, goalNote, "the user's own words")
	require.NotContains(t, out, "Rose Villa FD")
	out, err = call(t, newFake(), model.AgentPrivacyExact, "get_net_worth", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"net_worth":-140,"change":60,"months":[{"month":"2025-05","net_worth":-200,"assets":100,"investments_in_assets":0,"debts":300,"loans_in_debts":250}`)
}

func TestReviews(t *testing.T) {
	out, err := call(t, newFake(), model.AgentPrivacyExact, "list_reviews", `{}`)
	require.NoError(t, err)
	// 2 payments, 21 messages, a bill, a receipt, a refund, money back and 2 loan payments.
	require.Contains(t, out, `"waiting":29`)
	require.Contains(t, out, `"kind":"bank_messages","count":21,"items":[{"date":"2026-04-15"`)
	require.Contains(t, out, `"amount":-3000,"why":"possible_duplicate"`)
	require.NotContains(t, out, "9876543210")
	require.NotContains(t, out, "4321", "nothing read off a receipt")
	require.NotContains(t, out, "Rose Villa Stores")
	out, err = call(t, newFake(), model.AgentPrivacyTotals, "list_reviews", `{}`)
	require.NoError(t, err)
	require.Contains(t, out, `"waiting":29`)
	require.NotContains(t, out, `"items"`)
}
