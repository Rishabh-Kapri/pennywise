package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

var ErrInvalidBill = errors.New("a bill needs a name, an amount above 0 and a valid due date")

const (
	// billHorizonDays is how far ahead tracked rules show their next bills.
	billHorizonDays = 35
	// billHistoryDays is how long a settled bill stays in the list.
	billHistoryDays = 45
	// billBacklogDays keeps a rule with an old date from adding a pile of
	// unconfirmed bills.
	billBacklogDays = 31
)

// Bills are payments that are expected and haven't been confirmed yet. They
// only ever link to a transaction the bank or the user made; none is created.
type Bills struct {
	Repo  repository.BillRepository
	Rules repository.RecurringTransactionRepository
	Audit repository.AuditedTxn
	Tx    repository.DBTxn
	// EmailFile downloads a file attached to an email, and Files keeps it.
	EmailFile func(context.Context, model.MailFileRequest) ([]byte, error)
	Files     storage.Store
}

func dayFrom(days int) string { return time.Now().AddDate(0, 0, days).Format(time.DateOnly) }

// Refresh adds the bills tracked rules expect and matches payments to open
// ones, for one budget or all of them. It's safe to repeat.
func (s Bills) Refresh(ctx context.Context, budget *uuid.UUID) error {
	today, horizon := dayFrom(0), dayFrom(billHorizonDays)
	rules, err := s.Rules.GetDue(ctx, horizon, budget, model.RecurringModeTrack)
	if err != nil {
		return err
	}
	// Plan and Bills are read frequently. Avoid two writes per future
	// occurrence and a matching UPDATE when the worker is already current.
	if budget != nil {
		needed, err := s.needsRefresh(ctx, *budget, rules, today, horizon)
		if err != nil || !needed {
			return err
		}
	}
	var failed error
	for _, rule := range rules {
		// One bad rule must not stop the rest.
		failed = errors.Join(failed, s.expect(ctx, rule, today, horizon))
	}
	return errors.Join(failed, s.Repo.MatchPayments(ctx, budget), s.Repo.AttachBillFiles(ctx, budget))
}

func (s Bills) needsRefresh(ctx context.Context, budget uuid.UUID, rules []model.RecurringTransaction, today, horizon string) (bool, error) {
	var ids []uuid.UUID
	var periods []string
	for _, rule := range rules {
		for range 400 {
			on := rule.NextDate
			if string(on) > horizon || rule.EndDate != nil && *rule.EndDate != "" && on > *rule.EndDate {
				break
			}
			if string(on) <= today {
				return true, nil // MarkRun must advance this rule.
			}
			ids = append(ids, rule.ID)
			periods = append(periods, string(on))
			next, err := rule.Frequency.Next(on, rule.IntervalCount, rule.AnchorDay)
			if err != nil {
				return true, nil // Refresh still processes other valid rules.
			}
			rule.NextDate = next
		}
	}
	return s.Repo.NeedsRefresh(ctx, budget, ids, periods)
}

func (s Bills) expect(ctx context.Context, rule model.RecurringTransaction, today, horizon string) error {
	backlog := dayFrom(-billBacklogDays)
	for range 400 {
		on := rule.NextDate
		if string(on) > horizon || rule.EndDate != nil && *rule.EndDate != "" && on > *rule.EndDate {
			return nil
		}
		next, err := rule.Frequency.Next(on, rule.IntervalCount, rule.AnchorDay)
		if err != nil {
			return err
		}
		if string(on) >= backlog {
			if err := s.Repo.AddOccurrence(ctx, rule, on); err != nil {
				return err
			}
		}
		// The rule keeps showing its next date until that day has come.
		if string(on) <= today {
			if moved, err := s.Rules.MarkRun(ctx, rule, next); err != nil || !moved {
				return err
			}
		}
		rule.NextDate = next
	}
	return nil
}

