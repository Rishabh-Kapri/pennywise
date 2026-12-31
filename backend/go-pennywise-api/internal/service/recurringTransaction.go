package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// maxCatchUpPerRule caps how many past occurrences a single rule can
// materialize in one pass, so a rule left paused for years (or seeded with a
// far-past start date) can't flood the ledger in one tick.
const maxCatchUpPerRule = 60

// transactionCreator books one transaction.
type transactionCreator interface {
	ValidateBooking(context.Context, model.Transaction) error
	Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error)
}

type RecurringTransactionService struct {
	repo         repository.RecurringTransactionRepository
	transactions transactionCreator
	dbTxn        repository.DBTxn
}

func NewRecurringTransactionService(
	repo repository.RecurringTransactionRepository,
	transactions transactionCreator,
	dbTxn repository.DBTxn,
) *RecurringTransactionService {
	return &RecurringTransactionService{repo: repo, transactions: transactions, dbTxn: dbTxn}
}

// errRuleAlreadyRun rolls back an occurrence another run already created.
var errRuleAlreadyRun = errors.New("recurring rule already moved on")

// ErrRecurringRefs: the rule's account, payee or category isn't usable.
var ErrRecurringRefs = errs.New(errs.CodeInvalidArgument,
	"the account, payee or category isn't in this budget (or a category is set on a tracking account)")

func (s *RecurringTransactionService) GetAll(ctx context.Context) ([]model.RecurringTransaction, error) {
	return s.repo.GetAll(ctx, utils.MustBudgetID(ctx))
}

func recurringBooking(rule model.RecurringTransaction, occurrence model.Date) model.Transaction {
	return model.Transaction{
		BudgetID:   rule.BudgetID,
		Date:       occurrence,
		AccountID:  &rule.AccountID,
		PayeeID:    rule.PayeeID,
		CategoryID: rule.CategoryID,
		Amount:     rule.Amount,
		Note:       rule.Note,
		Status:     model.TransactionStatusManual,
	}
}

// validateRule checks a rule before it's saved. finished says it had already
// run past its end date and keeps both dates.
func (s *RecurringTransactionService) validateRule(ctx context.Context, rule *model.RecurringTransaction, finished bool) error {
	rule.BudgetID = utils.MustBudgetID(ctx)
	if rule.IntervalCount == 0 {
		rule.IntervalCount = 1
	}
	if err := rule.Validate(); err != nil && !(finished && errors.Is(err, model.ErrEndBeforeNext)) {
		return err
	}
	err := s.transactions.ValidateBooking(ctx, recurringBooking(*rule, rule.NextDate))
	if errors.Is(err, repository.ErrNotFound) {
		return ErrRecurringRefs
	}
	if rule.Paused && errors.Is(err, ErrAccountClosed) {
		return nil // it books nothing, and pausing is how to stop it
	}
	return err
}

func (s *RecurringTransactionService) Create(
	ctx context.Context,
	rule model.RecurringTransaction,
) (*model.RecurringTransaction, error) {
	if err := s.validateRule(ctx, &rule, false); err != nil {
		return nil, err
	}
	created, err := s.repo.Create(ctx, rule.BudgetID, rule)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, ErrRecurringRefs
	}
	return created, err
}

func (s *RecurringTransactionService) Update(
	ctx context.Context,
	id uuid.UUID,
	rule model.RecurringTransaction,
) (*model.RecurringTransaction, error) {
	budgetId := utils.MustBudgetID(ctx)
	finished := false
	if rule.Finished() {
		current, err := s.repo.GetById(ctx, budgetId, id)
		if err != nil {
			return nil, err
		}
		finished = current.Finished() && rule.NextDate == current.NextDate && *rule.EndDate == *current.EndDate
	}
	if err := s.validateRule(ctx, &rule, finished); err != nil {
		return nil, err
	}
	if err := s.repo.Update(ctx, budgetId, id, rule); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// the rule itself may be the missing one
			if current, getErr := s.repo.GetById(ctx, budgetId, id); getErr == nil {
				if current.LastRunDate != nil && rule.NextDate <= *current.LastRunDate {
					return nil, errs.New(errs.CodeInvalidArgument, "next date must be after the last booked occurrence")
				}
				return nil, ErrRecurringRefs
			}
		}
		return nil, err
	}
	return s.repo.GetById(ctx, budgetId, id)
}

func (s *RecurringTransactionService) DeleteById(ctx context.Context, id uuid.UUID) error {
	return s.repo.DeleteById(ctx, utils.MustBudgetID(ctx), id)
}

