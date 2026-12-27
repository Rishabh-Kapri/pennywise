package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

type TransactionService interface {
	GetAll(ctx context.Context) ([]model.Transaction, error)
	GetAllNormalized(
		ctx context.Context,
		filter *model.TransactionFilter,
	) (model.PaginatedResponse[model.Transaction], error)
	// GetFacets lists the payees, accounts, categories and tags found in the transactions
	// the filter matches. See model.TransactionFacets.
	GetFacets(ctx context.Context, filter *model.TransactionFilter) (model.TransactionFacets, error)
	// GetById(ctx context.Context, id uuid.UUID) (*model.Transaction, error)
	// Update, UpdateLocation, UpdateStatus and DeleteById take ifMatch, the
	// version the caller read (the If-Match header). When it's set and the
	// transaction has moved on, they refuse with
	// errs.CodeTransactionVersionConflict and write nothing. nil skips the
	// check. Update and UpdateStatus return the version after the write.
	Update(ctx context.Context, id uuid.UUID, txn model.Transaction, ifMatch *int64) (int64, error)
	UpdateLocation(
		ctx context.Context,
		id uuid.UUID,
		req model.TransactionLocationReq,
		ifMatch *int64,
	) (*model.Transaction, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status model.TransactionStatus, ifMatch *int64) (int64, error)
	Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error)
	// ValidateBooking checks the details of a future transaction without writing it.
	ValidateBooking(ctx context.Context, txn model.Transaction) error
	// CreateInTx creates txn without location enrichment, inside the
	// transaction carried in ctx or a new one.
	CreateInTx(ctx context.Context, txn model.Transaction) ([]model.Transaction, error)
	CreateDeduped(ctx context.Context, txn model.Transaction) (*model.Transaction, bool, error)
	DeleteById(ctx context.Context, id uuid.UUID, ifMatch *int64) error
	// BulkDelete soft-deletes ids together, or none of them, and returns how
	// many it deleted. An id that's already gone is skipped: picking both legs
	// of a transfer is normal, and deleting one removes the other.
	BulkApprove(context.Context, map[uuid.UUID]int64) error
	BulkDelete(ctx context.Context, ids []uuid.UUID) (int, error)
	// LearnFromTransaction queues the alias confirmation for a confirmed
	// transaction. A failure to queue is only logged.
	LearnFromTransaction(ctx context.Context, txn model.Transaction)
	BackfillLearning(ctx context.Context, req model.LearningBackfillRequest) (*model.LearningBackfillResult, error)
	LearningStatus(ctx context.Context) (model.LearningStats, error)
}

type transactionService struct {
	// learningBackfillRunning single-flights the backfill: a second call while
	// one is in flight would re-read the same pending page and pay for the same
	// LLM round-trips twice.
	learningBackfillRunning atomic.Bool

	repo                 repository.TransactionRepository
	budgetRepo           repository.BudgetRepository
	txnEmbeddingRepo     repository.TransactionEmbeddingRepository
	cipherClient         CipherClient
	predictionRepo       repository.PredictionRepository
	cipherPredictionRepo repository.CipherPredictionRepository
	payeeRuleRepo        repository.PayeeRuleRepository
	accountRepo          repository.AccountRepository
	payeeRepo            repository.PayeesRepository
	categoryRepo         repository.CategoryRepository
	geocodeService       GeocodeService
	dbTxn                repository.DBTxn

	// jobBroker queues learning. Nil when the job queue is off.
	jobBroker job.Broker
}

func NewTransactionService(
	r repository.TransactionRepository,
	budgetRepo repository.BudgetRepository,
	txnEmbeddingRepo repository.TransactionEmbeddingRepository,
	cipherClient CipherClient,
	predictionRepo repository.PredictionRepository,
	cipherPredictionRepo repository.CipherPredictionRepository,
	payeeRuleRepo repository.PayeeRuleRepository,
	accountRepo repository.AccountRepository,
	payeeRepo repository.PayeesRepository,
	catRepo repository.CategoryRepository,
	geocodeService GeocodeService,
	dbTxn repository.DBTxn,
	jobBroker job.Broker,
) TransactionService {
	return &transactionService{
		dbTxn:                dbTxn,
		repo:                 r,
		budgetRepo:           budgetRepo,
		txnEmbeddingRepo:     txnEmbeddingRepo,
		cipherClient:         cipherClient,
		predictionRepo:       predictionRepo,
		cipherPredictionRepo: cipherPredictionRepo,
		payeeRuleRepo:        payeeRuleRepo,
		accountRepo:          accountRepo,
		payeeRepo:            payeeRepo,
		categoryRepo:         catRepo,
		geocodeService:       geocodeService,

		jobBroker: jobBroker,
	}
}

// Deprecated: legacy MLP prediction corrections are no longer updated from transaction edits.
func (s *transactionService) updatePrediction(
	ctx context.Context,
	budgetId uuid.UUID,
	txnId uuid.UUID,
	txn model.Transaction,
	account model.Account,
	payee model.Payee,
) error {
	prediction, err := s.predictionRepo.GetByTxnId(ctx, budgetId, txnId)
	if err != nil {
		return errs.Wrap(errs.CodePredictionLookupFailed, "error getting prediction", err)
	}
	if prediction == nil {
		logger.Logger(ctx).Info("prediction not found for txn", "txnId", txnId)
		return nil
	}
	logger.Logger(ctx).Debug("prediction", "prediction", prediction.String())

	logger.Logger(ctx).Debug("transaction", "txn", txn.String())

	var category *model.Category
	if txn.CategoryID != nil {
		category, err = s.categoryRepo.GetByIdSimplified(ctx, budgetId, *txn.CategoryID)
		if err != nil {
			return errs.Wrap(errs.CodeCategoryLookupFailed, "error getting category", err)
		}
	}

	// if the prediction is not the same as the existing one, update it
	trueVal := true
	falseVal := false
	needsUpdate := false

	accountName := account.Name
	payeeName := payee.Name

	if prediction.Account != nil && *prediction.Account != accountName {
		prediction.HasUserCorrected = &trueVal
		corrected := account.Name
		prediction.UserCorrectedAccount = &corrected
		needsUpdate = true
	}
	if prediction.Payee != nil && *prediction.Payee != payeeName {
		prediction.HasUserCorrected = &trueVal
		corrected := payee.Name
		prediction.UserCorrectedPayee = &corrected
		needsUpdate = true
	}
	if prediction.Category != nil && category != nil && *prediction.Category != category.Name {
		prediction.HasUserCorrected = &trueVal
		corrected := category.Name
		prediction.UserCorrectedCategory = &corrected
		needsUpdate = true
	}

	// If no mismatch found but prediction was previously marked as corrected, clear it
	if !needsUpdate && prediction.HasUserCorrected != nil && *prediction.HasUserCorrected {
		prediction.HasUserCorrected = &falseVal
		needsUpdate = true
	}

	if needsUpdate {
		logger.Logger(ctx).Info("updating prediction", "txnId", txnId)
		err = s.predictionRepo.Update(ctx, budgetId, prediction.ID, *prediction)
		if err != nil {
			return errs.Wrap(errs.CodePredictionUpdateFailed, "failed to update prediction", err)
		}
	}
	return nil
}

// validateTransactionPayload validates the payload of a transaction
func (s *transactionService) validateTransactionPayload(txn model.Transaction, budgetID uuid.UUID) error {
	if txn.BudgetID != budgetID {
		return errs.New(errs.CodeInvalidArgument, "transaction is not for this budget")
	}
	if txn.AccountID == nil {
		return errs.New(errs.CodeInvalidArgument, "account_id is required")
	}
	if txn.PayeeID == nil {
		return errs.New(errs.CodeInvalidArgument, "payee_id is required")
	}
	if err := txn.Date.Valid(); err != nil {
		return err
	}

	return nil
}

