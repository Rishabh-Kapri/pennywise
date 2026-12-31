package factory

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/resolver"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// provider answers like Ollama and like a decisions endpoint, and keeps what it
// was sent. A chat reply names the blanks around "To" and "A/C", as a model
// copying from the message would.
type provider struct {
	*httptest.Server
	mu     sync.Mutex
	bodies []string
	reply  func(prompt string) string
}

func newProvider(t *testing.T, reply func(prompt string) string) *provider {
	p := &provider{reply: reply}
	p.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		p.bodies = append(p.bodies, string(body))
		p.mu.Unlock()
		var chat struct {
			Messages []struct{ Content string }
		}
		_ = json.Unmarshal(body, &chat)
		if len(chat.Messages) == 0 {
			_, _ = w.Write([]byte(`{"model":"jev","answers":{"isTransaction":{"type":"noul","noul":0.99},"detailsMatch":{"type":"noul","noul":0.98},
				"messageType":{"type":"choice","choice":"transaction"},"transactionType":{"type":"choice","choice":"debit"},"channel":{"type":"choice","choice":"UPI"}}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "m", "done": true, "done_reason": "stop",
			"message": map[string]string{"role": "assistant", "content": p.reply(chat.Messages[len(chat.Messages)-1].Content)}})
	}))
	t.Cleanup(p.Close)
	return p
}

type budgetCategories struct {
	repository.CategoryRepository
	list []sharedModel.CategorySimplified
}

func (b budgetCategories) GetAllSimplified(context.Context, uuid.UUID) ([]sharedModel.CategorySimplified, error) {
	return b.list, nil
}

func (b budgetCategories) FindClosestSimplified(context.Context, uuid.UUID, string, int) ([]sharedModel.CategoryNameMatch, error) {
	return nil, nil
}

var toRe = regexp.MustCompile(`(?m)^To (\[name \d+\]|.+)$`)

func readReply(prompt string) string {
	if strings.HasPrefix(prompt, "Merchant: ") {
		return `{"merchantName":"Book World","suggestedTag":"Books","confidence":92}`
	}
	to := ""
	if m := toRe.FindStringSubmatch(prompt); m != nil {
		to = m[1]
	}
	out, _ := json.Marshal(map[string]any{"account": "[name 1] Bank 7788", "merchant": to, "currency": "INR", "amount": -640, "date": "2026-12-21",
		"company": to, "amountDue": 640, "dueDate": "2026-12-21"})
	return string(out)
}

func cloudPipeline(t *testing.T, chat, decision sharedModel.UserLLMModel) (MessagePipeline, resolver.Resolver) {
	t.Helper()
	tel, err := otelSDK.NewTelemetry(context.Background(), otelSDK.Config{ServiceName: "test", OtelSdkDisabled: true})
	require.NoError(t, err)
	box, err := utils.NewSecretBox(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	require.NoError(t, err)
	decision.APIKeyEncrypted, err = box.Seal("key")
	require.NoError(t, err)
	clients := resolver.NewResolver(box, http.DefaultClient, tel, nil)
	on := true
	p, err := NewMessagePipeline(Deps{
		PipelineSteps: stepOverrides{rows: []sharedModel.PipelineStepOverride{
			{Pipeline: pipeline.MessagePipeline, Step: string(pipeline.StepExtract), Fallback: &on},
		}},
		LLMModels: usableModels{models: []sharedModel.UserLLMModel{chat, decision}},
		Categories: budgetCategories{list: []sharedModel.CategorySimplified{
			{ID: uuid.MustParse("00000000-0000-0000-0000-000000000001"), Name: "📚 Books (Marigold)", Description: "Novels for Asha at Lotus Nagar"},
			{ID: uuid.New(), Name: "Marigold flat", Description: "Neel Kunj dues"},
		}},
		Clients: clients, LLMCallTimeout: 5 * time.Second,
	})
	require.NoError(t, err)
	return p, clients
}

func models(p *provider) (chat, decision sharedModel.UserLLMModel) {
	chat = sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Provider: sharedModel.LLMProviderOllama, Slug: "big-cloud", BaseURL: p.URL, IsDefault: true}
	decision = sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelDecision, Provider: sharedModel.LLMProviderTypeSafe, Slug: "jev", Endpoint: p.URL, IsDefault: true}
	return chat, decision
}

// secrets are all in the messages below, and may never reach a cloud model.
var secrets = strings.Fields(`marigold lotus nagar pune 411999 neel kunj 702 flat asha verma okbank asha.v
	612345678901 18001234567 7300000000 50100012347788 saffron tulip.in ravi`)

func leaks(t *testing.T, p *provider) {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, body := range p.bodies {
		// Only what comes from the user: the fixed prompts are the app's own.
		body = strings.ToLower(body)
		for _, secret := range secrets {
			if strings.Contains(body, secret) {
				t.Errorf("%q was sent", secret)
			}
		}
	}
}

// Every step of a message on cloud models, down to the bytes on the wire.
func TestCloudModelsGetOnlySafeWords(t *testing.T) {
	const tail = "\nFrom Saffron Bank A/C *7788\nOn 21/12/26\nRef 612345678901\nNot You?\nCall 18001234567/SMS BLOCK UPI to 7300000000\n" +
		"Flat 702, Neel Kunj, Marigold Road, Lotus Nagar, Pune 411999. Account Number 50100012347788, asha.v@okbank, care@tulip.in"
	ctx := utils.WithBudgetID(context.Background(), uuid.New())
	for name, tt := range map[string]struct {
		msg      ports.Message
		merchant string
		category string
	}{
		"a shop":              {ports.Message{Subject: "Dear Asha Verma, Marigold Road", Body: "Sent Rs.640.00\nTo BOOK WORLD" + tail}, "BOOK WORLD", "📚 Books (Marigold)"},
		"a person":            {ports.Message{Body: "Sent Rs.640.00\nTo ASHA VERMA" + tail}, "ASHA VERMA", ""},
		"an address as payee": {ports.Message{Body: "Sent Rs.640.00\nTo NEEL KUNJ FLAT" + tail}, "NEEL KUNJ FLAT", ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProvider(t, readReply)
			steps, _ := cloudPipeline(t, first(models(p)), second(models(p)))
			budget := uuid.New()

			check, err := steps.Check(ctx, budget)
			require.NoError(t, err)
			verdict, err := check.Check(ctx2(ctx, sharedModel.LLMPurposePipelineCheck), tt.msg)
			require.NoError(t, err)
			require.True(t, verdict.IsTransaction)

			extract, err := steps.Extract(ctx, budget)
			require.NoError(t, err)
			read, err := extract.Extract(ctx2(ctx, sharedModel.LLMPurposePipelineExtract), tt.msg)
			require.NoError(t, err)
			require.Equal(t, tt.merchant, read.Merchant, "the real name is back")
			require.True(t, strings.HasSuffix(read.Account, "Bank 7788"), read.Account)
			bill, err := extract.ExtractBill(ctx2(ctx, sharedModel.LLMPurposePipelineExtract), tt.msg)
			require.NoError(t, err)
			require.Equal(t, tt.merchant, bill.Biller)
			_, err = extract.ExtractRefund(ctx2(ctx, sharedModel.LLMPurposePipelineExtract), tt.msg)
			require.NoError(t, err)

			verify, err := steps.Verify(ctx, budget)
			require.NoError(t, err)
			verified, err := verify.Verify(ctx2(ctx, sharedModel.LLMPurposePipelineVerify), tt.msg, read)
			require.NoError(t, err)
			require.True(t, verified.Valid)
			require.Equal(t, "612345678901", verified.Ref)
			require.Equal(t, "asha.v@okbank", verified.VPA)

			predict, err := steps.Predict(ctx, budget)
			require.NoError(t, err)
			calls := len(p.bodies)
			got, err := predict.Predict(ctx2(ctx, sharedModel.LLMPurposePipelinePredict), tt.msg, read)
			require.NoError(t, err)
			require.Equal(t, tt.category, got.CategoryName)
			if tt.category == "" {
				require.Len(t, p.bodies, calls, "nothing was sent")
				require.NotEmpty(t, got.Reasoning)
			}
			leaks(t, p)
		})
	}
}

// The owner can hold their own server's model to the same blanks, task by task.
func TestOwnServerRedacted(t *testing.T) {
	ctx := utils.WithBudgetID(context.Background(), uuid.New())
	p := newProvider(t, readReply)
	chat, decision := models(p)
	chat.Slug = "home"
	chat.Privacy = sharedModel.LLMPrivacy{sharedModel.LLMPrivacyMessages: {Mode: sharedModel.LLMPrivacyRedacted}}
	msg := ports.Message{Body: "Sent Rs.640.00\nTo ASHA VERMA\nOn 21/12/26"}
	steps, clients := cloudPipeline(t, chat, decision)

	extract, err := steps.Extract(ctx, uuid.New())
	require.NoError(t, err)
	got, err := extract.Extract(ctx2(ctx, sharedModel.LLMPurposePipelineExtract), msg)
	require.NoError(t, err)
	require.Equal(t, "ASHA VERMA", got.Merchant)
	require.Contains(t, p.bodies[0], "640", "the amount stays")
	leaks(t, p)

	llm, err := clients.ResolveLLM(chat)
	require.NoError(t, err)
	_, err = llm.Chat(ctx2(ctx, sharedModel.LLMPurposePipelineExtract), sharedModel.ChatRequest{Model: "home"}, nil)
	require.True(t, errs.HasCode(err, errs.CodeAIModelNotAllowed), err)

	// Categories weren't redacted, so that step gets the name.
	predict, err := steps.Predict(ctx, uuid.New())
	require.NoError(t, err)
	_, err = predict.Predict(ctx2(ctx, sharedModel.LLMPurposePipelinePredict), msg, got)
	require.NoError(t, err)
	require.Contains(t, p.bodies[len(p.bodies)-1], "ASHA VERMA")
}

// A caller that goes to a cloud model directly is refused, whatever it's for.
func TestCloudModelsRefuseWhatIsntRebuilt(t *testing.T) {
	p := newProvider(t, readReply)
	chat, decision := models(p)
	_, clients := cloudPipeline(t, chat, decision)
	llm, err := clients.ResolveLLM(chat)
	require.NoError(t, err)
	for _, purpose := range []sharedModel.LLMUsagePurpose{
		"parse_extract", "predict_summarize", sharedModel.LLMPurposePipelineCheck, sharedModel.LLMPurposePipelineExtract, sharedModel.LLMPurposePipelinePredict,
		sharedModel.LLMPurposeCategoryDescribe, sharedModel.LLMPurposeStatementExtract, sharedModel.LLMPurposeStatementFallback,
	} {
		_, err := llm.Chat(ctx2(context.Background(), purpose), sharedModel.ChatRequest{Model: "big-cloud"}, nil)
		require.True(t, errs.HasCode(err, errs.CodeAIModelNotAllowed), "%s: %v", purpose, err)
	}
	embedder, err := clients.ResolveEmbedder(sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelEmbedding, Provider: sharedModel.LLMProviderOllama, Slug: "e-cloud", BaseURL: p.URL})
	require.NoError(t, err)
	_, err = embedder.Embed(context.Background(), "e-cloud", "debit ASHA VERMA")
	require.True(t, errs.HasCode(err, errs.CodeAIModelNotAllowed), err)
	require.Empty(t, p.bodies)
}

// A model on the owner's own server reads the message as it is, and when that
// server is off the next model gets it, or the error says to wait.
func TestOwnServer(t *testing.T) {
	ctx := ctx2(utils.WithBudgetID(context.Background(), uuid.New()), sharedModel.LLMPurposePipelineExtract)
	msg := ports.Message{Body: "Sent Rs.640.00\nTo ASHA VERMA\nOn 21/12/26"}
	home, away := newProvider(t, readReply), newProvider(t, readReply)
	local := sharedModel.UserLLMModel{ID: uuid.New(), Kind: sharedModel.LLMModelChat, Provider: sharedModel.LLMProviderOllama, Slug: "home", BaseURL: home.URL, IsDefault: true}
	other, _ := models(away)
	other.IsDefault = false

	steps, _ := cloudPipeline(t, local, other)
	extract, err := steps.Extract(ctx, uuid.New())
	require.NoError(t, err)
	_, err = extract.Extract(ctx, msg)
	require.NoError(t, err)
	require.Contains(t, home.bodies[0], "ASHA VERMA")
	require.Empty(t, away.bodies)

	home.Close()
	got, err := extract.Extract(ctx, msg)
	require.NoError(t, err)
	require.Equal(t, "ASHA VERMA", got.Merchant)
	require.Len(t, away.bodies, 1)
	leaks(t, away)

	away.Close()
	_, err = extract.Extract(ctx, msg)
	require.True(t, errs.HasCode(err, errs.CodeAIModelUnreachable), err)
}

// The owner may show one picked cloud model everything for one try. The same
// model on the next message, and any other model, is held to the blanks.
func TestShowAllIsForOnePickOnly(t *testing.T) {
	ctx := utils.WithBudgetID(context.Background(), uuid.New())
	p, budget := newProvider(t, readReply), uuid.New()
	chat, decision := models(p)
	msg := ports.Message{Body: "Sent Rs.640.00\nTo ASHA VERMA\nA/C 50100012347788\nFlat 702, Marigold Road\nOn 21/12/26"}
	steps, clients := cloudPipeline(t, chat, decision)
	extract := func(ctx context.Context) {
		t.Helper()
		step, err := steps.Extract(ctx, budget)
		require.NoError(t, err)
		got, err := step.Extract(ctx2(ctx, sharedModel.LLMPurposePipelineExtract), msg)
		require.NoError(t, err)
		require.Equal(t, "ASHA VERMA", got.Merchant)
	}

	shown, err := steps.WithModel(ctx, budget, pipeline.StepExtract, Pick{ModelID: chat.ID, ShowAll: true})
	require.NoError(t, err)
	extract(shown)
	require.Contains(t, p.bodies[0], "ASHA VERMA")
	require.Contains(t, p.bodies[0], "Marigold Road")
	require.NotContains(t, p.bodies[0], "50100012347788", "no model gets account numbers")

	// Predict wasn't picked, so the same ctx keeps the person's name from it.
	predict, err := steps.Predict(shown, budget)
	require.NoError(t, err)
	_, err = predict.Predict(ctx2(shown, sharedModel.LLMPurposePipelinePredict), msg, ports.ExtractedEntities{Merchant: "ASHA VERMA", Amount: -640})
	require.NoError(t, err)
	require.Len(t, p.bodies, 1, "nothing was sent")
	picked, err := steps.WithModel(ctx, budget, pipeline.StepPredict, Pick{ModelID: chat.ID, ShowAll: true})
	require.NoError(t, err)
	predict, err = steps.Predict(picked, budget)
	require.NoError(t, err)
	_, err = predict.Predict(ctx2(picked, sharedModel.LLMPurposePipelinePredict), msg, ports.ExtractedEntities{Merchant: "ASHA VERMA", Amount: -640})
	require.NoError(t, err)
	require.Contains(t, p.bodies[1], "ASHA VERMA")
	require.Contains(t, p.bodies[1], "Marigold", "and the categories' own names")

	// Next, the same model as always, though a client for it is already made.
	p.bodies = nil
	extract(ctx)
	plain, err := steps.WithModel(ctx, budget, pipeline.StepExtract, Pick{ModelID: chat.ID})
	require.NoError(t, err)
	extract(plain)
	require.Len(t, p.bodies, 2)
	leaks(t, p)

	// Statements too, and never the chat.
	for _, purpose := range []sharedModel.LLMUsagePurpose{sharedModel.LLMPurposeStatementExtract, sharedModel.LLMPurposeReceiptRead} {
		_, err := pipelineClient(t, clients, chat, true).Chat(ctx2(ctx, purpose), sharedModel.ChatRequest{Model: "big-cloud", Messages: []sharedModel.AgentMessage{{Role: sharedModel.RoleUser}}}, nil)
		require.NoError(t, err, purpose)
		_, err = pipelineClient(t, clients, chat, false).Chat(ctx2(ctx, purpose), sharedModel.ChatRequest{Model: "big-cloud"}, nil)
		require.True(t, errs.HasCode(err, errs.CodeAIModelNotAllowed), purpose)
	}
	chat.ShownAll, chat.Privacy = true, sharedModel.LLMPrivacy{sharedModel.LLMPrivacyAssistant: {Mode: sharedModel.LLMPrivacyOff}}
	require.Equal(t, sharedModel.LLMPrivacyOff, chat.PrivacyRule(sharedModel.LLMPrivacyAssistant).Mode)
}

func pipelineClient(t *testing.T, clients resolver.Resolver, m sharedModel.UserLLMModel, all bool) *llm.ObservedLLM {
	t.Helper()
	m.ShownAll = all
	client, err := clients.ResolveLLM(m)
	require.NoError(t, err)
	return client
}

func ctx2(ctx context.Context, purpose sharedModel.LLMUsagePurpose) context.Context {
	return llmusage.WithPurpose(ctx, purpose)
}

func first[A, B any](a A, _ B) A  { return a }
func second[A, B any](_ A, b B) B { return b }

// Both decision routes must be safe down to the serialized provider request.
// The local model gets reversible aliases. The cloud model gets only blanks.
func TestDecisionProviderNeverReceivesCodesOrRawAccountChoices(t *testing.T) {
	for _, local := range []bool{false, true} {
		name := "cloud"
		if local {
			name = "local"
		}
		t.Run(name, func(t *testing.T) {
			p := newProvider(t, readReply)
			chat, decision := models(p)
			if local {
				decision.Provider, decision.BaseURL = sharedModel.LLMProviderOllama, p.URL
				chat.Slug = "home"
			}
			steps, _ := cloudPipeline(t, chat, decision)
			budget := uuid.New()
			ctx := utils.WithBudgetID(context.Background(), budget)
			msg := ports.Message{Body: "Rs. 500 debited from account 376482015834 on 21/12/26.\n" +
				"OTP for Rs. 500 to be paid is 482913.\nUse this OTP to verify your account 7391."}
			check, err := steps.Check(ctx, budget)
			require.NoError(t, err)
			_, err = check.Check(ctx2(ctx, sharedModel.LLMPurposePipelineCheck), msg)
			require.NoError(t, err)
			extract, err := steps.Extract(ctx, budget)
			require.NoError(t, err)
			_, err = extract.Extract(ctx2(ctx, sharedModel.LLMPurposePipelineExtract), msg)
			require.NoError(t, err)
			verify, err := steps.Verify(ctx, budget)
			require.NoError(t, err)
			got, err := verify.Verify(ctx2(ctx, sharedModel.LLMPurposePipelineVerify), msg, ports.ExtractedEntities{
				Amount: -500, Timestamp: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC),
			})
			require.NoError(t, err)
			require.True(t, got.Valid)

			p.mu.Lock()
			defer p.mu.Unlock()
			require.Len(t, p.bodies, 3)
			for _, body := range p.bodies {
				for _, secret := range []string{"376482015834", "482913", "7391"} {
					require.NotContains(t, body, secret)
				}
				require.Contains(t, body, "500")
			}
			var sent sharedModel.DecisionRequest
			require.NoError(t, json.Unmarshal([]byte(p.bodies[2]), &sent))
			if local {
				require.Contains(t, sent.State.Query, "[account 1 ending 5834]")
				require.Contains(t, sent.Questions["ref"].Criteria, "[account 1 ending 5834]")
			} else {
				require.NotContains(t, sent.State.Query, "5834")
				require.NotContains(t, sent.Questions, "ref")
			}
		})
	}
}
