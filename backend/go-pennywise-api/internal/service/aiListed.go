package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"

	"github.com/google/uuid"
)

// ErrAIModelListFailed: the provider gave no list. A model can still be added by
// its name.
var ErrAIModelListFailed = errors.New("couldn't get the list of models from this provider")

// maxListedAtOnce bounds how many models are added in one go.
const maxListedAtOnce = 50

// ModelLister gets the chat models a provider offers the user's saved key. The
// real one asks cipher, which can open the key.
type ModelLister func(ctx context.Context, provider model.LLMProviderName) ([]model.ListedLLMModel, error)

func NewCipherModelLister(cipher *transport.Client) ModelLister {
	return func(ctx context.Context, provider model.LLMProviderName) ([]model.ListedLLMModel, error) {
		models, err := transport.Get[[]model.ListedLLMModel](ctx, cipher, "/api/llm/providers/"+url.PathEscape(string(provider))+"/models")
		if errs.StatusOf(err) == http.StatusNotFound {
			return nil, repository.ErrLLMProviderNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrAIModelListFailed, err)
		}
		return models, nil
	}
}

// AIModelPicker adds chat models from a provider's own list.
type AIModelPicker struct {
	Repo       repository.UserLLMModelStore
	Listed     ModelLister
	IsDemoUser IsDemoUser
}

func (p AIModelPicker) List(ctx context.Context, userID uuid.UUID, provider model.LLMProviderName) ([]model.ListedLLMModel, error) {
	if p.IsDemoUser(ctx, userID) {
		return nil, ErrAIProviderReadOnly
	}
	if !provider.Valid() || !provider.ServesChat() {
		return nil, fmt.Errorf("%w: %q has no chat models", ErrInvalidAIProvider, provider)
	}
	return p.Listed(ctx, provider)
}

// Add saves the models named in req with the prices on the provider's list. One
// that is saved already stays as it is. They aren't tested: a test of each
// would load each on the owner's own server, or cost money.
func (p AIModelPicker) Add(ctx context.Context, userID uuid.UUID, req model.AddListedModelsRequest) ([]model.UserLLMModel, error) {
	if len(req.Slugs) == 0 || len(req.Slugs) > maxListedAtOnce {
		return nil, fmt.Errorf("%w: pick 1 to %d models", ErrInvalidAIModel, maxListedAtOnce)
	}
	listed, err := p.List(ctx, userID, req.Provider)
	if err != nil {
		return nil, err
	}
	bySlug := make(map[string]model.ListedLLMModel, len(listed))
	for _, m := range listed {
		bySlug[m.Slug] = m
	}
	for _, slug := range req.Slugs {
		if _, ok := bySlug[slug]; !ok {
			return nil, fmt.Errorf("%w: %s isn't on the provider's list any more", ErrInvalidAIModel, slug)
		}
	}
	added := make([]model.UserLLMModel, 0, len(req.Slugs))
	for _, slug := range req.Slugs {
		m, err := p.Repo.Create(ctx, userID, repository.UserLLMModelCreate{
			Provider: req.Provider, Kind: model.LLMModelChat, Slug: slug, Pricing: bySlug[slug].LLMModelPricing,
		})
		if errors.Is(err, repository.ErrLLMModelExists) {
			continue
		}
		if err != nil {
			return nil, err
		}
		added = append(added, *m)
	}
	return added, nil
}
