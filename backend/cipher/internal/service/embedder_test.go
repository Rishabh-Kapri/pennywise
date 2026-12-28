package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/client"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// fakeEmbedder returns vector, or fails with err when err is non-nil.
type fakeEmbedder struct {
	vector   []float64
	err      error
	gotModel string
}

func (f *fakeEmbedder) Embed(_ context.Context, model string, _ string) ([]float64, error) {
	f.gotModel = model
	return f.vector, f.err
}

type fakeEmbedModels struct {
	repository.UserLLMModelRepository
	rows    []sharedModel.UserLLMModel
	gotKind []sharedModel.LLMModelKind
}

func (f *fakeEmbedModels) ListUsableForBudget(
	_ context.Context, _ uuid.UUID, kinds ...sharedModel.LLMModelKind,
) ([]sharedModel.UserLLMModel, error) {
	f.gotKind = kinds
	return f.rows, nil
}

type fakeEmbedResolver struct{ embedder client.Embedder }

func (f fakeEmbedResolver) ResolveEmbedder(sharedModel.UserLLMModel) (client.Embedder, error) {
	return f.embedder, nil
}

// Only the default model is ever used: vectors from another one wouldn't be
// comparable to what's stored.
func TestEmbed(t *testing.T) {
	down := errors.New("down")
	notConfigured := errs.New(errs.CodeAIProviderNotConfigured, "")
	tests := []struct {
		name      string
		rows      []sharedModel.UserLLMModel
		embedErr  error
		wantModel string // the model called, blank for none
		wantErr   error
	}{
		{
			name: "uses the default model",
			rows: []sharedModel.UserLLMModel{
				{Slug: "bge-m3", Provider: sharedModel.LLMProviderOllama, IsDefault: true},
				{Slug: "other", Provider: sharedModel.LLMProviderOpenRouter},
			},
			wantModel: "bge-m3",
		},
		{name: "errors without a model", wantErr: notConfigured},
		{
			name:    "doesn't switch models when the default is disabled",
			rows:    []sharedModel.UserLLMModel{{Slug: "other"}},
			wantErr: notConfigured,
		},
		{
			name:      "doesn't try another model on failure",
			rows:      []sharedModel.UserLLMModel{{Slug: "bge-m3", IsDefault: true}, {Slug: "other"}},
			embedErr:  down,
			wantModel: "bge-m3",
			wantErr:   down,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			embedder := &fakeEmbedder{vector: []float64{1}, err: tc.embedErr}
			models := &fakeEmbedModels{rows: tc.rows}
			budgetEmbedder := &BudgetEmbedder{
				Models: models, Clients: fakeEmbedResolver{embedder}, CallTimeout: time.Minute,
			}

			vector, used, err := budgetEmbedder.embed(utils.WithBudgetID(context.Background(), uuid.New()), "text")

			require.Equal(t, tc.wantModel, embedder.gotModel)
			require.Equal(t, []sharedModel.LLMModelKind{sharedModel.LLMModelEmbedding}, models.gotKind)
			switch tc.wantErr {
			case nil:
				require.NoError(t, err)
				require.Equal(t, []float64{1}, vector)
				require.Equal(t, tc.wantModel, used.Slug)
			case notConfigured:
				require.True(t, errs.HasCode(err, errs.CodeAIProviderNotConfigured), "%v", err)
			default:
				require.ErrorIs(t, err, tc.wantErr)
			}
		})
	}
}
