package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// paymentMatcher finds a transaction that already is the payment in a message.
type paymentMatcher struct {
	transactions repository.TransactionRepository
	sources      repository.TransactionSourceRepository
}

// paymentMatch is what paymentMatcher found: the transaction itself, or one
// that may be it and why.
type paymentMatch struct {
	txn          *model.Transaction
	otherChannel bool // another channel's message created it, or a person says it's the same
	possible     *uuid.UUID
	reason       string
}

// find looks for the payment by its dedupe hashes, then among what other
// channels, a person or a statement added. The email and SMS of one payment
// can arrive together, so it first takes the lock that lets only one of them
// look for the other's transaction at a time.
func (s paymentMatcher) find(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	amount float64,
	hashes paymentHashes,
	p model.TransactionCreatePayload,
) (paymentMatch, error) {
	if err := s.transactions.LockForDedupe(ctx, budgetID, accountID, amount); err != nil {
		return paymentMatch{}, err
	}
	chosen, err := s.chosen(ctx, budgetID, p.SameAs)
	if err != nil {
		return paymentMatch{}, err
	}
	if chosen != nil {
		return paymentMatch{txn: chosen, otherChannel: true}, nil
	}
	existing, err := s.byOlderHash(ctx, budgetID, amount, hashes)
	if err != nil || existing != nil || p.AllowDuplicate {
		return paymentMatch{txn: existing}, err
	}
	match, maybe, err := s.otherChannelMatch(ctx, budgetID, accountID, amount, p)
	if err != nil {
		return paymentMatch{}, err
	}
	if match != nil {
		return paymentMatch{txn: match, otherChannel: true}, nil
	}
	if maybe != nil {
		return paymentMatch{possible: &maybe.TransactionID, reason: otherChannelReason(*maybe, amount)}, nil
	}
	// One added by hand or from a statement has no message to compare
	// with, so it can't be sure either: a person decides.
	hand, err := s.unsourcedMatch(ctx, budgetID, accountID, amount, p)
	if err != nil || hand == nil {
		return paymentMatch{}, err
	}
	return paymentMatch{possible: &hand.TransactionID, reason: unsourcedReason(*hand)}, nil
}

// chosen is the payment a person said in Review this message is, or nil. If it
// was deleted since, the message is treated like any other.
func (s paymentMatcher) chosen(ctx context.Context, budgetID uuid.UUID, id *uuid.UUID) (*model.Transaction, error) {
	if id == nil {
		return nil, nil
	}
	same, err := s.transactions.GetById(ctx, budgetID, *id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && same.Deleted) {
		return nil, nil
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeTransactionLookupFailed, "get the payment chosen in Review", err)
	}
	return same, nil
}

// paymentHashes identify a payment. current is what new transactions are saved
// with; text and legacyRef are what older ones may hold.
type paymentHashes struct {
	current, text, legacyRef string
}

func hashPayment(accountID uuid.UUID, date string, amount float64, text, ref string) paymentHashes {
	// The whole text is in the older hash, so the same payment's email and SMS
	// differ. A bank reference is the same in both.
	h := paymentHashes{text: utils.Hash(accountID.String() + date + fmt.Sprintf("%.2f", amount) + text)}
	h.current = h.text
	// The signed amount is in the ref hash: a ref read wrongly (a helpline
	// number, a short auth code) can repeat across payments, and two payments
	// with one ref but different amounts aren't one payment. Rows saved
	// before held the ref alone; one of those counts only for the same amount.
	if ref = normalRef(ref); ref != "" {
		h.current = utils.Hash(accountID.String() + "|ref|" + ref + "|" + fmt.Sprintf("%.2f", amount))
		h.legacyRef = utils.Hash(accountID.String() + "|ref|" + ref)
	}
	return h
}

// byOlderHash finds a transaction saved before its message's ref was hashed as
// it is now. Importing that email again must still find it.
func (s paymentMatcher) byOlderHash(
	ctx context.Context,
	budgetID uuid.UUID,
	amount float64,
	hashes paymentHashes,
) (*model.Transaction, error) {
	if hashes.current == hashes.text {
		return nil, nil
	}
	existing, err := s.transactions.FindByDedupeHash(ctx, budgetID, hashes.text)
	if err != nil || existing != nil {
		return existing, err
	}
	existing, err = s.transactions.FindByDedupeHash(ctx, budgetID, hashes.legacyRef)
	if err != nil || existing == nil || math.Abs(existing.Amount-amount) >= 0.005 {
		return nil, err
	}
	return existing, nil
}

// otherChannelWindow is how far apart an email and an SMS can say one payment
// happened. Banks send both within seconds, with the time to the second.
const otherChannelWindow = 2 * time.Minute

// unsourcedWindowDays is how far apart a message and a transaction added
// without one can be dated and still be one payment: a payment made late at
// night, or entered a day later.
const unsourcedWindowDays = 2

