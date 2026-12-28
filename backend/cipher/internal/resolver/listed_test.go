package resolver

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/transport"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

func TestListModels(t *testing.T) {
	answers := map[string]string{
		"GET /api/v1/models": `{"data":[
			{"id":"a/chat","name":"A: Chat","context_length":200000,"architecture":{"input_modalities":["text","image"],"output_modalities":["text"]},
			 "pricing":{"prompt":"0.00000015","completion":"0.0000006"},"supported_parameters":["tools"]},
			{"id":"a/chat:batch","architecture":{"output_modalities":["text"]},"pricing":{}},
			{"id":"a/router","architecture":{"input_modalities":["text"],"output_modalities":["text"]},"pricing":{"prompt":"-1","completion":"-1"}},
			{"id":"a/painter","architecture":{"output_modalities":["image"]},"pricing":{}}]}`,
		"GET /api/v1/endpoints/zdr":    `{"data":[{"model_id":"a/chat"}]}`,
		"GET /api/tags":                `{"models":[{"name":"gemma4:12b"},{"name":"bge-m3:latest"},{"name":"old:1b"}]}`,
		"POST /api/show gemma4:12b":    `{"capabilities":["completion","tools","vision"],"model_info":{"gemma4.context_length":131072}}`,
		"POST /api/show bge-m3:latest": `{"capabilities":["embedding"],"model_info":{}}`,
		"GET /v1/models": `{"data":[{"id":"claude-x","display_name":"Claude X","max_input_tokens":500000,"capabilities":{"image_input":{"supported":true}}},
			{"id":"text-embedding-3","created":9},{"id":"gpt-new","created":8}]}`,
	}
	var mu sync.Mutex // models are asked about side by side
	headers := map[string]http.Header{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Method + " " + r.URL.Path
		if r.Method == http.MethodPost {
			body, _ := io.ReadAll(r.Body)
			key += " " + strings.Split(string(body), `"`)[3]
		}
		mu.Lock()
		defer mu.Unlock()
		headers[r.URL.Path] = r.Header
		if answer, ok := answers[key]; ok {
			_, _ = io.WriteString(w, answer)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	box, err := utils.NewSecretBox(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32))))
	require.NoError(t, err)
	sealed, err := box.Seal("secret-key")
	require.NoError(t, err)
	r := NewResolver(box, transport.NewUserURLClient(true), nil, nil).(*resolver)
	r.urls = providerURLs{server.URL, server.URL, server.URL}
	list := func(provider model.LLMProviderName) []model.ListedLLMModel {
		t.Helper()
		models, err := r.ListModels(context.Background(), model.UserLLMProvider{Provider: provider, APIKeyEncrypted: sealed, BaseURL: server.URL + "/"})
		require.NoError(t, err)
		return models
	}

	require.Equal(t, []model.ListedLLMModel{
		{Slug: "a/chat", Name: "A: Chat", ContextTokens: 200000, Tools: new(true), Images: new(true),
			LLMModelPricing: model.LLMModelPricing{PriceInputPerMTokMicros: new(int64(150_000)), PriceOutputPerMTokMicros: new(int64(600_000))}},
		{Slug: "a/router", Tools: new(false), Images: new(false), ChatOnly: true},
	}, list(model.LLMProviderOpenRouter))
	require.Empty(t, headers["/api/v1/models"].Get("Authorization"), "a public list needs no key")

	require.Equal(t, []model.ListedLLMModel{
		{Slug: "gemma4:12b", ContextTokens: 131072, Tools: new(true), Images: new(true)},
		{Slug: "old:1b"},
	}, list(model.LLMProviderOllama), "embedding models can't chat")
	require.Equal(t, "Bearer secret-key", headers["/api/tags"].Get("Authorization"))

	require.Equal(t, model.ListedLLMModel{Slug: "claude-x", Name: "Claude X", ContextTokens: 500000, Tools: new(true), Images: new(true)},
		list(model.LLMProviderAnthropic)[0])
	require.Equal(t, "secret-key", headers["/v1/models"].Get("X-Api-Key"))
	require.Equal(t, []string{"gpt-new", "claude-x"}, []string{list(model.LLMProviderOpenAI)[0].Slug, list(model.LLMProviderOpenAI)[1].Slug})

	_, err = r.ListModels(context.Background(), model.UserLLMProvider{Provider: model.LLMProviderLumo})
	require.ErrorContains(t, err, "no list")
	delete(answers, "GET /api/tags")
	_, err = r.ListModels(context.Background(), model.UserLLMProvider{Provider: model.LLMProviderOllama, BaseURL: server.URL})
	require.ErrorContains(t, err, "404")
}
