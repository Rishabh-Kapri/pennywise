package resolver

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const (
	listTimeout = 30 * time.Second
	// maxListBytes is far more than OpenRouter's list, the longest.
	maxListBytes = 32 << 20
)

// providerURLs are where the hosted providers' lists are. Tests point them at
// a stand-in.
type providerURLs struct{ openRouter, openAI, anthropic string }

var hostedURLs = providerURLs{
	openRouter: "https://openrouter.ai", openAI: "https://api.openai.com", anthropic: "https://api.anthropic.com",
}

// ListModels asks key's provider which chat models it offers. It runs none of
// them.
func (r *resolver) ListModels(ctx context.Context, key sharedModel.UserLLMProvider) ([]sharedModel.ListedLLMModel, error) {
	apikey, err := r.openKey(sharedModel.UserLLMModel{APIKeyEncrypted: key.APIKeyEncrypted})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()
	list := lister{client: r.httpClient, urls: r.urls, apikey: apikey, baseURL: strings.TrimRight(key.BaseURL, "/")}
	var models []sharedModel.ListedLLMModel
	switch key.Provider {
	case sharedModel.LLMProviderOpenRouter:
		models, err = list.openRouter(ctx)
	case sharedModel.LLMProviderOllama:
		models, err = list.ollama(ctx)
	case sharedModel.LLMProviderAnthropic:
		models, err = list.anthropic(ctx)
	case sharedModel.LLMProviderOpenAI:
		models, err = list.openAI(ctx)
	default:
		return nil, errs.New(errs.CodeInvalidArgument, "this provider has no list of models")
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeAIModelUnreachable, "couldn't get the list of models", err)
	}
	return models, nil
}

// lister reads one provider's list of models.
type lister struct {
	client          *http.Client
	urls            providerURLs
	apikey, baseURL string
}

func (l lister) call(ctx context.Context, method, url string, headers map[string]string, body, out any) error {
	var sent io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, sent)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res, err := l.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the provider answered %s", res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, maxListBytes)).Decode(out)
}

func (l lister) get(ctx context.Context, url string, headers map[string]string, out any) error {
	return l.call(ctx, http.MethodGet, url, headers, nil, out)
}

func (l lister) bearer() map[string]string {
	if l.apikey == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + l.apikey}
}

// openRouter's lists are public, so they are asked for without the key.
func (l lister) openRouter(ctx context.Context) ([]sharedModel.ListedLLMModel, error) {
	var all struct {
		Data []struct {
			ID           string `json:"id"`
			Name         string `json:"name"`
			Context      int    `json:"context_length"`
			Architecture struct {
				Input  []string `json:"input_modalities"`
				Output []string `json:"output_modalities"`
			} `json:"architecture"`
			Pricing struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
			Parameters []string `json:"supported_parameters"`
		} `json:"data"`
	}
	if err := l.get(ctx, l.urls.openRouter+"/api/v1/models", nil, &all); err != nil {
		return nil, err
	}
	// Hosts that promise to keep nothing. Without this list, nothing is said
	// about it.
	var private struct {
		Data []struct {
			Model string `json:"model_id"`
		} `json:"data"`
	}
	keepsNothing := map[string]bool{}
	if err := l.get(ctx, l.urls.openRouter+"/api/v1/endpoints/zdr", nil, &private); err == nil {
		for _, host := range private.Data {
			keepsNothing[host.Model] = true
		}
	}
	models := make([]sharedModel.ListedLLMModel, 0, len(all.Data))
	for _, m := range all.Data {
		// A ":batch" model answers hours later.
		if strings.HasSuffix(m.ID, ":batch") || !slices.Contains(m.Architecture.Output, "text") {
			continue
		}
		models = append(models, sharedModel.ListedLLMModel{
			Slug: m.ID, Name: m.Name, ContextTokens: m.Context,
			Tools:    new(slices.Contains(m.Parameters, "tools")),
			Images:   new(slices.Contains(m.Architecture.Input, "image")),
			ChatOnly: len(keepsNothing) > 0 && !keepsNothing[m.ID],
			LLMModelPricing: sharedModel.LLMModelPricing{
				PriceInputPerMTokMicros: perMillion(m.Pricing.Prompt), PriceOutputPerMTokMicros: perMillion(m.Pricing.Completion),
			},
		})
	}
	return models, nil
}