func (s Bills) List(ctx context.Context) ([]model.Bill, error) {
	budget := utils.MustBudgetID(ctx)
	if err := s.Refresh(ctx, &budget); err != nil {
		return nil, err
	}
	bills, err := s.Repo.Bills(ctx, budget, dayFrom(-billHistoryDays), dayFrom(0), dayFrom(billHorizonDays))
	for i := range bills {
		bills[i].Files = openFiles(ctx, bills[i].Files)
		for j, f := range bills[i].Files {
			bills[i].Files[j] = model.BillFile{ID: f.ID, FileName: f.FileName, Size: f.Size}
		}
	}
	return bills, err
}

// SaveNotice records what a biller sent and returns its bill, or uuid.Nil when
// there is nothing to show. A date too far off to be a real due
// date is dropped rather than shown.
func (s Bills) SaveNotice(ctx context.Context, budget uuid.UUID, n model.BillNotice) (id uuid.UUID, err error) {
	n.Biller = strings.TrimSpace(n.Biller)
	if len(n.Biller) > 200 {
		return id, nil
	}
	if n.Problem != "" {
		// It waits for a person, who fills in whatever is missing.
		if n.Biller == "" {
			n.Biller = "Bill from email"
		}
		if !validMoney(n.Amount) {
			n.Amount = 0
		}
		if n.DueDate < dayFrom(-90) || n.DueDate > dayFrom(400) {
			n.DueDate = ""
		}
	} else if n.Biller == "" || !validMoney(n.Amount) || n.DueDate < dayFrom(-90) || n.DueDate > dayFrom(400) {
		return id, nil
	}
	err = s.Tx.Do(ctx, func(ctx context.Context) error {
		id, err = s.Repo.SaveNotice(ctx, budget, n)
		return err
	})
	return id, err
}

func (s Bills) Save(ctx context.Context, id uuid.UUID, in model.BillInput, create bool) error {
	in.Party = strings.TrimSpace(in.Party)
	if !create && in.Closed == "dismissed" && (in.Amount == 0 || in.DueDate == "") {
		// One that couldn't be read can be dismissed without filling it in.
		in = model.BillInput{Closed: in.Closed}
		op := operation(ctx, "UPDATE_BILL")
		return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SaveBill(ctx, op, id, in, false) })
	}
	day, err := time.Parse(time.DateOnly, in.DueDate)
	if err != nil || day.Year() < 2000 || in.Party == "" || len(in.Party) > 200 || !validMoney(in.Amount) ||
		in.Closed != "" && in.Closed != "paid" && in.Closed != "dismissed" {
		return ErrInvalidBill
	}
	kind := "UPDATE_BILL"
	if create {
		kind = "ADD_BILL"
	}
	op := operation(ctx, kind)
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.SaveBill(ctx, op, id, in, create) })
}

func (s Bills) Pay(ctx context.Context, id uuid.UUID, transaction *uuid.UUID) error {
	kind := "MATCH_BILL"
	if transaction == nil {
		kind = "UNMATCH_BILL"
	}
	op := operation(ctx, kind)
	return s.Audit.Do(ctx, op, func(ctx context.Context) error {
		if err := s.Repo.PayBill(ctx, op, id, transaction); err != nil {
			return err
		}
		return s.Repo.AttachBillFiles(ctx, &op.BudgetID)
	})
}

func (s Bills) Candidates(ctx context.Context, id uuid.UUID) ([]model.ExpectedTransaction, error) {
	return s.Repo.BillCandidates(ctx, utils.MustBudgetID(ctx), id)
}

func (s Bills) CardDues(ctx context.Context) ([]model.CardDue, error) {
	return s.Repo.CardDues(ctx, utils.MustBudgetID(ctx), dayFrom(0))
}

func (s Bills) ConfirmCardDue(ctx context.Context, statement, account uuid.UUID, paid bool) error {
	op := operation(ctx, "CONFIRM_CARD_DUE")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error { return s.Repo.ConfirmCardDue(ctx, op, statement, account, paid) })
}

func (s Bills) Suggestions(ctx context.Context) ([]model.RecurringSuggestion, error) {
	return s.Repo.Suggestions(ctx, utils.MustBudgetID(ctx), dayFrom(0))
}

func (s Bills) DismissSuggestion(ctx context.Context, payee uuid.UUID) error {
	return s.Repo.DismissSuggestion(ctx, utils.MustBudgetID(ctx), payee)
}