// loadDependencies loads the budget, account, and payee for the transaction
func (s *transactionService) loadDependencies(
	ctx context.Context,
	budgetId uuid.UUID,
	txn model.Transaction,
) (budget *model.Budget, account *model.Account, payee *model.Payee, transferAccount *model.Account, err error) {
	budget, err = s.budgetRepo.GetById(ctx, budgetId)
	if err != nil {
		return nil, nil, nil, nil, errs.Wrap(errs.CodeBudgetLookupFailed, "error fetching budget", err)
	}

	account, err = s.accountRepo.GetById(ctx, budgetId, *txn.AccountID)
	if err != nil {
		return nil, nil, nil, nil, errs.Wrap(errs.CodeAccountLookupFailed, "error getting account", err)
	}

	payee, err = s.payeeRepo.GetById(ctx, budgetId, *txn.PayeeID)
	if err != nil {
		return nil, nil, nil, nil, errs.Wrap(errs.CodePayeeLookupFailed, "error getting payee", err)
	}

	if payee.TransferAccountID != nil {
		transferAccount, err = s.accountRepo.GetById(ctx, budgetId, *payee.TransferAccountID)
		if err != nil {
			return nil, nil, nil, nil, errs.Wrap(errs.CodeAccountLookupFailed, "error getting transfer account", err)
		}
	}

	return budget, account, payee, transferAccount, nil
}

// isBudgetAccount reports whether money in an account of this type is
// budgeted. Everything else (assets, liabilities, loans) is a tracking account.
func isBudgetAccount(accountType string) bool {
	return accountType == "savings" || accountType == "checking" || accountType == "creditCard"
}

// ValidateBooking applies the same account, payee and category rules as Create
// to the ordinary (unsplit) transaction a recurring rule would book.
func (s *transactionService) ValidateBooking(ctx context.Context, txn model.Transaction) error {
	budgetID := utils.MustBudgetID(ctx)
	if err := s.validateTransactionPayload(txn, budgetID); err != nil {
		return err
	}
	budget, account, payee, transfer, err := s.loadDependencies(ctx, budgetID, txn)
	if err != nil {
		return err
	}
	if err := s.checkCategory(ctx, budgetID, txn.CategoryID); err != nil {
		return err
	}
	return s.validateCategory(txn.CategoryID, budget.Metadata.InflowCategoryID, *account, *payee, transfer, txn.Amount)
}

// Both editing and approving a prediction must agree on which accounts can
// take a category. Only the budget side of a transfer to tracking can take one.
func categoryRestriction(account model.Account, transferAccount *model.Account) error {
	if !isBudgetAccount(account.Type) {
		return errs.New(errs.CodeInvalidArgument, "category is not allowed on tracking accounts")
	}
	if transferAccount != nil && isBudgetAccount(transferAccount.Type) {
		return errs.New(errs.CodeInvalidArgument, "category is not allowed for budget transfers")
	}
	return nil
}

func (s *transactionService) validateCategory(
	categoryID *uuid.UUID,
	inflowCategoryID uuid.UUID,
	account model.Account,
	payee model.Payee,
	transferAccount *model.Account,
	amount float64,
) error {
	if categoryID == nil {
		return nil
	}
	if err := categoryRestriction(account, transferAccount); err != nil {
		return err
	}
	if *categoryID == inflowCategoryID && amount < 0 {
		return errs.New(errs.CodeInvalidArgument, "choose a spending category instead of Ready to Assign for an outflow")
	}
	return nil
}

// checkCategory refuses a category that isn't a live category of this budget.
// The foreign key alone accepts any budget's category.
func (s *transactionService) checkCategory(ctx context.Context, budgetId uuid.UUID, categoryID *uuid.UUID) error {
	if categoryID == nil {
		return nil
	}
	_, err := s.categoryRepo.GetByIdSimplified(ctx, budgetId, *categoryID)
	if errors.Is(err, repository.ErrNotFound) {
		return errs.New(errs.CodeInvalidArgument, "category %v is not in this budget", *categoryID)
	}
	if err != nil {
		return errs.Wrap(errs.CodeCategoryLookupFailed, "error getting category", err)
	}
	return nil
}

// keepSplit carries found's split into an edit that didn't mention it, such as
// one from an app that doesn't know about splits. An edit the split no longer
// fits is refused: guessing would file money under the wrong category.
func keepSplit(found, txn *model.Transaction) error {
	if txn.CategoryID == nil || *txn.CategoryID != *found.CategoryID ||
		math.Round(txn.Amount*100) != math.Round(found.Amount*100) {
		return errs.New(errs.CodeInvalidArgument,
			"this payment is split over several categories; change or remove the split along with its amount or category")
	}
	txn.CategoryParts = found.CategoryParts
	return nil
}

// applySplit checks txn's category parts and sets its category to the largest.
func (s *transactionService) applySplit(
	ctx context.Context, budgetID uuid.UUID, txn *model.Transaction, account model.Account, payee model.Payee,
) error {
	if len(txn.CategoryParts) == 0 {
		txn.CategoryParts = nil
		return nil
	}
	if payee.TransferAccountID != nil {
		return errs.New(errs.CodeInvalidArgument, "a transfer can't be split; remove the split first")
	}
	if !isBudgetAccount(account.Type) {
		return errs.New(errs.CodeInvalidArgument, "category is not allowed on tracking accounts")
	}
	parts, main, err := txn.CategoryParts.Split(txn.Amount)
	if err != nil {
		return err
	}
	for _, part := range parts {
		category, err := s.categoryRepo.GetByIdSimplified(ctx, budgetID, part.CategoryID)
		if errors.Is(err, repository.ErrNotFound) {
			return errs.New(errs.CodeInvalidArgument, "category %v is not in this budget", part.CategoryID)
		}
		if err != nil {
			return errs.Wrap(errs.CodeCategoryLookupFailed, "error getting category", err)
		}
		if category.IsSystem {
			return errs.New(errs.CodeInvalidArgument, "income can't be part of a split")
		}
	}
	txn.CategoryParts, txn.CategoryID = parts, &main
	return nil
}

// deleteOtherHalf deletes the other half of a transfer, and its prediction.
// A half that is already gone is left alone.
func (s *transactionService) deleteOtherHalf(ctx context.Context, budgetId, id uuid.UUID) error {
	err := s.repo.DeleteById(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) {
		return nil
	}
	if err != nil {
		return errs.Wrap(errs.CodeTransactionDeleteFailed, "error deleting transfer transaction", err)
	}
	if s.cipherPredictionRepo != nil {
		if err := s.cipherPredictionRepo.DeleteByTransactionID(ctx, budgetId, id); err != nil {
			return errs.Wrap(errs.CodeTransactionDeleteFailed, "error deleting cipher prediction", err)
		}
	}
	return nil
}

// An edit can move either leg to another account. Acquire the checkpoint
// locks for both old and new accounts before the first ledger write.
func (s *transactionService) lockTransferAccounts(ctx context.Context, budgetID uuid.UUID, accounts ...*uuid.UUID) error {
	var ids []uuid.UUID
	for _, id := range accounts {
		if id != nil && !slices.Contains(ids, *id) {
			ids = append(ids, *id)
		}
	}
	if len(ids) < 2 {
		return nil
	}
	if err := s.repo.LockTransferAccounts(ctx, budgetID, ids); err != nil {
		return errs.Wrap(errs.CodeTransactionLookupFailed, "error locking transfer accounts", err)
	}
	return nil
}

