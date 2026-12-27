package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// MessageLearning teaches the pipeline's lookup step who a merchant is.
type MessageLearning struct {
	sources     repository.TransactionSourceRepository
	aliases     repository.CounterpartyAliasRepository
	predictions repository.CipherPredictionRepository
	tx          repository.DBTxn
}

// LearnTransaction teaches the lookup step who a transaction was. Safe to
// repeat. Returns CodeTransactionLearnFailed.
func (s *MessageLearning) LearnTransaction(ctx context.Context, p model.TransactionLearnPayload) error {
	budgetID := utils.MustBudgetID(ctx)
	var err error
	if p.Confirmed {
		err = s.confirmAlias(ctx, budgetID, p)
	} else if p.Source != nil {
		err = s.tx.Do(ctx, func(ctx context.Context) error {
			return s.learnFromSource(ctx, budgetID, p)
		})
	}
	if err != nil {
		return errs.Wrap(errs.CodeTransactionLearnFailed, "learn from transaction", err)
	}
	return nil
}

// confirmAlias applies what the user decided to the transaction's merchant.
func (s *MessageLearning) confirmAlias(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.TransactionLearnPayload,
) error {
	key, err := s.sources.LookupKey(ctx, budgetID, p.TransactionID)
	if err != nil || key == nil {
		return err
	}
	if err := s.aliases.Confirm(ctx, model.CounterpartyAliasConfirm{
		BudgetID:   budgetID,
		Channel:    key.Channel,
		Merchant:   key.Merchant,
		PayeeID:    p.PayeeID,
		CategoryID: p.CategoryID,
		Split:      p.Split,
	}); err != nil {
		return err
	}
	if err := s.predictions.MarkLearned(ctx, budgetID, p.TransactionID); err != nil &&
		!errors.Is(err, repository.ErrNotFound) {
		return err
	}
	logger.Logger(ctx).Info("alias confirmed", "transactionId", p.TransactionID, "channel", key.Channel, "merchant", key.Merchant)
	return nil
}

// learnFromSource teaches the lookup step who the transaction's merchant was.
// The prediction's learned_at is claimed first, so a retry doesn't count the
// merchant twice.
func (s *MessageLearning) learnFromSource(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.TransactionLearnPayload,
) error {
	// Creating the transaction saves its source now. Jobs queued before that
	// still carry it, and saving it twice changes nothing.
	if p.Source.Kind != "" {
		if _, err := s.sources.RecordFromPipeline(ctx, budgetID, p.TransactionID, *p.Source); err != nil {
			return err
		}
	}
	if p.Source.Channel == "" || p.Source.Merchant == "" {
		return nil
	}
	first, err := s.predictions.ClaimLearning(ctx, budgetID, p.TransactionID)
	if err != nil || !first {
		return err
	}
	return s.aliases.Learn(ctx, model.CounterpartyAliasLearn{
		BudgetID:   budgetID,
		Channel:    p.Source.Channel,
		Merchant:   p.Source.Merchant,
		PayeeID:    p.PayeeID,
		CategoryID: p.CategoryID,
	})
}
