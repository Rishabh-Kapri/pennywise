package memory

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/receipt"

	"github.com/google/uuid"
)

const (
	// receiptMaxAge is how old a receipt may be before its date looks misread.
	receiptMaxAge = 365 * 24 * time.Hour
	// alikeAnswers is how many past answers are looked up for each item.
	alikeAnswers = 3
)

// Receipts remembers what was bought and where people put it, and uses that to
// file the next receipt.
type Receipts struct {
	Memory interface {
		SaveEpisode(ctx context.Context, e model.MemoryEpisode) (*model.MemoryEpisode, error)
		RecordAnswers(ctx context.Context, budgetID, episodeID uuid.UUID, answers []Answer) error
		RemoveFact(ctx context.Context, budgetID uuid.UUID, fact model.MemoryFact) error
		Recall(ctx context.Context, budgetID, userID uuid.UUID, text string, limit int) (model.MemoryRecall, error)
		Things(ctx context.Context, budgetID uuid.UUID) ([]string, error)
		FillVectors(ctx context.Context, budgetID uuid.UUID, limit int) (int, error)
	}
	Reads interface {
		Get(ctx context.Context, budgetID, transactionID uuid.UUID) (*model.ReceiptRead, error)
	}
	Transactions interface {
		GetById(ctx context.Context, budgetID, id uuid.UUID) (*model.Transaction, error)
	}
}

// Remember brings memory in line with a payment and its receipt as they are
// now. It works everything out from them, so it can run at any time and again.
func (r Receipts) Remember(ctx context.Context, budgetID, transactionID uuid.UUID) error {
	// Something may change while this waits for a model, whose own job could
	// finish first. So look once more at the end.
	for range 3 {
		before, err := r.now(ctx, budgetID, transactionID)
		if err != nil {
			return err
		}
		if err := r.save(ctx, budgetID, transactionID, before); err != nil {
			return err
		}
		after, err := r.now(ctx, budgetID, transactionID)
		if err != nil {
			return err
		}
		if before.same(after) {
			break
		}
	}
	// Whatever was saved while the embedding model was away.
	if _, err := r.Memory.FillVectors(ctx, budgetID, 50); err != nil {
		logger.Logger(ctx).Warn("memory: couldn't catch up on embeddings", "error", err)
	}
	return nil
}

// purchase is what a payment's receipt comes to in memory. With no episode it
// is forgotten; while waiting nothing changes.
type purchase struct {
	waiting bool
	episode *model.MemoryEpisode
	answers []Answer
}

func (p purchase) same(q purchase) bool {
	if p.waiting != q.waiting || (p.episode == nil) != (q.episode == nil) || p.episode != nil && p.episode.Text() != q.episode.Text() {
		return false
	}
	return slices.EqualFunc(p.answers, q.answers, func(a, b Answer) bool {
		return a.By == b.By && a.Thing == b.Thing && a.Chosen == b.Chosen
	})
}

func (r Receipts) now(ctx context.Context, budgetID, transactionID uuid.UUID) (purchase, error) {
	read, err := r.Reads.Get(ctx, budgetID, transactionID)
	if err != nil || read == nil {
		return purchase{}, err
	}
	txn, err := r.Transactions.GetById(ctx, budgetID, transactionID)
	if errors.Is(err, repository.ErrNotFound) || err == nil && (txn == nil || txn.Deleted || txn.Status == model.TransactionStatusRejected) {
		return purchase{}, nil
	}
	if err != nil {
		return purchase{}, err
	}
	if read.Receipt == nil {
		return purchase{waiting: true}, nil // being read again
	}
	things := []string{}
	for _, it := range read.Receipt.Items {
		if name := ThingBought(it.What, it.Name); name != "" && it.Amount > 0 && !slices.Contains(things, name) {
			things = append(things, name)
		}
	}
	if len(things) == 0 {
		return purchase{}, nil
	}
	summary := strings.Join(things, ", ")
	if read.Receipt.Shop != "" {
		summary = read.Receipt.Shop + ": " + summary
	}
	day, datedBy, err := boughtOn(*read, *txn)
	if err != nil {
		return purchase{}, err
	}
	facts := []model.MemoryFact{{Kind: model.MemoryFactTransaction, ID: transactionID}}
	for _, id := range read.DocumentIDs {
		facts = append(facts, model.MemoryFact{Kind: model.MemoryFactDocument, ID: id})
	}
	return purchase{
		episode: &model.MemoryEpisode{
			BudgetID: budgetID, UserID: read.RequestedBy, Kind: model.MemoryEpisodePurchase, Key: "receipt:" + transactionID.String(),
			Summary: summary, HappenedOn: day, DatedBy: datedBy, Facts: facts,
		},
		answers: answers(*read, *txn),
	}, nil
}

// ThingBought is how an item is remembered: in plain words, with the name on the
// receipt, which has the brand people ask by: "milk (AMUL TAAZA 500ML)".
func ThingBought(what, printed string) string {
	what, printed = oneLine(what), oneLine(printed)
	switch {
	case what == "" || strings.EqualFold(what, printed):
		return printed
	case printed == "":
		return what
	}
	return what + " (" + printed + ")"
}

func (r Receipts) save(ctx context.Context, budgetID, transactionID uuid.UUID, p purchase) error {
	if p.waiting {
		return nil
	}
	if p.episode == nil {
		return r.Memory.RemoveFact(ctx, budgetID, model.MemoryFact{Kind: model.MemoryFactTransaction, ID: transactionID})
	}
	saved, err := r.Memory.SaveEpisode(ctx, *p.episode)
	if err != nil || len(p.answers) == 0 {
		// No answer yet, such as after reading it again, unsays none given before.
		return err
	}
	return r.Memory.RecordAnswers(ctx, budgetID, saved.ID, p.answers)
}