// createCounterpartTxn creates the counterpart transaction for a transfer
func (s *transactionService) createCounterpartTxn(
	ctx context.Context,
	budgetId uuid.UUID,
	parentId uuid.UUID,
	txn model.Transaction,
	account model.Account,
	payee model.Payee,
) (uuid.UUID, error) {
	// Historical statement imports can point at an entry already recorded
	// independently. Never create another credit/debit or auto-link by amount.
	date := string(txn.Date)
	if ctx.Value(sourceKey{}) == "STATEMENT" || (account.BudgetStartDate != nil && date < *account.BudgetStartDate) {
		from, to := shiftDate(date, -3), shiftDate(date, 3)
		candidates, err := s.repo.GetAll(ctx, budgetId, &model.TransactionFilter{AccountIDs: []uuid.UUID{*payee.TransferAccountID}, StartDate: &from, EndDate: &to})
		if err != nil {
			return uuid.Nil, errs.Wrap(errs.CodeTransactionLookupFailed, "checking for an existing transfer", err)
		}
		for _, other := range candidates {
			// One that already has its other half is a different transfer.
			if other.TransferTransactionID != nil {
				continue
			}
			if other.Status != model.TransactionStatusRejected && other.Amount == -txn.Amount && other.ID != parentId {
				return uuid.Nil, errs.New(errs.CodeInvalidArgument, "Possible existing transfer on %s. Use a regular payee, then review Historical transfers in Settings → Sharing.", other.Date)
			}
		}
	}
	counterpart := model.Transaction{
		BudgetID:              budgetId,
		AccountID:             payee.TransferAccountID,
		PayeeID:               account.TransferPayeeID,
		CategoryID:            nil,
		Amount:                -txn.Amount,
		Date:                  txn.Date,
		Note:                  txn.Note,
		Status:                txn.Status,
		TransferAccountID:     txn.AccountID,
		TransferTransactionID: &parentId,
	}
	if counterpart.Status == "" {
		counterpart.Status = model.TransactionStatusManual
	}
	created, err := s.repo.Create(ctx, counterpart)
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodeTransferCreateFailed, "error creating transfer transaction", err)
	}
	if len(created) == 0 {
		return uuid.Nil, errs.New(errs.CodeTransferNotCreated, "no transfer transaction was created")
	}
	return created[0].ID, nil
}

// sideEffectInput holds the context for applying side effects to a transaction.
// oldTxn == nil means create, newTxn == nil means delete, both non-nil means update.
type sideEffectInput struct {
	budgetId      uuid.UUID
	oldTxn        *model.Transaction // nil for create
	newTxn        *model.Transaction // nil for delete
	budget        *model.Budget      // required for create (inflow category check)
	account       *model.Account     // nil for delete
	payee         *model.Payee       // nil for delete
	queueLearning func(model.Transaction)
}

func transactionMappingChanged(oldTxn, newTxn *model.Transaction) bool {
	if oldTxn == nil || newTxn == nil {
		return false
	}

	payeeChanged := (oldTxn.PayeeID == nil) != (newTxn.PayeeID == nil) ||
		(oldTxn.PayeeID != nil && newTxn.PayeeID != nil && *oldTxn.PayeeID != *newTxn.PayeeID)
	categoryChanged := (oldTxn.CategoryID == nil) != (newTxn.CategoryID == nil) ||
		(oldTxn.CategoryID != nil && newTxn.CategoryID != nil && *oldTxn.CategoryID != *newTxn.CategoryID)

	// A split doesn't say which one category the payee belongs to.
	return payeeChanged || categoryChanged && len(newTxn.CategoryParts) == 0
}

// queueAliasConfirm queues a job to tell the lookup step what the user decided
// about this transaction's merchant. It runs after the user's change is saved,
// and a failure is only logged: the change stands either way.
func (s *transactionService) queueAliasConfirm(ctx context.Context, budgetId uuid.UUID, txn model.Transaction) {
	if s.jobBroker == nil || txn.PayeeID == nil {
		return
	}
	category := txn.CategoryID
	if len(txn.CategoryParts) > 0 {
		category = nil // several categories teach none
	}
	payload, err := json.Marshal(model.TransactionLearnPayload{
		TransactionID: txn.ID,
		PayeeID:       *txn.PayeeID,
		CategoryID:    category,
		Confirmed:     true,
		Split:         len(txn.CategoryParts) > 0,
	})
	if err == nil {
		_, err = s.jobBroker.Enqueue(ctx, model.JobTypeTransactionLearn, payload,
			job.WithQueue(model.QueuePennywise),
			job.WithBudgetID(&budgetId),
		)
	}
	if err != nil {
		logger.Logger(ctx).Warn("failed to queue alias confirmation", "txnId", txn.ID, "error", err)
	}
}

// LearnFromTransaction queues learning for a transaction the user just
// confirmed. Exported so the review queue's accept path can teach the pipeline
// without going through a full transaction update.
func (s *transactionService) LearnFromTransaction(ctx context.Context, txn model.Transaction) {
	s.queueAliasConfirm(ctx, utils.MustBudgetID(ctx), txn)
}

// learnTransactionMapping turns one confirmed transaction into a payee rule and
// an AUTO_LEARNED embedding, then stamps the prediction so a backfill can tell
// what has already been learned from. Only the backfill runs it now: nothing in
// the job pipeline reads payee rules or embeddings, so approving a transaction
// just confirms its alias (queueAliasConfirm).
//
// The outcome is recorded on the cipher prediction either way -- learning is
// best-effort and nothing upstream surfaces its failures, so learn_error is the
// only place a broken learning step becomes visible.
func (s *transactionService) learnTransactionMapping(
	ctx context.Context,
	budgetId uuid.UUID,
	txn model.Transaction,
) error {
	err := s.doLearnTransactionMapping(ctx, budgetId, txn)
	if err == nil {
		return nil
	}
	if s.cipherPredictionRepo != nil {
		if markErr := s.cipherPredictionRepo.MarkLearnFailed(ctx, budgetId, txn.ID, err.Error()); markErr != nil {
			logger.Logger(ctx).Warn("failed to record learning error", "txnId", txn.ID, "error", markErr)
		}
	}
	return err
}

func (s *transactionService) doLearnTransactionMapping(
	ctx context.Context,
	budgetId uuid.UUID,
	txn model.Transaction,
) error {
	generatedEmbedding, err := s.cipherClient.GenerateTransactionEmbedding(ctx, TransactionEmbeddingRequest{
		RawBankText: *txn.RawBankText,
		Amount:      txn.Amount,
	})
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "error generating transaction embedding", err)
	}
	if generatedEmbedding == nil || strings.TrimSpace(generatedEmbedding.Embedding) == "" {
		return errs.New(errs.CodeInternalError, "cipher returned empty transaction embedding")
	}
	// An empty match string would be stored as a payee rule matching nothing,
	// and every such rule collides on (budget_id, match_string).
	if strings.TrimSpace(generatedEmbedding.MatchString) == "" {
		return errs.New(errs.CodeInternalError, "cipher returned empty payee match string")
	}

	vector, err := model.ParseVector(generatedEmbedding.Embedding)
	if err != nil {
		return errs.Wrap(errs.CodeInternalError, "cipher returned an unreadable transaction embedding", err)
	}

	payeeRule := model.PayeeRule{
		BudgetID:    budgetId,
		PayeeID:     *txn.PayeeID,
		CategoryID:  txn.CategoryID,
		MatchString: generatedEmbedding.MatchString,
	}
	if err := s.dbTxn.Do(ctx, func(ctx context.Context) error {
		if err := s.payeeRuleRepo.CreatePayeeRule(ctx, payeeRule); err != nil {
			return errs.Wrap(errs.CodeInternalError, "error creating payee rule", err)
		}

		embedding := model.TransactionEmbedding{
			BudgetID:      budgetId,
			PayeeID:       *txn.PayeeID,
			CategoryID:    *txn.CategoryID,
			Amount:        txn.Amount,
			Source:        "AUTO_LEARNED",
			EmbeddingText: generatedEmbedding.EmbeddingText,
		}
		if err := s.txnEmbeddingRepo.Upsert(ctx, embedding, vector); err != nil {
			return errs.Wrap(errs.CodeInternalError, "error upserting transaction embedding", err)
		}

		if s.cipherPredictionRepo != nil {
			// Absent for a transaction the pipeline did not create; the rule and
			// embedding above are still worth keeping.
			if err := s.cipherPredictionRepo.MarkLearned(ctx, budgetId, txn.ID); err != nil && !errors.Is(err, repository.ErrNotFound) {
				return errs.Wrap(errs.CodeInternalError, "error marking prediction learned", err)
			}
		}
		return nil
	}); err != nil {
		return err
	}

	logger.Logger(ctx).Info("learned transaction mapping",
		"txnId", txn.ID, "matchString", generatedEmbedding.MatchString)
	return nil
}

