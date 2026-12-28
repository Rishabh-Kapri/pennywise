package service

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// Transactions are the transaction services: one for each thing done with a
// transaction.
//
// Writes that take ifMatch, the version the caller read (the If-Match header),
// refuse with errs.CodeTransactionVersionConflict and write nothing when it's
// set and the transaction has moved on. nil skips the check.
type Transactions struct {
	Queries   *TransactionQueries
	Writer    *TransactionWriter
	Review    *TransactionReview
	Locations *TransactionLocations
	Deletion  *TransactionDeletion
	Feedback  *PredictionFeedback
	Backfill  *LearningBackfill
}

// TransactionDeps is what the transaction services are built from.
type TransactionDeps struct {
	Transactions repository.TransactionRepository
	Budgets      repository.BudgetRepository
	Accounts     repository.AccountRepository
	Payees       repository.PayeesRepository
	Categories   repository.CategoryRepository
	Memory       ReceiptMemory
	Predictions  repository.CipherPredictionRepository
	PayeeRules   repository.PayeeRuleRepository
	Embeddings   repository.TransactionEmbeddingRepository
	Cipher       CipherClient
	Geocode      GeocodeService
	Tx           repository.DBTxn
	// Broker is nil when the job queue is off.
	Broker job.Broker
}

func NewTransactions(d TransactionDeps) Transactions {
	store := transactionStore{d.Transactions}
	rules := transactionRules{budgets: d.Budgets, accounts: d.Accounts, payees: d.Payees, categories: d.Categories}
	feedback := &PredictionFeedback{predictions: d.Predictions, broker: d.Broker, receipts: d.Memory}
	locations := &TransactionLocations{store: store, geocode: d.Geocode, tx: d.Tx}
	deletion := &TransactionDeletion{store: store, feedback: feedback, tx: d.Tx}
	return Transactions{
		Queries: &TransactionQueries{repo: d.Transactions},
		Writer: &TransactionWriter{
			store:     store,
			rules:     rules,
			transfers: transferPairs{store: store, accounts: d.Accounts, deletion: deletion},
			feedback:  feedback,
			locations: locations,
			tx:        d.Tx,
		},
		Review:    &TransactionReview{rules: rules, store: store, feedback: feedback, tx: d.Tx},
		Locations: locations,
		Deletion:  deletion,
		Feedback:  feedback,
		Backfill: &LearningBackfill{
			predictions: d.Predictions,
			payeeRules:  d.PayeeRules,
			embeddings:  d.Embeddings,
			cipher:      d.Cipher,
			tx:          d.Tx,
		},
	}
}

// TransactionQueries reads the budget's transactions.
type TransactionQueries struct {
	repo repository.TransactionRepository
}

func (s *TransactionQueries) GetAll(ctx context.Context) ([]model.Transaction, error) {
	return s.repo.GetAll(ctx, utils.MustBudgetID(ctx), nil)
}

func (s *TransactionQueries) GetAllNormalized(
	ctx context.Context,
	filter *model.TransactionFilter,
) (model.PaginatedResponse[model.Transaction], error) {
	return s.repo.GetAllNormalized(ctx, utils.MustBudgetID(ctx), filter)
}

// GetFacets lists the payees, accounts, categories and tags found in the
// transactions the filter matches. See model.TransactionFacets.
func (s *TransactionQueries) GetFacets(
	ctx context.Context,
	filter *model.TransactionFilter,
) (model.TransactionFacets, error) {
	return s.repo.GetFacets(ctx, utils.MustBudgetID(ctx), filter)
}
