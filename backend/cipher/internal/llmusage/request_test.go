package llmusage

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/privacy"
)

// sent is what reached the provider.
type sentLLM struct {
	fakeLLM
	got sharedModel.ChatRequest
}

func (s *sentLLM) Chat(_ context.Context, req sharedModel.ChatRequest, _ *string) (*sharedModel.ChatResponse, error) {
	s.got = req
	return &sharedModel.ChatResponse{}, nil
}

func TestMessageStepsKeepWhatWentOut(t *testing.T) {
	tel, err := otelSDK.NewTelemetry(context.Background(), otelSDK.Config{ServiceName: "test", OtelSdkDisabled: true})
	require.NoError(t, err)
	recorder, provider := &fakeRecorder{}, &sentLLM{}
	client := llm.NewObservedLLM(WrapLLM(provider, Key{Provider: "ollama"}, recorder), tel, "local").
		WithPrivacy(func(ctx context.Context) *privacy.Session { return privacy.NewSession(nil, PurposeFrom(ctx, "")) })
	ask := func(ctx context.Context) *sharedModel.LLMRequest {
		recorder.rows = nil
		_, err := client.Chat(ctx, sharedModel.ChatRequest{Messages: llm.Prompt("Read this.", "Rs. 640 spent from a/c 50100123456789")}, nil)
		require.NoError(t, err)
		return recorder.only(t).Request
	}
	inRun := WithAgentRun(context.Background(), uuid.New())

	kept := ask(WithPurpose(inRun, sharedModel.LLMPurposePipelineExtract))
	require.Equal(t, sharedModel.LLMPrivacyExact, kept.Filter)
	require.Equal(t, sharedModel.LLMRequestInstructions, kept.Parts[0].Role)
	require.Equal(t, sharedModel.LLMRequestMessage, kept.Parts[1].Role)
	require.NotContains(t, kept.Parts[1].Text, "50100123456789")
	require.Equal(t, provider.got.Messages[1].Content[0].Text, kept.Parts[1].Text, "exactly what the provider got")

	for _, purpose := range []sharedModel.LLMUsagePurpose{
		sharedModel.LLMPurposeAgentTurn, sharedModel.LLMPurposeReceiptRead, sharedModel.LLMPurposeStatementExtract, sharedModel.LLMPurposeDecision,
	} {
		require.Nil(t, ask(WithPurpose(inRun, purpose)), purpose)
	}
	require.Nil(t, ask(WithPurpose(context.Background(), sharedModel.LLMPurposePipelineExtract)), "no job to show it on")
}

func TestKeptRequestFitsTheDatabase(t *testing.T) {
	ctx := privacy.NewSession(nil, "").WithFilter(WithAgentRun(context.Background(), uuid.New()))
	kept := keptRequest(ctx, sharedModel.LLMPurposePipelineCheck, func() []sharedModel.LLMRequestPart {
		return []sharedModel.LLMRequestPart{{Text: "a\x00b"}, {Text: strings.Repeat("₹", partLimit+5)}}
	})
	require.Equal(t, "ab", kept.Parts[0].Text)
	require.Contains(t, kept.Parts[1].Text, "cut here")
}