// Learning backfill bounds. Each item costs an extraction and an embedding
// round-trip, so a run is bounded per call; callers walk history by calling it
// repeatedly.
const (
	defaultLearningBackfillLimit = 25
	maxLearningBackfillLimit     = 100

	// A whole run is capped so a wedged backend cannot hold the single-flight
	// guard forever, and each item is capped separately so one hung call cannot
	// eat the entire run's budget.
	learningBackfillRunTimeout  = time.Hour
	learningBackfillItemTimeout = 5 * time.Minute
)

// LearningStatus reports how much of the budget's prediction history has taught
// the pipeline, and whether a backfill is currently running.
func (s *transactionService) LearningStatus(ctx context.Context) (model.LearningStats, error) {
	budgetId := utils.MustBudgetID(ctx)
	if s.cipherPredictionRepo == nil {
		return model.LearningStats{}, errs.New(errs.CodeInternalError, "cipher prediction repository is not configured")
	}
	stats, err := s.cipherPredictionRepo.LearningStats(ctx, budgetId)
	if err != nil {
		return model.LearningStats{}, err
	}
	stats.Running = s.learningBackfillRunning.Load()
	return stats, nil
}

// BackfillLearning starts learning over past predictions that never taught the
// pipeline -- transactions approved before learning worked, or whose learning
// step failed at the time.
//
// The work runs in the background and the call returns as soon as it is queued:
// each item costs two LLM round-trips against a local model, so even a small
// page runs far past the proxy's request timeout. Progress is durable rather
// than streamed -- every item stamps learned_at or learn_error as it finishes --
// so callers poll GET /api/predictions/learning to follow along.
func (s *transactionService) BackfillLearning(
	ctx context.Context,
	req model.LearningBackfillRequest,
) (*model.LearningBackfillResult, error) {
	budgetId := utils.MustBudgetID(ctx)
	log := logger.Logger(ctx)

	if s.cipherPredictionRepo == nil {
		return nil, errs.New(errs.CodeInternalError, "cipher prediction repository is not configured")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = defaultLearningBackfillLimit
	}
	if limit > maxLearningBackfillLimit {
		limit = maxLearningBackfillLimit
	}

	candidates, err := s.cipherPredictionRepo.ListPendingLearning(ctx, budgetId, limit, req.RetryFailed)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "error listing predictions pending learning", err)
	}

	result := &model.LearningBackfillResult{Queued: len(candidates)}
	if stats, err := s.cipherPredictionRepo.LearningStats(ctx, budgetId); err != nil {
		log.Warn("could not read learning stats", "error", err)
	} else {
		result.Remaining = stats.Pending
	}

	if len(candidates) == 0 {
		result.Running = s.learningBackfillRunning.Load()
		return result, nil
	}
	if !s.learningBackfillRunning.CompareAndSwap(false, true) {
		log.Info("learning backfill already running, not starting another")
		result.Queued = 0
		result.Running = true
		return result, nil
	}

	// Detach from the request: this outlives the response by design.
	bgCtx := utils.WithRequestMetadata(context.Background(), utils.RequestMetadataFromContext(ctx))
	bgCtx = utils.WithInternalAuthToken(bgCtx, utils.InternalAuthTokenFromContext(ctx))
	bgCtx = utils.WithBudgetID(bgCtx, budgetId)

	go func() {
		defer s.learningBackfillRunning.Store(false)
		runCtx, cancel := context.WithTimeout(bgCtx, learningBackfillRunTimeout)
		defer cancel()
		s.runLearningBackfill(runCtx, budgetId, candidates)
	}()

	result.Started = true
	result.Running = true
	return result, nil
}

// runLearningBackfill works the page sequentially: each item calls out to cipher
// for an extraction and an embedding, and a local model serves those one at a
// time anyway, so parallel requests would only queue behind each other. A failed
// item is recorded on its prediction and the run carries on.
func (s *transactionService) runLearningBackfill(
	ctx context.Context,
	budgetId uuid.UUID,
	candidates []model.LearningCandidate,
) {
	log := logger.Logger(ctx)
	log.Info("learning backfill started", "count", len(candidates))

	var learned, failed int
	for _, candidate := range candidates {
		if ctxErr := ctx.Err(); ctxErr != nil {
			log.Warn("learning backfill stopped early",
				"learned", learned, "failed", failed, "error", ctxErr)
			break
		}

		txn := model.Transaction{
			ID:          candidate.TransactionID,
			BudgetID:    budgetId,
			PayeeID:     candidate.PayeeID,
			CategoryID:  candidate.CategoryID,
			Amount:      candidate.Amount,
			RawBankText: &candidate.RawBankText,
		}

		itemCtx, cancel := context.WithTimeout(ctx, learningBackfillItemTimeout)
		err := s.learnTransactionMapping(itemCtx, budgetId, txn)
		cancel()
		if err != nil {
			log.Warn("learning backfill item failed", "txnId", candidate.TransactionID, "error", err)
			failed++
			continue
		}
		learned++
	}

	log.Info("learning backfill finished", "learned", learned, "failed", failed)
}

func (s *transactionService) applySideEffects(ctx context.Context, input sideEffectInput) error {
	isCreate := input.oldTxn == nil && input.newTxn != nil
	isUpdate := input.oldTxn != nil && input.newTxn != nil
	isDelete := input.oldTxn != nil && input.newTxn == nil

	// --- Transfers ---
	switch {
	case isCreate:
		if input.payee != nil && input.payee.TransferAccountID != nil {
			createdId, err := s.createCounterpartTxn(
				ctx,
				input.budgetId,
				input.newTxn.ID,
				*input.newTxn,
				*input.account,
				*input.payee,
			)
			if err != nil {
				return err
			}
			input.newTxn.TransferAccountID = input.payee.TransferAccountID
			input.newTxn.TransferTransactionID = &createdId
			if err = s.repo.Update(ctx, input.budgetId, input.newTxn.ID, *input.newTxn); err != nil {
				return errs.Wrap(errs.CodeTransactionUpdateFailed, "error linking transfer transaction", err)
			}
		}
	case isUpdate:
		if err := s.reconcileTransfer(
			ctx,
			input.budgetId,
			*input.oldTxn,
			input.newTxn,
			*input.account,
			*input.payee,
		); err != nil {
			return err
		}
	case isDelete:
		if input.oldTxn.TransferTransactionID != nil {
			if err := s.deleteOtherHalf(ctx, input.budgetId, *input.oldTxn.TransferTransactionID); err != nil {
				return err
			}
		}
	}

	// --- Cipher Predictions ---
	// Two things teach the pipeline, and both end in the same learning call: a
	// correction (the user changed payee or category) and a confirmation (the
	// user approved the prediction as it stood). Learning only from corrections
	// meant the common case -- "yes, that is right" -- taught nothing, so the
	// same merchant went through the whole LLM fallback on every future email.
	if isUpdate {
		mappingChanged := transactionMappingChanged(input.oldTxn, input.newTxn)
		confirmed := predictionConfirmed(input.oldTxn, input.newTxn)

		if mappingChanged || confirmed {
			if s.cipherPredictionRepo == nil {
				return nil
			}

			cipherPrediction, err := s.cipherPredictionRepo.GetByTransactionID(ctx, input.budgetId, input.oldTxn.ID)
			if err != nil {
				if errors.Is(err, repository.ErrNotFound) {
					return nil
				}
				return errs.Wrap(errs.CodeTransactionLookupFailed, "error getting cipher prediction", err)
			}
			// No prediction means the transaction was not created by the
			// pipeline, so there is nothing to correct and nothing worth
			// learning from -- a manually entered row has no raw bank text to
			// match future emails against.
			if cipherPrediction == nil {
				return nil
			}

			// Only a real change is a correction. Approving an untouched
			// prediction confirms it, and marking that as user-corrected would
			// poison the review queue's accuracy signal.
			if mappingChanged {
				if err := s.cipherPredictionRepo.MarkUserCorrected(
					ctx,
					input.budgetId,
					input.oldTxn.ID,
					input.newTxn.PayeeID,
					input.newTxn.CategoryID,
				); err != nil {
					return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating cipher prediction correction", err)
				}
			} else if err := s.cipherPredictionRepo.MarkReviewed(ctx, input.budgetId, input.oldTxn.ID); err != nil {
				// Approving it as it stood is a review too.
				return errs.Wrap(errs.CodeTransactionUpdateFailed, "error marking cipher prediction reviewed", err)
			}

			if input.queueLearning != nil {
				learningTxn := *input.newTxn
				// The update payload carries no raw bank text; the stored row
				// does, and it is what the learned rule matches on.
				learningTxn.RawBankText = input.oldTxn.RawBankText
				input.queueLearning(learningTxn)
			}

			logger.Logger(ctx).Info("learning from cipher prediction",
				"txnId", input.oldTxn.ID, "corrected", mappingChanged, "confirmed", confirmed)
		}
	}

	return nil
}

