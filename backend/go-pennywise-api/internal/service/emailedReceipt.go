package service

import (
	"context"
	"errors"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// emailedReceiptDays is how close a payment has to be when only its amount says
// it belongs to a receipt.
const emailedReceiptDays = 3

var errReceiptNotWaiting = errs.New(errs.CodeInvalidArgument, "This receipt isn't waiting any more.")

// mailboxes finds whose mailbox an email came to.
type mailboxes interface {
	GetByAccount(ctx context.Context, provider, account string) (*model.MailConnection, error)
}

// EmailedReceipts put receipts that came by email on the payments they belong
// to. They never make a transaction: the bank's own alert does. One whose
// payment isn't clear, or isn't there yet, waits.
type EmailedReceipts struct {
	Repo      repository.EmailedReceiptRepository
	Reads     repository.ReceiptReadRepository
	Mailboxes mailboxes
	Files     storage.Store
	Memory    ReceiptMemory
	Tx        repository.DBTxn
}

// Save keeps a receipt cipher read and looks for its payment. Safe to repeat.
func (s EmailedReceipts) Save(ctx context.Context, p model.ReceiptMatchPayload) error {
	budgetID, m := utils.MustBudgetID(ctx), p.Message
	r := model.EmailedReceipt{
		ID: uuid.New(), Mailbox: strings.ToLower(m.MailAccount), Receipt: p.Receipt, Party: strings.TrimSpace(p.Receipt.Shop),
		Amount: p.Receipt.Total, BoughtOn: boughtOn(p.Receipt.Date, m.ReceivedAt), SourceKey: m.Source + ":" + m.Provider + ":" + m.ExternalID,
	}
	if r.Mailbox == "" || m.ExternalID == "" || !validMoney(r.Amount) {
		return nil
	}
	found, err := s.Repo.Find(ctx, budgetID, r.SourceKey)
	if err != nil {
		return err
	}
	switch {
	case found != nil && found.Settled:
		return nil
	case found != nil:
		if err := s.Repo.Reread(ctx, budgetID, r); err != nil {
			return err
		}
		r.ID = found.ID
	default:
		mailbox, err := s.Mailboxes.GetByAccount(ctx, m.Provider, r.Mailbox)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return err
		}
		if mailbox == nil || mailbox.ConnectedBy == nil {
			logger.Logger(ctx).Info("emailed receipt not kept: nobody has its mailbox any more")
			return nil
		}
		r.Owner = *mailbox.ConnectedBy
		if added, err := s.add(ctx, budgetID, r, p.Text); err != nil || !added {
			return err
		}
	}
	return s.match(ctx, budgetID, r.ID)
}

// add stores the email's text and the receipt. False when another run of the
// job got there first.
func (s EmailedReceipts) add(ctx context.Context, budgetID uuid.UUID, r model.EmailedReceipt, text string) (bool, error) {
	var err error
	if r.StoragePath, err = s.Files.Save(path.Join(budgetID.String(), "emails"), r.ID.String()+".txt", strings.NewReader(text)); err != nil {
		return false, err
	}
	r.SizeBytes = int64(len(text))
	added, err := s.Repo.Add(ctx, budgetID, r)
	if err != nil || !added {
		deleteBillFile(ctx, s.Files, r.StoragePath)
	}
	return added, err
}

// boughtOn is the receipt's own date, unless it can't be right.
func boughtOn(date string, received time.Time) string {
	if received.IsZero() {
		received = time.Now()
	}
	received = received.Local()
	day, err := time.ParseInLocation(time.DateOnly, date, received.Location())
	if err != nil || day.After(received) || received.Sub(day) > 45*24*time.Hour {
		return received.Format(time.DateOnly)
	}
	return date
}

// match puts a receipt on its payment when it is clear which that is.
func (s EmailedReceipts) match(ctx context.Context, budgetID, id uuid.UUID) error {
	err := s.settle(ctx, budgetID, id, func(r model.EmailedReceipt, payments []model.EmailedReceiptPayment) *uuid.UUID {
		return clearPayment(r.Amount, payments)
	})
	if errors.Is(err, repository.ErrNotFound) {
		return nil // settled meanwhile
	}
	return err
}

// clearPayment is the one payment a receipt of amount can only belong to: the
// only one of exactly that amount to the shop, or else the only one at all,
// close by and not of a round amount, which other things cost too.
func clearPayment(amount float64, payments []model.EmailedReceiptPayment) *uuid.UUID {
	exact := slices.DeleteFunc(slices.Clone(payments), func(p model.EmailedReceiptPayment) bool { return !samePaise(p.Amount, amount) })
	named := slices.DeleteFunc(slices.Clone(exact), func(p model.EmailedReceiptPayment) bool { return !p.Named })
	switch {
	case len(named) == 1:
		return &named[0].ID
	case len(exact) == 1 && exact[0].Days <= emailedReceiptDays && math.Mod(math.Round(amount*100), 5000) != 0:
		return &exact[0].ID
	}
	return nil
}

