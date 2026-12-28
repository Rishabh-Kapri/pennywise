package main

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/factory"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/config"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/httpclient"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"

	"github.com/google/uuid"
)

// BackfillDeps holds all dependencies needed by backfill operations.
type BackfillDeps struct {
	Ollama        *ollamaClient
	EmbeddingRepo repository.TransactionEmbeddingRepository
	PayeeRepo     repository.PayeesRepository
	PayeeRuleRepo repository.PayeeRuleRepository
	CategoryRepo  repository.CategoryRepository
	BudgetID      uuid.UUID
}

// initDeps creates all clients and repositories needed for backfilling.
// Returns the deps, the pennywise API transport client (for loading predictions), and a cleanup function.
func initDeps(
	cfg config.Config,
	pennywiseAPI string,
	budgetID uuid.UUID,
	database *factory.Database,
) (*BackfillDeps, *transport.Client) {
	// Ollama client via shared transport
	ollama := &ollamaClient{
		client:      transport.NewClient("ollama", httpclient.NewHttpTransport(cfg.OllamaURL)),
		callTimeout: cfg.LLMCallTimeout,
	}

	// Pennywise API client via shared transport
	pennywiseEngine := httpclient.NewHttpTransport(pennywiseAPI)
	pennywiseClient := transport.NewClient("pennywise-api", pennywiseEngine)

	return &BackfillDeps{
		Ollama:        ollama,
		EmbeddingRepo: database.TransactionEmbedding,
		PayeeRepo:     database.Payee,
		PayeeRuleRepo: database.PayeeRule,
		CategoryRepo:  database.Category,
		BudgetID:      budgetID,
	}, pennywiseClient
}

func (d *BackfillDeps) getPayee(ctx context.Context, name string) (*model.Payee, error) {
	found, err := d.PayeeRepo.Search(ctx, d.BudgetID, name)
	return first(found, err, "payee")
}

func (d *BackfillDeps) getCategory(ctx context.Context, name string) (*model.Category, error) {
	found, err := d.CategoryRepo.Search(ctx, d.BudgetID, name)
	return first(found, err, "category")
}

func first[T any](found []T, err error, what string) (*T, error) {
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, errs.New(errs.CodeInternalError, "%s not found", what)
	}
	return &found[0], nil
}
