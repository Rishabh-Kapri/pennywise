package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

type pickedRepo struct {
	repository.UserLLMModelStore
	created []repository.UserLLMModelCreate
}

func (r *pickedRepo) Create(_ context.Context, _ uuid.UUID, in repository.UserLLMModelCreate) (*model.UserLLMModel, error) {
	if in.Slug == "saved" {
		return nil, repository.ErrLLMModelExists
	}
	r.created = append(r.created, in)
	return &model.UserLLMModel{Slug: in.Slug}, nil
}

func TestAddListedModels(t *testing.T) {
	ctx, user := context.Background(), uuid.New()
	price := model.LLMModelPricing{PriceInputPerMTokMicros: new(int64(5))}
	repo := &pickedRepo{}
	picker := AIModelPicker{
		Repo: repo, IsDemoUser: func(context.Context, uuid.UUID) bool { return false },
		Listed: func(context.Context, model.LLMProviderName) ([]model.ListedLLMModel, error) {
			return []model.ListedLLMModel{{Slug: "a", LLMModelPricing: price}, {Slug: "saved"}, {Slug: "b"}}, nil
		},
	}
	pick := func(slugs ...string) ([]model.UserLLMModel, error) {
		return picker.Add(ctx, user, model.AddListedModelsRequest{Provider: model.LLMProviderOpenRouter, Slugs: slugs})
	}

	_, err := pick("a", "made-up")
	require.ErrorIs(t, err, ErrInvalidAIModel)
	require.Empty(t, repo.created, "one bad name adds nothing")
	_, err = pick()
	require.ErrorIs(t, err, ErrInvalidAIModel)

	added, err := pick("a", "saved")
	require.NoError(t, err)
	require.Len(t, added, 1)
	require.Equal(t, []repository.UserLLMModelCreate{
		{Provider: model.LLMProviderOpenRouter, Kind: model.LLMModelChat, Slug: "a", Pricing: price},
	}, repo.created, "the provider's price, and not marked as tested")

	_, err = picker.List(ctx, user, model.LLMProviderTypeSafe)
	require.ErrorIs(t, err, ErrInvalidAIProvider)
	picker.IsDemoUser = func(context.Context, uuid.UUID) bool { return true }
	_, err = pick("a")
	require.ErrorIs(t, err, ErrAIProviderReadOnly)
}