// predictionConfirmed reports whether this update is the user approving a
// pending prediction. Approval is the only status transition that carries a
// judgement -- re-saving an already approved transaction says nothing new, so
// it must not re-trigger learning.
func predictionConfirmed(oldTxn, newTxn *model.Transaction) bool {
	if oldTxn == nil || newTxn == nil {
		return false
	}
	return oldTxn.Status == model.TransactionStatusUnapproved &&
		newTxn.Status == model.TransactionStatusApproved
}

func (s *transactionService) reconcileTransfer(
	ctx context.Context,
	budgetId uuid.UUID,
	foundTxn model.Transaction,
	newTxn *model.Transaction,
	account model.Account,
	payee model.Payee,
) error {
	// reconcile transfer transactions
	wasTransfer := foundTxn.TransferTransactionID != nil
	isTransfer := payee.TransferAccountID != nil
	samePayee := foundTxn.PayeeID != nil && newTxn.PayeeID != nil && *foundTxn.PayeeID == *newTxn.PayeeID

	switch {
	case wasTransfer && !isTransfer:
		// transfer → regular: delete counterpart, clear fields
		logger.Logger(ctx).
			Info("converting transfer to regular, deleting counterpart", "transferTxnId", *foundTxn.TransferTransactionID)
		if err := s.deleteOtherHalf(ctx, budgetId, *foundTxn.TransferTransactionID); err != nil {
			return err
		}
		newTxn.TransferAccountID = nil
		newTxn.TransferTransactionID = nil

	case !wasTransfer && isTransfer:
		// regular → transfer: create counterpart
		logger.Logger(ctx).Info("converting regular to transfer, creating counterpart")
		createdId, err := s.createCounterpartTxn(ctx, budgetId, foundTxn.ID, *newTxn, account, payee)
		if err != nil {
			return err
		}
		newTxn.TransferAccountID = payee.TransferAccountID
		newTxn.TransferTransactionID = &createdId

	case wasTransfer && isTransfer && !samePayee:
		// transfer → different transfer: delete old counterpart, create new
		logger.Logger(ctx).Info("changing transfer destination, recreating counterpart")
		if err := s.deleteOtherHalf(ctx, budgetId, *foundTxn.TransferTransactionID); err != nil {
			return err
		}
		createdId, err := s.createCounterpartTxn(ctx, budgetId, foundTxn.ID, *newTxn, account, payee)
		if err != nil {
			return err
		}
		newTxn.TransferAccountID = payee.TransferAccountID
		newTxn.TransferTransactionID = &createdId

	case wasTransfer && isTransfer && samePayee:
		// Same transfer: the other half takes the new amount, date, note and
		// status, and keeps its own category, tags and location. (Rewriting it
		// from scratch dropped the budget side's category when the tracking
		// side was edited.)
		logger.Logger(ctx).
			Info("updating existing transfer counterpart", "transferTxnId", *foundTxn.TransferTransactionID)
		counterpart, err := s.repo.GetById(ctx, budgetId, *foundTxn.TransferTransactionID)
		if err != nil {
			return errs.Wrap(errs.CodeTransactionLookupFailed, "error getting transfer counterpart", err)
		}
		if counterpart.CategoryID != nil && isBudgetAccount(account.Type) {
			// Moved onto a budget account: a transfer between two budget
			// accounts carries no category.
			other, err := s.accountRepo.GetById(ctx, budgetId, *payee.TransferAccountID)
			if err != nil {
				return errs.Wrap(errs.CodeAccountLookupFailed, "error getting transfer account", err)
			}
			if isBudgetAccount(other.Type) {
				counterpart.CategoryID = nil
			}
		}
		counterpart.AccountID = payee.TransferAccountID
		counterpart.PayeeID = account.TransferPayeeID
		counterpart.Amount = -newTxn.Amount
		counterpart.Date = newTxn.Date
		counterpart.Note = newTxn.Note
		counterpart.Status = newTxn.Status
		counterpart.TransferAccountID = newTxn.AccountID
		counterpart.TransferTransactionID = &foundTxn.ID
		if counterpart.Status == "" {
			counterpart.Status = model.TransactionStatusManual
		}
		if err := s.repo.Update(ctx, budgetId, *foundTxn.TransferTransactionID, *counterpart); err != nil {
			return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transfer counterpart", err)
		}
		newTxn.TransferAccountID = foundTxn.TransferAccountID
		newTxn.TransferTransactionID = foundTxn.TransferTransactionID
	}
	return nil
}

func (s *transactionService) GetAll(ctx context.Context) ([]model.Transaction, error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetAll(ctx, budgetId, nil)
}

func (s *transactionService) GetAllNormalized(
	ctx context.Context,
	filter *model.TransactionFilter,
) (model.PaginatedResponse[model.Transaction], error) {
	budgetId := utils.MustBudgetID(ctx)
	return s.repo.GetAllNormalized(ctx, budgetId, filter)
}

func (s *transactionService) GetFacets(
	ctx context.Context,
	filter *model.TransactionFilter,
) (model.TransactionFacets, error) {
	return s.repo.GetFacets(ctx, utils.MustBudgetID(ctx), filter)
}

func (s *transactionService) Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()

	budgetID := utils.MustBudgetID(txCtx)
	txn.BudgetID = budgetID
	if err := s.validateTransactionPayload(txn, budgetID); err != nil {
		return nil, err
	}

	s.enrichLocation(txCtx, &txn)

	return s.CreateInTx(txCtx, txn)
}

func (s *transactionService) CreateInTx(
	ctx context.Context,
	txn model.Transaction,
) ([]model.Transaction, error) {
	var createdTxn []model.Transaction
	err := write(ctx, s.dbTxn, "CREATE_TRANSACTION", func(ctx context.Context) error {
		var err error
		createdTxn, err = s.createInTx(ctx, txn)
		return err
	})
	return createdTxn, err
}

