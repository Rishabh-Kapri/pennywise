// Package cloud puts a model behind an allow list: every cloud model, and one on
// the owner's server when its privacy settings say redacted. A message is rebuilt from words and numbers known to be safe, with
// blanks for the rest (privacy.AllowListBlanks), and the model's answer gets
// the real words back here. Categories are chosen from the shop's name alone,
// and only when it is surely a shop's.
package cloud

import (
	"cmp"
	"context"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/billread"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

const blankNote = "Some words were hidden for privacy and replaced by blanks such as [name 2]. Copy a blank exactly as it stands, brackets included, wherever its value belongs in your answer.\n\n"

// Checker decides what a message is.
type Checker struct{ Next ports.CheckTransaction }

func (c Checker) Check(ctx context.Context, msg ports.Message) (ports.TxnVerdict, error) {
	return c.Next.Check(privacy.WithRebuilt(ctx), ports.Message{Body: rebuild(msg.LinesText()).text})
}

// Extractor reads a payment or a bill.
type Extractor struct{ Next ports.ExtractTxn }

func (e Extractor) Extract(ctx context.Context, msg ports.Message) (ports.ExtractedEntities, error) {
	r := rebuild(msg.LinesText())
	got, err := e.Next.Extract(privacy.WithRebuilt(ctx), ports.Message{Body: blankNote + r.text})
	if err != nil {
		return got, err
	}
	// Without a name there may still be a payment address.
	got.Merchant = cmp.Or(r.name(got.Merchant), r.restore(got.Merchant))
	got.Account = r.restore(got.Account)
	return got, nil
}

func (e Extractor) ExtractBill(ctx context.Context, msg ports.Message) (model.BillNotice, error) {
	r := rebuild(msg.LinesText())
	got, err := e.Next.ExtractBill(privacy.WithRebuilt(ctx), ports.Message{Body: blankNote + r.text})
	if err != nil {
		return got, err
	}
	got.Biller = r.name(got.Biller)
	// The model sees no customer numbers, so its answer can't have one.
	got.Connection = billread.FromText(r.original).Connection
	return got, nil
}

// ExtractRefund hides the order number like any other, so there is none.
func (e Extractor) ExtractRefund(ctx context.Context, msg ports.Message) (model.RefundRead, error) {
	r := rebuild(msg.LinesText())
	got, err := e.Next.ExtractRefund(privacy.WithRebuilt(ctx), ports.Message{Body: blankNote + r.text})
	if err != nil {
		return got, err
	}
	got.Party, got.Reference = r.name(got.Party), ""
	return got, nil
}

// Verifier checks what was read against the message.
type Verifier struct{ Next ports.Verifier }

func (v Verifier) Verify(ctx context.Context, msg ports.Message, read ports.ExtractedEntities) (ports.VerifyResult, error) {
	r := rebuild(msg.LinesText())
	merchant, ok := r.find(read.Merchant)
	account := utils.CleanAccountString(read.Account)
	if !ok || !strings.Contains(r.original, account) {
		logger.Logger(ctx).Info("what was read isn't in the message, so no model was asked", "merchant", ok)
		return ports.VerifyResult{}, nil
	}
	// The account is only its last four digits: a blank for the bank's name
	// made the model reject payments that were read right.
	read.Account = account[max(0, len(account)-4):]
	if !strings.Contains(r.text, read.Account) {
		read.Account = ""
	}
	read.Merchant = merchant
	got, err := v.Next.Verify(privacy.WithRebuilt(ctx), ports.Message{Body: blankNote + r.text}, read)
	if err != nil {
		return got, err
	}
	got.Ref, got.VPA = r.ref(), r.vpa()
	return got, nil
}

// Predictor picks a category from a shop's name and the amount. Any other name
// stays here, and the message goes to Review.
type Predictor struct {
	Next ports.PredictTxn
	// Categories has the budget's own names. Next is offered [Categories].
	Categories repository.CategoryRepository
}

func (p Predictor) Predict(ctx context.Context, msg ports.Message, read ports.ExtractedEntities) (ports.PredictionResult, error) {
	r := rebuild(msg.LinesText())
	if why := r.hold(read.Merchant); why != "" {
		logger.Logger(ctx).Info("payee not sent to the model", "why", why)
		return ports.PredictionResult{
			PayeeName: read.Merchant,
			Reasoning: "The payee's name wasn't sent to the model: " + why + ".",
		}, nil
	}
	got, err := p.Next.Predict(privacy.WithRebuilt(ctx), ports.Message{},
		ports.ExtractedEntities{Merchant: read.Merchant, Amount: read.Amount, Direction: read.Direction})
	if err != nil || got.CategoryID == nil {
		return got, err
	}
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return got, err
	}
	all, err := p.Categories.GetAllSimplified(ctx, budgetID)
	for _, c := range all {
		if c.ID == *got.CategoryID {
			got.CategoryName = c.Name
		}
	}
	return got, err
}

// Categories offers a budget's categories in safe words. One that has none, or
// reads the same as another without its other words, is left out. An answer is matched on this side and keeps the category's ID.
type Categories struct{ repository.CategoryRepository }

func (c Categories) GetAllSimplified(ctx context.Context, budgetID uuid.UUID) ([]model.CategorySimplified, error) {
	all, err := c.CategoryRepository.GetAllSimplified(ctx, budgetID)
	if err != nil {
		return nil, err
	}
	out := make([]model.CategorySimplified, 0, len(all))
	count := map[string]int{}
	for _, category := range all {
		count[strings.ToLower(privacy.SafeCategory(category.Name))]++
	}
	for _, category := range all {
		name := privacy.SafeCategory(category.Name)
		if name == "" || count[strings.ToLower(name)] > 1 || model.IsUncategorized(category.Name) {
			continue
		}
		category.Name, category.Description = name, privacy.SafeCategory(category.Description)
		out = append(out, category)
	}
	return out, nil
}