// RunDue materializes everything due for the budget in context.
func (s *RecurringTransactionService) RunDue(ctx context.Context) (*model.RecurringRunResult, error) {
	return s.runDue(ctx, new(utils.MustBudgetID(ctx)))
}

// RunDueAllBudgets materializes everything due across all budgets; used
// by the background scheduler, which has no budget in context.
func (s *RecurringTransactionService) RunDueAllBudgets(ctx context.Context) (*model.RecurringRunResult, error) {
	return s.runDue(ctx, nil)
}

func (s *RecurringTransactionService) runDue(
	ctx context.Context,
	budgetId *uuid.UUID,
) (*model.RecurringRunResult, error) {
	today := time.Now().Format("2006-01-02")
	rules, err := s.repo.GetDue(ctx, today, budgetId, model.RecurringModeCreate)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "failed to load due recurring transactions", err)
	}

	result := &model.RecurringRunResult{}
	for _, rule := range rules {
		created, err := s.materializeRule(ctx, rule, today)
		result.Created += created
		if errors.Is(err, ErrAccountClosed) {
			// It would fail again every hour. Its next date stays, so resuming it
			// books what it missed.
			if pauseErr := s.repo.Pause(ctx, rule.BudgetID, rule.ID); pauseErr != nil {
				logger.Logger(ctx).Error("failed to pause a rule for a closed account", "ruleId", rule.ID, "error", pauseErr)
			}
		}
		if err != nil {
			// one bad rule must not stop the rest of the run
			result.Skipped++
			if budgetId != nil {
				result.Failures = append(result.Failures, model.RecurringRunFailure{
					RuleID: rule.ID, Name: rule.Name, Reason: recurringFailureReason(err),
				})
			}
			logger.Logger(ctx).Error(
				"failed to materialize recurring transaction",
				"ruleId", rule.ID,
				"budgetId", rule.BudgetID,
				"error", err,
			)
		}
	}
	return result, nil
}

// Do not send database errors or wrapped causes back in a run report.
func recurringFailureReason(err error) string {
	var problem *errs.Error
	if errors.Is(err, ErrAccountClosed) && errors.As(err, &problem) {
		return problem.Message + ", so this was paused. Reopen the account or choose another, then resume it."
	}
	if errors.As(err, &problem) && problem.Code == errs.CodeInvalidArgument {
		return problem.Message
	}
	if errors.Is(err, repository.ErrNotFound) {
		return "Check that the account, payee and category still exist in this budget."
	}
	return "Could not book the transaction. Try again later."
}

// materializeRule creates every occurrence that is due on or before today.
// Each occurrence is one database transaction: the transaction is created and
// the rule moved on together, and only if the rule is still at that
// occurrence. A failure, or another run (a second replica) getting there
// first, leaves nothing behind, so an occurrence is never created twice.
func (s *RecurringTransactionService) materializeRule(
	ctx context.Context,
	rule model.RecurringTransaction,
	today string,
) (int, error) {
	// the scheduler runs without a budget in context, so scope it per rule
	ruleCtx := WithAuditSource(utils.WithBudgetID(ctx, rule.BudgetID), "RECURRING")

	created := 0
	occurrence := rule.NextDate
	for i := 0; i < maxCatchUpPerRule; i++ {
		if string(occurrence) > today {
			break
		}
		if rule.EndDate != nil && *rule.EndDate != "" && string(occurrence) > string(*rule.EndDate) {
			break
		}

		next, err := rule.Frequency.Next(occurrence, rule.IntervalCount, rule.AnchorDay)
		if err != nil {
			return created, err
		}
		txn := recurringBooking(rule, occurrence)
		err = s.dbTxn.Do(ruleCtx, func(ctx context.Context) error {
			// Reserve under the rule lock before Create can emit side effects.
			rule.NextDate = occurrence
			moved, err := s.repo.MarkRun(ctx, rule, next)
			if err != nil {
				return errs.Wrap(errs.CodeInternalError, "failed to advance recurring transaction", err)
			}
			if !moved {
				return errRuleAlreadyRun
			}
			if _, err := s.transactions.Create(ctx, txn); err != nil {
				if errs.HasCode(err, errs.CodeInvalidArgument) {
					return err
				}
				return errs.Wrap(errs.CodeTransactionCreateFailed, "failed to create recurring transaction", err)
			}
			return nil
		})
		if errors.Is(err, errRuleAlreadyRun) {
			return created, nil
		}
		if err != nil {
			return created, err
		}

		created++
		occurrence = next
	}
	return created, nil
}