func (s *transactionService) createInTx(
	ctx context.Context,
	txn model.Transaction,
) ([]model.Transaction, error) {
	budgetID := utils.MustBudgetID(ctx)
	txn.BudgetID = budgetID
	if txn.Status == "" {
		txn.Status = model.TransactionStatusManual
	}

	if err := s.validateTransactionPayload(txn, budgetID); err != nil {
		return nil, err
	}

	var createdTxn []model.Transaction
	budget, account, payee, transferAccount, err := s.loadDependencies(ctx, budgetID, txn)
	if err != nil {
		return nil, err
	}
	if err := s.applySplit(ctx, budgetID, &txn, *account, *payee); err != nil {
		return nil, err
	}
	if err := s.checkCategory(ctx, budgetID, txn.CategoryID); err != nil {
		return nil, err
	}

	if err = s.validateCategory(
		txn.CategoryID,
		budget.Metadata.InflowCategoryID,
		*account,
		*payee,
		transferAccount,
		txn.Amount,
	); err != nil {
		return nil, err
	}

	// clear transfer fields in case they are set
	txn.TransferAccountID = nil
	txn.TransferTransactionID = nil

	if err := s.lockTransferAccounts(ctx, budgetID, txn.AccountID, payee.TransferAccountID); err != nil {
		return nil, err
	}
	createdTxn, err = s.repo.Create(ctx, txn)
	if err != nil {
		return nil, errs.Wrap(errs.CodeTransactionCreateFailed, "failed to create transaction", err)
	}
	if len(createdTxn) == 0 {
		return nil, errs.New(errs.CodeTransactionNotCreated, "no transaction was created")
	}

	txn.ID = createdTxn[0].ID

	if err = s.applySideEffects(ctx, sideEffectInput{
		budgetId: budgetID,
		oldTxn:   nil,
		newTxn:   &txn,
		budget:   budget,
		account:  account,
		payee:    payee,
	}); err != nil {
		return nil, err
	}

	// Reload to pick up any mutations from side effects (e.g., transfer linking)
	final, err := s.repo.GetById(ctx, budgetID, txn.ID)
	if err != nil {
		return nil, errs.Wrap(errs.CodeTransactionLookupFailed, "error reloading created transaction", err)
	}
	createdTxn[0] = *final

	return createdTxn, nil
}

// CreateDeduped behaves like CreateInTx, but when a transaction with
// the same (budget_id, dedupe_hash) already exists it returns the existing row
// with created=false instead of failing — and skips budget side effects, which
// already ran when the row was first created. Used by the email pipeline so
// activity retries and duplicate Gmail pushes are idempotent.
func (s *transactionService) CreateDeduped(
	ctx context.Context,
	txn model.Transaction,
) (*model.Transaction, bool, error) {
	var (
		final   *model.Transaction
		created bool
	)
	err := write(ctx, s.dbTxn, "IMPORT_TRANSACTION", func(ctx context.Context) error {
		var err error
		final, created, err = s.createDeduped(ctx, txn)
		return err
	})
	return final, created, err
}

func (s *transactionService) createDeduped(
	ctx context.Context,
	txn model.Transaction,
) (*model.Transaction, bool, error) {
	budgetID := utils.MustBudgetID(ctx)
	txn.BudgetID = budgetID
	if txn.Status == "" {
		txn.Status = model.TransactionStatusManual
	}

	if err := s.validateTransactionPayload(txn, budgetID); err != nil {
		return nil, false, err
	}

	budget, account, payee, transferAccount, err := s.loadDependencies(ctx, budgetID, txn)
	if err != nil {
		return nil, false, err
	}

	// The pipeline's category is a guess. One the budget can't take (on a
	// tracking account, from another budget, deleted since) is dropped so the
	// transaction still lands and waits for review, instead of failing the job.
	if txn.CategoryID != nil {
		problem := s.checkCategory(ctx, budgetID, txn.CategoryID)
		if problem == nil {
			problem = s.validateCategory(txn.CategoryID, budget.Metadata.InflowCategoryID,
				*account, *payee, transferAccount, txn.Amount)
		}
		if problem != nil {
			if !errs.HasCode(problem, errs.CodeInvalidArgument) {
				return nil, false, problem
			}
			logger.Logger(ctx).Info("dropping a category the budget can't take", "reason", problem.Error())
			txn.CategoryID = nil
		}
	}

	// clear transfer fields in case they are set
	txn.TransferAccountID = nil
	txn.TransferTransactionID = nil

	if err := s.lockTransferAccounts(ctx, budgetID, txn.AccountID, payee.TransferAccountID); err != nil {
		return nil, false, err
	}
	createdTxn, created, err := s.repo.CreateDeduped(ctx, txn)
	if err != nil {
		return nil, false, errs.Wrap(errs.CodeTransactionCreateFailed, "failed to create transaction", err)
	}
	if !created {
		return createdTxn, false, nil
	}

	txn.ID = createdTxn.ID

	if err = s.applySideEffects(ctx, sideEffectInput{
		budgetId: budgetID,
		oldTxn:   nil,
		newTxn:   &txn,
		budget:   budget,
		account:  account,
		payee:    payee,
	}); err != nil {
		return nil, false, err
	}

	// Reload to pick up any mutations from side effects (e.g., transfer linking)
	final, err := s.repo.GetById(ctx, budgetID, txn.ID)
	if err != nil {
		return nil, false, errs.Wrap(errs.CodeTransactionLookupFailed, "error reloading created transaction", err)
	}

	return final, true, nil
}

func (s *transactionService) Update(
	ctx context.Context,
	id uuid.UUID,
	txn model.Transaction,
	ifMatch *int64,
) (int64, error) {
	// Create a shorter context for each individual transaction attempt
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()

	budgetId := utils.MustBudgetID(ctx)
	logger.Logger(ctx).Info("updating transaction", "id", id)

	// Create a copy of the transaction to update
	toUpdate := txn

	if err := s.validateTransactionPayload(toUpdate, budgetId); err != nil {
		return 0, err
	}

	s.enrichLocation(txCtx, &toUpdate)

	var learningTxn *model.Transaction
	var version int64
	err := write(txCtx, s.dbTxn, "UPDATE_TRANSACTION", func(txCtx context.Context) (err error) {
		foundTxn, err := s.lockTransaction(txCtx, budgetId, id, ifMatch)
		if err != nil {
			return err
		}
		// Read the version the write left while the row is still locked, so a
		// later write can't be mistaken for this one.
		defer func() {
			if err == nil {
				version, err = s.currentVersion(txCtx, budgetId, id)
			}
		}()

		toUpdate.ID = id
		toUpdate.Status = foundTxn.Status
		if foundTxn.Status == model.TransactionStatusUnapproved {
			toUpdate.Status = model.TransactionStatusApproved
		}
		if toUpdate.CategoryParts == nil && len(foundTxn.CategoryParts) > 0 {
			if err := keepSplit(foundTxn, &toUpdate); err != nil {
				return err
			}
		}
		same := foundTxn.Compare(&toUpdate)
		if same {
			logger.Logger(txCtx).Info("transaction is the same as the existing transaction, skipping update")
			return nil
		}

		// fetch updated txn account and payee
		budget, account, payee, transferAccount, err := s.loadDependencies(txCtx, budgetId, toUpdate)
		if err != nil {
			return err
		}
		if err := s.applySplit(txCtx, budgetId, &toUpdate, *account, *payee); err != nil {
			return err
		}
		if err := s.checkCategory(txCtx, budgetId, toUpdate.CategoryID); err != nil {
			return err
		}

		err = s.validateCategory(
			toUpdate.CategoryID,
			budget.Metadata.InflowCategoryID,
			*account,
			*payee,
			transferAccount,
			toUpdate.Amount,
		)
		if err != nil {
			return err
		}

		if err = s.lockTransferAccounts(txCtx, budgetId, foundTxn.AccountID, foundTxn.TransferAccountID, toUpdate.AccountID, payee.TransferAccountID); err != nil {
			return err
		}
		if err = s.applySideEffects(txCtx, sideEffectInput{
			budgetId: budgetId,
			oldTxn:   foundTxn,
			newTxn:   &toUpdate,
			budget:   budget,
			account:  account,
			payee:    payee,
			queueLearning: func(txn model.Transaction) {
				learningTxn = &txn
			},
		}); err != nil {
			return err
		}

		if err = s.repo.Update(txCtx, budgetId, id, toUpdate); err != nil {
			return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transaction", err)
		}

		return nil
	})
	if err != nil {
		return 0, err
	}
	if learningTxn != nil {
		s.queueAliasConfirm(ctx, budgetId, *learningTxn)
	}

	return version, nil
}

