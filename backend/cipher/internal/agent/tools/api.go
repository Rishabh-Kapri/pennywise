package tools

import (
	"context"
	"fmt"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/google/uuid"
)

// planner is what go-pennywise-api works out. The tools ask it instead of doing
// the sums again, so an agent and the app show the same figures.
//
// It answers with the real names, some of them as free text. They leave only
// through names.text, or names.name for an id.
type planner interface {
	Forecast(ctx context.Context, days int, everyday bool) (model.Forecast, error)
	Bills(ctx context.Context) ([]model.Bill, error)
	CardDues(ctx context.Context) ([]model.CardDue, error)
	Owed(ctx context.Context) ([]model.ExpectedPayment, error)
	RefundNotices(ctx context.Context) ([]model.RefundNotice, error)
	Goals(ctx context.Context) (model.Goals, error)
	NetWorth(ctx context.Context, startMonth, endMonth string) (model.NetWorthReport, error)
	LoanHistories(ctx context.Context) ([]model.LoanHistory, error)
	LoanDetails(ctx context.Context) ([]LoanDetail, error)
	LoanLinks(ctx context.Context) (model.LoanLinks, error)
	LoanQuote(ctx context.Context, loan uuid.UUID, on string) (model.LoanQuote, error)
	GoalOptions(ctx context.Context) (model.GoalOptions, error)
	WaitingMessages(ctx context.Context) (model.WaitingMessages, error)
	Receipts(ctx context.Context) ([]model.ReceiptUploadView, error)
}

// LoanDetail is the part of a loan's details an agent may use. The API's answer
// also has the lender's account number, which must not even be read here.
type LoanDetail struct {
	AccountID       uuid.UUID `json:"accountId"`
	OriginalBalance float64   `json:"originalBalance"`
	StartDate       string    `json:"loanStartDate"`
}

// API is the planner over HTTP. The budget comes from ctx. The client logs
// paths, so never put what an agent wrote in one, bar an id or a month that was
// checked.
type API struct{ Client *transport.Client }

func (a API) Forecast(ctx context.Context, days int, everyday bool) (model.Forecast, error) {
	return transport.Get[model.Forecast](ctx, a.Client, fmt.Sprintf("/api/planning/forecast?days=%d&everyday=%t", days, everyday))
}

func (a API) Bills(ctx context.Context) ([]model.Bill, error) {
	return transport.Get[[]model.Bill](ctx, a.Client, "/api/bills")
}

func (a API) CardDues(ctx context.Context) ([]model.CardDue, error) {
	return transport.Get[[]model.CardDue](ctx, a.Client, "/api/bills/cards")
}

func (a API) Owed(ctx context.Context) ([]model.ExpectedPayment, error) {
	return transport.Get[[]model.ExpectedPayment](ctx, a.Client, "/api/expected-payments")
}

func (a API) RefundNotices(ctx context.Context) ([]model.RefundNotice, error) {
	return transport.Get[[]model.RefundNotice](ctx, a.Client, "/api/expected-payments/notices")
}

func (a API) Goals(ctx context.Context) (model.Goals, error) {
	return transport.Get[model.Goals](ctx, a.Client, "/api/planning/goals")
}

func (a API) LoanHistories(ctx context.Context) ([]model.LoanHistory, error) {
	return transport.Get[[]model.LoanHistory](ctx, a.Client, "/api/reports/loans")
}

func (a API) LoanDetails(ctx context.Context) ([]LoanDetail, error) {
	return transport.Get[[]LoanDetail](ctx, a.Client, "/api/loan-metadata")
}

func (a API) LoanLinks(ctx context.Context) (model.LoanLinks, error) {
	return transport.Get[model.LoanLinks](ctx, a.Client, "/api/loan-metadata/links")
}

func (a API) GoalOptions(ctx context.Context) (model.GoalOptions, error) {
	return transport.Get[model.GoalOptions](ctx, a.Client, "/api/planning/goals/options")
}

func (a API) WaitingMessages(ctx context.Context) (model.WaitingMessages, error) {
	return transport.Get[model.WaitingMessages](ctx, a.Client, "/api/messages/waiting")
}

func (a API) Receipts(ctx context.Context) ([]model.ReceiptUploadView, error) {
	return transport.Get[[]model.ReceiptUploadView](ctx, a.Client, "/api/receipts")
}

func (a API) NetWorth(ctx context.Context, startMonth, endMonth string) (model.NetWorthReport, error) {
	return transport.Get[model.NetWorthReport](ctx, a.Client, "/api/reports/networth?startMonth="+startMonth+"&endMonth="+endMonth)
}

func (a API) LoanQuote(ctx context.Context, loan uuid.UUID, on string) (model.LoanQuote, error) {
	return transport.Get[model.LoanQuote](ctx, a.Client, fmt.Sprintf("/api/loan-metadata/%s/prepayments/quote?on=%s", loan, on))
}