// perMillion turns dollars a token into millionths of a dollar for a million
// tokens. A router's price is -1, as it depends on where a call goes: nil.
func perMillion(usd string) *int64 {
	price, err := strconv.ParseFloat(usd, 64)
	if err != nil || price < 0 || price > 1 {
		return nil
	}
	return new(int64(math.Round(price * 1e12)))
}

// ollama lists what is on the owner's server. Asking about a model doesn't load
// it.
func (l lister) ollama(ctx context.Context) ([]sharedModel.ListedLLMModel, error) {
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := l.get(ctx, l.baseURL+"/api/tags", l.bearer(), &tags); err != nil {
		return nil, err
	}
	models := make([]sharedModel.ListedLLMModel, len(tags.Models))
	embeds := make([]bool, len(tags.Models))
	slots := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, tag := range tags.Models {
		models[i].Slug = tag.Name
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			var about struct {
				Capabilities []string       `json:"capabilities"`
				Info         map[string]any `json:"model_info"`
			}
			// An old server, or one that fails here, still has the model.
			if l.call(ctx, http.MethodPost, l.baseURL+"/api/show", l.bearer(), map[string]string{"model": tag.Name}, &about) != nil {
				return
			}
			if len(about.Capabilities) > 0 {
				embeds[i] = !slices.Contains(about.Capabilities, "completion")
				models[i].Tools = new(slices.Contains(about.Capabilities, "tools"))
				models[i].Images = new(slices.Contains(about.Capabilities, "vision"))
			}
			for name, value := range about.Info {
				if tokens, ok := value.(float64); ok && strings.HasSuffix(name, ".context_length") {
					models[i].ContextTokens = int(tokens)
				}
			}
		})
	}
	wg.Wait()
	chat := make([]sharedModel.ListedLLMModel, 0, len(models))
	for i, m := range models {
		if !embeds[i] {
			chat = append(chat, m)
		}
	}
	return chat, nil
}

func (l lister) anthropic(ctx context.Context) ([]sharedModel.ListedLLMModel, error) {
	var all struct {
		Data []struct {
			ID           string `json:"id"`
			Name         string `json:"display_name"`
			Context      int    `json:"max_input_tokens"`
			Capabilities *struct {
				Images struct {
					Supported bool `json:"supported"`
				} `json:"image_input"`
			} `json:"capabilities"`
		} `json:"data"`
	}
	err := l.get(ctx, l.urls.anthropic+"/v1/models?limit=1000",
		map[string]string{"x-api-key": l.apikey, "anthropic-version": "2023-06-01"}, &all)
	if err != nil {
		return nil, err
	}
	models := make([]sharedModel.ListedLLMModel, 0, len(all.Data))
	for _, m := range all.Data {
		// Every Claude model can call tools.
		listed := sharedModel.ListedLLMModel{Slug: m.ID, Name: m.Name, ContextTokens: m.Context, Tools: new(true)}
		if m.Capabilities != nil {
			listed.Images = new(m.Capabilities.Images.Supported)
		}
		models = append(models, listed)
	}
	return models, nil
}

// notChat are parts of the names of OpenAI's models that don't chat. Its list
// has nothing but names.
var notChat = []string{"embedding", "whisper", "tts", "dall-e", "image", "audio", "realtime", "transcribe", "moderation",
	"sora", "davinci", "babbage", "instruct"}

type openAIModel struct {
	ID      string `json:"id"`
	Created int64  `json:"created"`
}

func (l lister) openAI(ctx context.Context) ([]sharedModel.ListedLLMModel, error) {
	var all struct {
		Data []openAIModel `json:"data"`
	}
	if err := l.get(ctx, l.urls.openAI+"/v1/models", l.bearer(), &all); err != nil {
		return nil, err
	}
	slices.SortStableFunc(all.Data, func(a, b openAIModel) int { return cmp.Compare(b.Created, a.Created) })
	models := make([]sharedModel.ListedLLMModel, 0, len(all.Data))
	for _, m := range all.Data {
		if !slices.ContainsFunc(notChat, func(part string) bool { return strings.Contains(m.ID, part) }) {
			models = append(models, sharedModel.ListedLLMModel{Slug: m.ID})
		}
	}
	return models, nil
}