// boughtOn is the day on the receipt, or the payment's when that can't be right.
func boughtOn(read model.ReceiptRead, txn model.Transaction) (time.Time, model.MemoryDatedBy, error) {
	paid, err := time.Parse(time.DateOnly, string(txn.Date))
	if err != nil {
		return paid, "", err
	}
	day, err := time.Parse(time.DateOnly, read.Receipt.Date)
	// An order can be paid for before it is billed.
	if err == nil && day.Before(paid.AddDate(0, 0, 32)) && paid.Sub(day) < receiptMaxAge {
		return day, model.MemoryDatedByReceipt, nil
	}
	return paid, model.MemoryDatedByPayment, nil
}

// answers are where people put the receipt's items. An item someone filed
// themselves always counts. The rest count as accepted once the payment is
// divided the way the receipt says and isn't waiting for approval.
func answers(read model.ReceiptRead, txn model.Transaction) []Answer {
	accepted := txn.Status != model.TransactionStatusUnapproved && dividedLike(*read.Receipt, txn)
	var out []Answer
	for _, it := range read.Receipt.Items {
		if it.What == "" || it.Amount <= 0 || it.CategoryID == nil {
			continue
		}
		switch {
		case it.ChosenBy != nil:
			out = append(out, Answer{By: *it.ChosenBy, Thing: it.What, Suggested: it.SuggestedID, Chosen: *it.CategoryID})
		case accepted && it.SuggestedID != nil:
			out = append(out, Answer{By: read.RequestedBy, Thing: it.What, Suggested: it.SuggestedID, Chosen: *it.CategoryID})
		}
	}
	return out
}

// dividedLike reports whether the payment has the split its receipt suggests.
func dividedLike(r model.Receipt, txn model.Transaction) bool {
	s := receipt.Suggest(r, math.Abs(txn.Amount))
	if s.Problem != "" {
		return false
	}
	paise := func(v float64) int64 { return int64(math.Round(math.Abs(v) * 100)) }
	has := map[uuid.UUID]int64{}
	for _, p := range txn.CategoryParts {
		has[p.CategoryID] += paise(p.Amount)
	}
	if len(has) == 0 && txn.CategoryID != nil {
		has[*txn.CategoryID] = paise(txn.Amount)
	}
	if len(has) != len(s.Parts) {
		return false
	}
	for _, p := range s.Parts {
		if p.CategoryID == nil || has[*p.CategoryID] != paise(p.Amount) {
			return false
		}
	}
	return true
}

// Known are the names the household's things already have, so the next receipt
// uses them too.
func (r Receipts) Known(ctx context.Context, budgetID uuid.UUID) ([]string, error) {
	return r.Memory.Things(ctx, budgetID)
}

// File gives a sorted receipt's items the categories people gave such things
// before. What is known exactly needs no model; the rest go to again with the
// answers most like them, which it may follow. Where people disagree, the item
// is left for them.
func (r Receipts) File(
	ctx context.Context, budgetID uuid.UUID, in model.Receipt, categories []model.CategorySimplified,
	again func(ctx context.Context, items []model.ReceiptItem, past []ports.PastAnswer) ([]ports.ReceiptPick, error),
) (model.Receipt, error) {
	offered := map[uuid.UUID]bool{}
	for _, c := range categories {
		offered[c.ID] = true
	}
	out := in
	out.Items = slices.Clone(in.Items)
	var open []int // items no answer settles
	var past []ports.PastAnswer
	known := map[string]bool{}
	for i := range out.Items {
		it := &out.Items[i]
		if it.What == "" {
			continue
		}
		// Nobody's episodes: only what the whole household may see.
		got, err := r.Memory.Recall(ctx, budgetID, uuid.Nil, it.What, alikeAnswers)
		if err != nil {
			return in, err
		}
		disputed := map[string]bool{}
		exact := false
		for _, n := range got.Notes {
			if n.Kind != model.MemoryCategory || n.CategoryID == nil {
				continue
			}
			disputed[n.SubjectKey] = n.Disputed
			if n.SubjectKey != subjectKey(it.What) || !offered[*n.CategoryID] && !n.Disputed {
				continue
			}
			exact = true
			if n.Disputed {
				it.CategoryID, it.Ask = nil, true
			} else {
				it.CategoryID = n.CategoryID
			}
		}
		if exact {
			continue
		}
		open = append(open, i)
		for _, a := range got.Answers {
			key := a.SubjectKey + a.CategoryID.String()
			if known[key] || !offered[*a.CategoryID] {
				continue
			}
			known[key] = true
			p := ports.PastAnswer{Thing: a.Subject, To: *a.CategoryID, Disputed: disputed[a.SubjectKey]}
			if a.Verdict == model.MemoryCorrected && a.SuggestedCategoryID != nil && offered[*a.SuggestedCategoryID] {
				p.From = a.SuggestedCategoryID
			}
			past = append(past, p)
		}
	}
	if len(open) == 0 || len(past) == 0 {
		return out, nil
	}
	items := make([]model.ReceiptItem, len(open))
	for i, at := range open {
		items[i] = out.Items[at]
	}
	picks, err := again(ctx, items, past)
	if err != nil {
		return out, err
	}
	for i, at := range open {
		it := &out.Items[at]
		if like := picks[i].Like; like != nil && like.Disputed {
			it.CategoryID, it.Ask = nil, true
		} else if picks[i].CategoryID != nil {
			it.CategoryID = picks[i].CategoryID
		}
	}
	return out, nil
}