// unsourcedMatch finds a transaction no email or SMS created, within
// unsourcedWindowDays of the message's date. Manual and statement amounts
// must match exactly. A bill can differ by up to a rupee.
func (s paymentMatcher) unsourcedMatch(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	amount float64,
	p model.TransactionCreatePayload,
) (*model.UnsourcedMatch, error) {
	on := paymentDay(p)
	if on.IsZero() {
		return nil, nil
	}
	found, err := s.sources.FindUnsourced(ctx, model.SourceMatchQuery{
		BudgetID: budgetID, AccountID: accountID, Amount: amount, On: on,
	}, unsourcedWindowDays)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// otherChannelMatch finds the transaction another channel's message already
// created for this payment. Two messages giving different bank references are
// different payments, and the same reference is the same one. Without both,
// it goes by account, amount and the time each message gives (card alerts
// have no reference). When a time is missing it can't be sure, and returns the
// transaction as maybe instead.
func (s paymentMatcher) otherChannelMatch(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	amount float64,
	p model.TransactionCreatePayload,
) (match *model.Transaction, maybe *model.SourceMatchCandidate, err error) {
	src := p.Source
	if src == nil || (src.Kind != "EMAIL" && src.Kind != "SMS") {
		return nil, nil, nil
	}
	on := paymentDay(p)
	if on.IsZero() {
		return nil, nil, nil
	}
	q := model.SourceMatchQuery{
		BudgetID: budgetID, AccountID: accountID, Amount: amount, Kind: src.Kind, On: on, Text: src.Text,
	}
	// Only a reference read from the alert itself can identify a generated transfer leg.
	bankAmount, parseErr := strconv.ParseFloat(src.Amount, 64)
	if ref := normalRef(src.Ref); len(ref) >= 6 && !p.Message.UnverifiedEmail() &&
		parseErr == nil && bankAmount == math.Abs(amount) && (src.Currency == "" || src.Currency == "INR") &&
		((amount < 0 && src.Direction == "DEBIT") || (amount > 0 && src.Direction == "CREDIT")) {
		c, err := s.sources.FindTransferByRef(ctx, q, ref, unsourcedWindowDays)
		if err != nil {
			return nil, nil, err
		}
		if c != nil {
			return &model.Transaction{ID: c.TransactionID, BudgetID: budgetID, CreatedAt: c.CreatedAt}, nil, nil
		}
	}
	candidates, err := s.sources.FindCrossChannel(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	ref := cmp.Or(normalRef(src.Ref), normalRef(p.Entities.Ref))
	var (
		best    *model.SourceMatchCandidate
		bestGap time.Duration
	)
	for i := range candidates {
		c := &candidates[i]
		if theirs := normalRef(c.Ref); ref != "" && theirs != "" {
			if theirs == ref {
				best, bestGap = c, 0
				break
			}
			continue
		}
		if src.OccurredAt == nil || c.OccurredAt == nil {
			if maybe == nil {
				maybe = c
			}
			continue
		}
		gap := src.OccurredAt.Sub(*c.OccurredAt).Abs()
		if gap <= otherChannelWindow && (best == nil || gap < bestGap) {
			best, bestGap = c, gap
		}
	}
	if best != nil {
		return &model.Transaction{
			ID: best.TransactionID, BudgetID: budgetID, PayeeID: best.PayeeID, CategoryID: best.CategoryID,
			CreatedAt: best.CreatedAt,
		}, nil, nil
	}
	return nil, maybe, nil
}

// paymentDay is the day the message says the payment happened.
func paymentDay(p model.TransactionCreatePayload) time.Time {
	if p.Source != nil && p.Source.OccurredOn != nil {
		return *p.Source.OccurredOn
	}
	return p.Entities.Date
}

func normalRef(ref string) string {
	return strings.ToUpper(strings.TrimSpace(ref))
}

// describeMatch names a transaction in the reviewer's reason.
func describeMatch(payeeName, date string) (what, day string) {
	if d, err := time.Parse(time.DateOnly, date); err == nil {
		date = d.Format("2 Jan 2006")
	}
	return cmp.Or(payeeName, "a transaction"), date
}

// unsourcedReason tells the reviewer which transaction this message may repeat.
func unsourcedReason(m model.UnsourcedMatch) string {
	what, day := describeMatch(m.PayeeName, m.Date)
	return fmt.Sprintf(
		"This may be the same payment as %s, %.2f on %s, which was added by hand, from a bill or from a statement. "+
			"Same payment keeps the existing amount. Continue adds it as a new transaction.", what, m.Amount, day)
}

// otherChannelReason tells the reviewer which transaction this message may
// repeat, and why it couldn't tell.
func otherChannelReason(c model.SourceMatchCandidate, amount float64) string {
	what, day := describeMatch(c.PayeeName, c.Date)
	from := "another message"
	switch c.Kind {
	case "EMAIL":
		from = "an email"
	case "SMS":
		from = "an SMS"
	}
	return fmt.Sprintf(
		"This may be the same payment as %s, %.2f on %s, which was added from %s. "+
			"One of the two messages gives no time, so they can't be compared. "+
			"Continue adds it as a new transaction.", what, math.Abs(amount), day, from)
}