// lockTransaction locks a live transaction until the database transaction
// ends, together with the other half if it is a transfer (see
// [repository.TransactionRepository.LockVersion]), and returns the row as read
// under the lock. A non-nil ifMatch must equal the version (else a version
// conflict). Call it first inside dbTxn.Do.
//
// Locking even without If-Match is what stops two deletes or two edits of
// the same row from both acting on the copy they read.
func (s *transactionService) lockTransaction(
	ctx context.Context, budgetId, id uuid.UUID, ifMatch *int64,
) (*model.Transaction, error) {
	if err := s.lockRow(ctx, budgetId, id, ifMatch); err != nil {
		return nil, err
	}
	locked, err := s.repo.GetById(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && locked == nil) {
		return nil, txnNotFound(id)
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeTransactionLookupFailed, "error getting transaction", err)
	}
	if locked.ID != id {
		return nil, errs.New(errs.CodeTransactionLookupFailed, "transaction id mismatch")
	}
	return locked, nil
}

// lockRow is lockTransaction without reading the row back.
func (s *transactionService) lockRow(ctx context.Context, budgetId, id uuid.UUID, ifMatch *int64) error {
	version, err := s.repo.LockVersion(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) {
		return txnNotFound(id)
	}
	if err != nil {
		return errs.Wrap(errs.CodeTransactionLookupFailed, "error locking transaction", err)
	}
	if ifMatch != nil && version != *ifMatch {
		return errs.New(errs.CodeTransactionVersionConflict,
			"the transaction changed after you loaded it (now version %d, you had %d); reload and try again",
			version, *ifMatch)
	}
	return nil
}

// txnNotFound is the lookup error for a missing transaction; it wraps
// [repository.ErrNotFound].
func txnNotFound(id uuid.UUID) error {
	return errs.Wrap(errs.CodeTransactionLookupFailed, fmt.Sprintf("transaction %v", id), repository.ErrNotFound)
}

// currentVersion locks the live transaction and returns its version.
func (s *transactionService) currentVersion(ctx context.Context, budgetId, id uuid.UUID) (int64, error) {
	version, err := s.repo.LockVersion(ctx, budgetId, id)
	if errors.Is(err, repository.ErrNotFound) {
		return 0, errs.New(errs.CodeTransactionLookupFailed, "transaction not found for id %v", id)
	}
	if err != nil {
		return 0, errs.Wrap(errs.CodeTransactionLookupFailed, "error reading transaction version", err)
	}
	return version, nil
}

// enrichLocation fills in a missing place name via reverse geocoding and
// defaults the source to manual. Best-effort: geocoding failures leave the
// coordinates as-is and never fail the write.
func (s *transactionService) enrichLocation(ctx context.Context, txn *model.Transaction) {
	if txn.LocationLat == nil || txn.LocationLng == nil {
		return
	}
	if txn.LocationSource == nil || !txn.LocationSource.Valid() {
		src := model.LocationSourceManual
		txn.LocationSource = &src
	}
	if txn.LocationName != nil && *txn.LocationName != "" {
		return
	}
	if s.geocodeService == nil {
		return
	}
	geoCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	name, err := s.geocodeService.Reverse(geoCtx, *txn.LocationLat, *txn.LocationLng)
	if err != nil {
		logger.Logger(ctx).Warn("reverse geocoding failed, keeping coordinates only", "err", err)
		return
	}
	txn.LocationName = &name
}

