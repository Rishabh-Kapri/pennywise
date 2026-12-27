package service

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// LearningBackfill teaches the pipeline from past predictions that never did.
type LearningBackfill struct {
	// running single-flights the backfill: a second call while one is in
	// flight would re-read the same pending page and pay for the same LLM
	// round-trips twice.
	running atomic.Bool

	predictions repository.CipherPredictionRepository
	payeeRules  repository.PayeeRuleRepository
	embeddings  repository.TransactionEmbeddingRepository
	cipher      CipherClient
	tx          repository.DBTxn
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

// Status reports how much of the budget's prediction history has taught
// the pipeline, and whether a backfill is currently running.
func (s *LearningBackfill) Status(ctx context.Context) (model.LearningStats, error) {
	budgetId := utils.MustBudgetID(ctx)
	if s.predictions == nil {
		return model.LearningStats{}, errs.New(errs.CodeInternalError, "cipher prediction repository is not configured")
	}
	stats, err := s.predictions.LearningStats(ctx, budgetId)
	if err != nil {
		return model.LearningStats{}, err
	}
	stats.Running = s.running.Load()
	return stats, nil
}

// Start starts learning over past predictions that never taught the
// pipeline -- transactions approved before learning worked, or whose learning
// step failed at the time.
//
// The work runs in the background and the call returns as soon as it is queued:
// each item costs two LLM round-trips against a local model, so even a small
// page runs far past the proxy's request timeout. Progress is durable rather
// than streamed -- every item stamps learned_at or learn_error as it finishes --
// so callers poll GET /api/predictions/learning to follow along.
func (s *LearningBackfill) Start(
	ctx context.Context,
	req model.LearningBackfillRequest,
) (*model.LearningBackfillResult, error) {
	budgetId := utils.MustBudgetID(ctx)
	log := logger.Logger(ctx)

	if s.predictions == nil {
		return nil, errs.New(errs.CodeInternalError, "cipher prediction repository is not configured")
	}

	limit := pageLimit(req.Limit, defaultLearningBackfillLimit, maxLearningBackfillLimit)

	candidates, err := s.predictions.ListPendingLearning(ctx, budgetId, limit, req.RetryFailed)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "error listing predictions pending learning", err)
	}

	result := &model.LearningBackfillResult{Queued: len(candidates)}
	if stats, err := s.predictions.LearningStats(ctx, budgetId); err != nil {
		log.Warn("could not read learning stats", "error", err)
	} else {
		result.Remaining = stats.Pending
	}

	if len(candidates) == 0 {
		result.Running = s.running.Load()
		return result, nil
	}
	if !s.running.CompareAndSwap(false, true) {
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
		defer s.running.Store(false)
		runCtx, cancel := context.WithTimeout(bgCtx, learningBackfillRunTimeout)
		defer cancel()
		s.run(runCtx, budgetId, candidates)
	}()

	result.Started = true
	result.Running = true
	return result, nil
}

// run works the page sequentially: each item calls out to cipher
// for an extraction and an embedding, and a local model serves those one at a
// time anyway, so parallel requests would only queue behind each other. A failed
// item is recorded on its prediction and the run carries on.
func (s *LearningBackfill) run(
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
		err := s.learnAndRecord(itemCtx, budgetId, txn)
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

// learnAndRecord turns one confirmed transaction into a payee rule and
// an AUTO_LEARNED embedding, then stamps the prediction so a backfill can tell
// what has already been learned from. Only the backfill runs it now: nothing in
// the job pipeline reads payee rules or embeddings, so approving a transaction
// just confirms its alias (LearnFromTransaction).
//
// The outcome is recorded on the cipher prediction either way -- learning is
// best-effort and nothing upstream surfaces its failures, so learn_error is the
// only place a broken learning step becomes visible.
func (s *LearningBackfill) learnAndRecord(
	ctx context.Context,
	budgetId uuid.UUID,
	txn model.Transaction,
) error {
	err := s.learn(ctx, budgetId, txn)
	if err == nil {
		return nil
	}
	if s.predictions != nil {
		if markErr := s.predictions.MarkLearnFailed(ctx, budgetId, txn.ID, err.Error()); markErr != nil {
			logger.Logger(ctx).Warn("failed to record learning error", "txnId", txn.ID, "error", markErr)
		}
	}
	return err
}

func (s *LearningBackfill) learn(
	ctx context.Context,
	budgetId uuid.UUID,
	txn model.Transaction,
) error {
	generatedEmbedding, err := s.cipher.GenerateTransactionEmbedding(ctx, TransactionEmbeddingRequest{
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
	if err := s.tx.Do(ctx, func(ctx context.Context) error {
		if err := s.payeeRules.CreatePayeeRule(ctx, payeeRule); err != nil {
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
		if err := s.embeddings.Upsert(ctx, embedding, vector); err != nil {
			return errs.Wrap(errs.CodeInternalError, "error upserting transaction embedding", err)
		}

		if s.predictions != nil {
			// Absent for a transaction the pipeline did not create; the rule and
			// embedding above are still worth keeping.
			if err := s.predictions.MarkLearned(ctx, budgetId, txn.ID); err != nil && !errors.Is(err, repository.ErrNotFound) {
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
