package service

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

// TransactionSourceService serves the bank text behind a transaction.
type TransactionSourceService interface {
	// ListByTransaction returns the transaction's sources, oldest first.
	ListByTransaction(ctx context.Context, transactionID uuid.UUID) ([]model.TransactionSource, error)
}

type transactionSourceService struct {
	repo repository.TransactionSourceRepository
}

func NewTransactionSourceService(repo repository.TransactionSourceRepository) TransactionSourceService {
	return &transactionSourceService{repo: repo}
}

func (s *transactionSourceService) ListByTransaction(
	ctx context.Context,
	transactionID uuid.UUID,
) ([]model.TransactionSource, error) {
	sources, err := s.repo.ListByTransaction(ctx, utils.MustBudgetID(ctx), transactionID)
	if err != nil {
		return nil, err
	}
	a := access(ctx)
	visible := make([]model.TransactionSource, 0, len(sources))
	for _, source := range sources {
		if source.Kind == "SMS" && a.sms(source.SMSOrigin) || source.Kind == "EMAIL" && a.email(source.MailAccount) || source.Kind == "STATEMENT_LINE" && a.statement(source.ImportedBy) {
			visible = append(visible, source)
		}
	}
	return visible, nil
}