// UpdateLocation sets or clears just the location of a transaction. Used by the
// mobile app's push-triggered auto-tagging and by the manual pin editors.
func (s *transactionService) UpdateLocation(
	ctx context.Context,
	id uuid.UUID,
	req model.TransactionLocationReq,
	ifMatch *int64,
) (*model.Transaction, error) {
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()
	budgetId := utils.MustBudgetID(txCtx)

	clearing := req.Lat == nil && req.Lng == nil
	if !clearing && (req.Lat == nil || req.Lng == nil) {
		return nil, errs.New(errs.CodeInvalidArgument, "lat and lng must both be set or both be null")
	}
	if !clearing && (*req.Lat < -90 || *req.Lat > 90 || *req.Lng < -180 || *req.Lng > 180) {
		return nil, errs.New(errs.CodeInvalidArgument, "lat/lng out of range")
	}

	var lat, lng *float64
	var name *string
	var source *model.LocationSource
	if !clearing {
		lat, lng, name = req.Lat, req.Lng, req.Name
		src := req.Source
		if !src.Valid() {
			src = model.LocationSourceManual
		}
		source = &src

		if (name == nil || *name == "") && s.geocodeService != nil {
			geoCtx, cancel := context.WithTimeout(txCtx, 8*time.Second)
			resolved, err := s.geocodeService.Reverse(geoCtx, *lat, *lng)
			cancel()
			if err != nil {
				logger.Logger(ctx).Warn("reverse geocoding failed, keeping coordinates only", "err", err)
			} else {
				name = &resolved
			}
		}
	}

	var updated *model.Transaction
	err := write(txCtx, s.dbTxn, "UPDATE_LOCATION", func(txCtx context.Context) error {
		if err := s.lockRow(txCtx, budgetId, id, ifMatch); err != nil {
			return err
		}
		if err := s.repo.UpdateLocation(txCtx, budgetId, id, lat, lng, name, source); err != nil {
			return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transaction location", err)
		}
		// Reloaded in the same database transaction, so the version returned
		// is the one this write left.
		var err error
		if updated, err = s.repo.GetById(txCtx, budgetId, id); err != nil {
			return errs.Wrap(errs.CodeTransactionLookupFailed, "error reloading transaction", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

// UpdateStatus moves a transaction through review (model.TransactionStatus
// .CanMoveTo). Asking for the status it already has does nothing, so approving
// twice can't teach the pipeline twice. A transfer's other half moves with it.
func (s *transactionService) UpdateStatus(ctx context.Context, id uuid.UUID, status model.TransactionStatus, ifMatch *int64) (int64, error) {
	return s.updateStatus(ctx, id, status, ifMatch, s.queueAliasConfirm)
}

// Validate all selected versions before a transfer approval changes its partner.
// Learning is queued only after the whole batch commits.
func (s *transactionService) BulkApprove(ctx context.Context, versions map[uuid.UUID]int64) error {
	budget := utils.MustBudgetID(ctx)
	ids := make([]uuid.UUID, 0, len(versions))
	for id := range versions {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	var pending []model.Transaction
	err := write(ctx, s.dbTxn, "BULK_APPROVE", func(ctx context.Context) error {
		for _, id := range ids {
			v := versions[id]
			if err := s.lockRow(ctx, budget, id, &v); err != nil {
				return err
			}
		}
		for _, id := range ids {
			if _, err := s.updateStatus(ctx, id, model.TransactionStatusApproved, nil, func(_ context.Context, _ uuid.UUID, t model.Transaction) { pending = append(pending, t) }); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		for _, t := range pending {
			s.queueAliasConfirm(ctx, budget, t)
		}
	}
	return err
}

func (s *transactionService) updateStatus(
	ctx context.Context,
	id uuid.UUID,
	status model.TransactionStatus,
	ifMatch *int64,
	queue func(context.Context, uuid.UUID, model.Transaction),
) (int64, error) {
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()
	budgetId := utils.MustBudgetID(ctx)
	logger.Logger(txCtx).Info("updating transaction status", "id", id, "status", status)

	if !status.Valid() {
		return 0, errs.New(errs.CodeInvalidArgument, "unknown transaction status %q", status)
	}

	var found *model.Transaction
	var version int64
	learn := false
	err := write(txCtx, s.dbTxn, "UPDATE_STATUS", func(txCtx context.Context) (err error) {
		current, err := s.lockTransaction(txCtx, budgetId, id, ifMatch)
		if err != nil {
			return err
		}
		defer func() {
			if err == nil {
				version, err = s.currentVersion(txCtx, budgetId, id)
			}
		}()
		found = current
		if current.Status == status {
			return nil
		}
		if !current.Status.CanMoveTo(status) {
			return errs.New(errs.CodeTransactionInvalidStatus,
				"a %s transaction can't be marked %s", current.Status, status)
		}
		if status == model.TransactionStatusApproved {
			if learn, err = s.approvalLearns(txCtx, budgetId, current); err != nil {
				return err
			}
		}

		if err := s.lockTransferAccounts(txCtx, budgetId, current.AccountID, current.TransferAccountID); err != nil {
			return err
		}
		moved, err := s.repo.TransitionStatus(txCtx, budgetId, id, current.Status, status)
		if err != nil {
			return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transaction status", err)
		}
		if !moved {
			// Another request changed it since the read. If it got where this
			// one was going, there's nothing left to do (and nothing to learn).
			learn = false
			latest, err := s.getForStatusChange(txCtx, budgetId, id)
			if err != nil {
				return err
			}
			if latest.Status == status {
				return nil
			}
			return errs.New(errs.CodeTransactionInvalidStatus,
				"the transaction is now %s; reload and try again", latest.Status)
		}

		// Both halves of a transfer are one payment, so they share a status.
		// If the other half drifted, roll back instead of changing only one balance.
		if current.TransferTransactionID != nil {
			changed, err := s.repo.TransitionStatus(txCtx, budgetId, *current.TransferTransactionID, current.Status, status)
			if err != nil {
				return errs.Wrap(errs.CodeTransactionUpdateFailed, "error updating transfer counterpart status", err)
			}
			if !changed {
				return errs.New(errs.CodeTransactionInvalidStatus, "transfer counterpart is missing or has a different status")
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	if learn {
		queue(ctx, budgetId, *found)
	}
	return version, nil
}

// getForStatusChange loads a live transaction, mapping a miss to a lookup error.
func (s *transactionService) getForStatusChange(ctx context.Context, budgetId, id uuid.UUID) (*model.Transaction, error) {
	txn, err := s.repo.GetById(ctx, budgetId, id)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, errs.New(errs.CodeTransactionLookupFailed, "transaction not found for id %v", id)
		}
		return nil, errs.Wrap(errs.CodeTransactionLookupFailed, "error getting transaction", err)
	}
	if txn == nil {
		return nil, errs.New(errs.CodeTransactionLookupFailed, "transaction not found for id %v", id)
	}
	return txn, nil
}

// approvalLearns checks a transaction can be approved and reports whether the
// approval should teach the pipeline: only a transaction the pipeline predicted
// does, and it needs a payee, a category and its bank text to learn from.
func (s *transactionService) approvalLearns(ctx context.Context, budgetId uuid.UUID, txn *model.Transaction) (bool, error) {
	if s.cipherPredictionRepo == nil {
		return false, errs.New(errs.CodeInternalError, "cipher prediction repository is not configured")
	}
	prediction, err := s.cipherPredictionRepo.GetByTransactionID(ctx, budgetId, txn.ID)
	if errors.Is(err, repository.ErrNotFound) || (err == nil && prediction == nil) {
		return false, nil
	}
	if err != nil {
		return false, errs.Wrap(errs.CodeTransactionLookupFailed, "error getting cipher prediction", err)
	}
	if txn.PayeeID == nil {
		return false, errs.New(errs.CodeInvalidArgument, "payee is required to approve transaction")
	}
	if txn.CategoryID == nil {
		if txn.AccountID == nil {
			return false, errs.New(errs.CodeInvalidArgument, "account is required to approve transaction")
		}
		_, account, _, transfer, err := s.loadDependencies(ctx, budgetId, *txn)
		if err != nil {
			return false, err
		}
		if categoryRestriction(*account, transfer) == nil {
			return false, errs.New(errs.CodeInvalidArgument, "category is required to approve transaction")
		}
	}
	if txn.RawBankText == nil || strings.TrimSpace(*txn.RawBankText) == "" {
		return false, errs.New(errs.CodeInvalidArgument, "raw bank text is required to approve transaction")
	}
	return txn.CategoryID != nil, nil
}

func (s *transactionService) DeleteById(ctx context.Context, id uuid.UUID, ifMatch *int64) error {
	txCtx, txCancel := context.WithTimeout(ctx, 30*time.Second)
	defer txCancel()

	budgetId := utils.MustBudgetID(ctx)
	logger.Logger(ctx).Info("deleting transaction", "id", id)

	return write(txCtx, s.dbTxn, "DELETE_TRANSACTION", func(txCtx context.Context) error {
		foundTxn, err := s.lockTransaction(txCtx, budgetId, id, ifMatch)
		if err != nil {
			return err
		}
		logger.Logger(txCtx).Debug("found transaction for delete", "txn", foundTxn.String())

		budget, err := s.budgetRepo.GetById(txCtx, budgetId)
		if err != nil {
			return errs.Wrap(errs.CodeBudgetLookupFailed, "error fetching budget", err)
		}

		return s.deleteFound(txCtx, budgetId, budget, foundTxn)
	})
}

// deleteFound reverses the transaction's side effects and soft-deletes it.
func (s *transactionService) deleteFound(
	ctx context.Context,
	budgetId uuid.UUID,
	budget *model.Budget,
	txn *model.Transaction,
) error {
	if err := s.lockTransferAccounts(ctx, budgetId, txn.AccountID, txn.TransferAccountID); err != nil {
		return err
	}
	if err := s.applySideEffects(ctx, sideEffectInput{
		budgetId: budgetId,
		oldTxn:   txn,
		newTxn:   nil,
		budget:   budget,
	}); err != nil {
		return err
	}
	if err := s.repo.DeleteById(ctx, budgetId, txn.ID); err != nil {
		return errs.Wrap(errs.CodeTransactionDeleteFailed, "error deleting transaction", err)
	}
	// Its prediction would otherwise stay live, pointing at a deleted row.
	if s.cipherPredictionRepo != nil {
		if err := s.cipherPredictionRepo.DeleteByTransactionID(ctx, budgetId, txn.ID); err != nil {
			return errs.Wrap(errs.CodeTransactionDeleteFailed, "error deleting cipher prediction", err)
		}
	}
	return nil
}

func (s *transactionService) BulkDelete(ctx context.Context, ids []uuid.UUID) (int, error) {
	txCtx, txCancel := context.WithTimeout(ctx, 2*time.Minute)
	defer txCancel()

	budgetId := utils.MustBudgetID(ctx)
	logger.Logger(ctx).Info("bulk deleting transactions", "count", len(ids))

	deleted := 0
	err := write(txCtx, s.dbTxn, "BULK_DELETE", func(txCtx context.Context) error {
		deleted = 0 // the transaction may run again
		budget, err := s.budgetRepo.GetById(txCtx, budgetId)
		if err != nil {
			return errs.Wrap(errs.CodeBudgetLookupFailed, "error fetching budget", err)
		}
		for _, id := range ids {
			found, err := s.lockTransaction(txCtx, budgetId, id, nil)
			if errors.Is(err, repository.ErrNotFound) {
				// Already gone, e.g. the other half of a transfer deleted
				// earlier in this loop.
				continue
			}
			if err != nil {
				return err
			}
			if err := s.deleteFound(txCtx, budgetId, budget, found); err != nil {
				return err
			}
			deleted++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return deleted, nil
}
