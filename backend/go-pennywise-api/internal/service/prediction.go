package service

import (
	"context"
	"errors"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

type PredictionService interface {
	GetAll(ctx context.Context) ([]model.Prediction, error)
	GetAllCipherPredictions(ctx context.Context) ([]model.CipherPredictionRecord, error)
	GetByTransactionID(ctx context.Context, transactionID uuid.UUID) (*model.TransactionPredictionDetails, error)
	Create(ctx context.Context, prediction model.Prediction) ([]model.Prediction, error)
	Update(ctx context.Context, id uuid.UUID, prediction model.Prediction) error
	DeleteById(ctx context.Context, id uuid.UUID) error
	CreateCipherPrediction(ctx context.Context, p model.CipherPredictionRecord) (*model.CipherPredictionRecord, error)
}

type predictionService struct {
	repo       repository.PredictionRepository
	cipherRepo repository.CipherPredictionRepository
}

func NewPredictionService(r repository.PredictionRepository, cr repository.CipherPredictionRepository) PredictionService {
	return &predictionService{repo: r, cipherRepo: cr}
}

func (s *predictionService) GetAll(ctx context.Context) ([]model.Prediction, error) {
	return s.repo.GetAll(ctx, utils.MustBudgetID(ctx))
}

func (s *predictionService) GetAllCipherPredictions(ctx context.Context) ([]model.CipherPredictionRecord, error) {
	return s.cipherRepo.GetAll(ctx, utils.MustBudgetID(ctx))
}

func (s *predictionService) GetByTransactionID(ctx context.Context, transactionID uuid.UUID) (*model.TransactionPredictionDetails, error) {
	budgetID := utils.MustBudgetID(ctx)
	details := &model.TransactionPredictionDetails{}

	cipherPrediction, err := s.cipherRepo.GetByTransactionID(ctx, budgetID, transactionID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	if err == nil {
		details.CipherPrediction = cipherPrediction
	}

	prediction, err := s.repo.GetByTxnId(ctx, budgetID, transactionID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return nil, err
	}
	if err == nil {
		details.Prediction = prediction
	}

	return details, nil
}

func (s *predictionService) Create(ctx context.Context, prediction model.Prediction) ([]model.Prediction, error) {
	prediction.BudgetID = utils.MustBudgetID(ctx)
	return s.repo.Create(ctx, prediction)
}

func (s *predictionService) Update(ctx context.Context, id uuid.UUID, prediction model.Prediction) error {
	// INFO: prediction update for now will only be done through transactions update
	return nil
}

func (s *predictionService) DeleteById(ctx context.Context, id uuid.UUID) error {
	return s.repo.DeleteByTxnId(ctx, utils.MustBudgetID(ctx), id)
}

func (s *predictionService) CreateCipherPrediction(ctx context.Context, p model.CipherPredictionRecord) (*model.CipherPredictionRecord, error) {
	p.BudgetID = utils.MustBudgetID(ctx)
	return s.cipherRepo.Create(ctx, p)
}