func (s EmailedReceipts) settle(
	ctx context.Context, budgetID, id uuid.UUID, pick func(model.EmailedReceipt, []model.EmailedReceiptPayment) *uuid.UUID,
) error {
	var chosen *uuid.UUID
	err := s.Tx.Do(ctx, func(ctx context.Context) error {
		chosen = nil // the transaction may run again
		r, err := s.Repo.Lock(ctx, budgetID, id)
		if err != nil {
			return err
		}
		payments, err := s.Repo.Payments(ctx, budgetID, *r)
		if err != nil {
			return err
		}
		if chosen = pick(*r, payments); chosen == nil {
			return nil
		}
		if err := s.Repo.Attach(ctx, budgetID, *r, *chosen, receiptFileName(*r)); err != nil {
			return err
		}
		// What was read off a receipt someone attached themselves stays.
		if read, err := s.Reads.Get(ctx, budgetID, *chosen); err != nil || read != nil {
			return err
		}
		reading := uuid.New()
		if err := s.Reads.Start(ctx, budgetID, model.ReceiptRead{
			TransactionID: *chosen, DocumentIDs: []uuid.UUID{r.ID}, RequestedBy: r.Owner,
		}, reading); err != nil {
			return err
		}
		return s.Reads.Finish(ctx, budgetID, *chosen, reading, &r.Receipt, "")
	})
	if err == nil && chosen != nil {
		s.Memory.Changed(ctx, *chosen)
	}
	return err
}

var notFileName = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func receiptFileName(r model.EmailedReceipt) string {
	name := notFileName.ReplaceAllString(r.Party, "")
	if name == "" {
		name = "Receipt"
	}
	return name + "_" + strings.ReplaceAll(r.BoughtOn, "-", "") + ".txt"
}

// MatchWaiting looks again for the payments of a budget's waiting receipts.
// Call it once a payment was added. A failure is only logged: it is tried again.
func (s EmailedReceipts) MatchWaiting(ctx context.Context, budgetID uuid.UUID) {
	ctx = utils.WithBudgetID(ctx, budgetID)
	waiting, err := s.Repo.Waiting(ctx, budgetID)
	for _, r := range waiting {
		err = errors.Join(err, s.match(ctx, budgetID, r.ID))
	}
	if err != nil {
		logger.Logger(ctx).Warn("couldn't match emailed receipts", "budgetId", budgetID, "error", err)
	}
}

// MatchAll is MatchWaiting for every budget, for payments added some other way.
func (s EmailedReceipts) MatchAll(ctx context.Context) error {
	budgets, err := s.Repo.Budgets(ctx)
	for _, budgetID := range budgets {
		s.MatchWaiting(ctx, budgetID)
	}
	return err
}

// List returns the waiting receipts of the mailboxes the caller may read.
func (s EmailedReceipts) List(ctx context.Context) ([]model.EmailedReceiptView, error) {
	budgetID, views := utils.MustBudgetID(ctx), []model.EmailedReceiptView{}
	waiting, err := s.Repo.Waiting(ctx, budgetID)
	if err != nil {
		return nil, err
	}
	for _, r := range waiting {
		if !access(ctx).email(r.Mailbox) {
			continue
		}
		v := model.EmailedReceiptView{ID: r.ID, Shop: r.Party, Date: r.BoughtOn, Amount: r.Amount, Items: []string{}}
		for _, it := range r.Receipt.Items {
			v.Items = append(v.Items, it.Name)
		}
		if v.Payments, err = s.Repo.Payments(ctx, budgetID, r); err != nil {
			return nil, err
		}
		views = append(views, v)
	}
	return views, nil
}

// Attach puts a waiting receipt on the payment a person picked from its list.
func (s EmailedReceipts) Attach(ctx context.Context, id, transactionID uuid.UUID) error {
	offered := false
	err := s.settle(ctx, utils.MustBudgetID(ctx), id, func(r model.EmailedReceipt, payments []model.EmailedReceiptPayment) *uuid.UUID {
		offered = access(ctx).email(r.Mailbox) &&
			slices.ContainsFunc(payments, func(p model.EmailedReceiptPayment) bool { return p.ID == transactionID })
		if !offered {
			return nil
		}
		return &transactionID
	})
	if errors.Is(err, repository.ErrNotFound) || err == nil && !offered {
		return errReceiptNotWaiting
	}
	return err
}

// Dismiss drops a waiting receipt with its email's text.
func (s EmailedReceipts) Dismiss(ctx context.Context, id uuid.UUID) error {
	budgetID, file := utils.MustBudgetID(ctx), ""
	err := s.Tx.Do(ctx, func(ctx context.Context) error {
		r, err := s.Repo.Lock(ctx, budgetID, id)
		if err != nil {
			return err
		}
		if !access(ctx).email(r.Mailbox) {
			return repository.ErrNotFound
		}
		file = r.StoragePath
		return s.Repo.Dismiss(ctx, budgetID, id)
	})
	if errors.Is(err, repository.ErrNotFound) {
		return errReceiptNotWaiting
	}
	if err == nil {
		deleteBillFile(ctx, s.Files, file)
	}
	return err
}
