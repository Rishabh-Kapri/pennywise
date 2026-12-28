package service

import (
	"context"

	oteltrace "go.opentelemetry.io/otel/trace"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/emailtext"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type ExtractEmailDataRequest struct {
	EmailHtml string `json:"emailHtml"`
}

// EmailExtractor reads the transaction details out of an email.
type EmailExtractor struct {
	Chain  *ModelChain
	Tracer oteltrace.Tracer
}

func (e *EmailExtractor) ExtractEmailData(
	ctx context.Context,
	req ExtractEmailDataRequest,
) (*sharedModel.ExtractedEmailResponse, error) {
	log := logger.Logger(ctx)
	log.Info("ExtractEmailData started")

	ctx, span := e.Tracer.Start(ctx, "ExtractEmailData")
	defer span.End()

	text, err := emailtext.Plain(req.EmailHtml)
	if err != nil {
		return nil, err
	}

	chatRes, err := e.Chain.chat(ctx, "parse:extract", sharedModel.ChatRequest{
		Messages:  llm.Prompt(EmailExtractionPrompt, text),
		MaxTokens: 100000,
		Format:    emailExtractionSchema,
	})
	if err != nil {
		return nil, err
	}
	if len(chatRes.Message.Content) == 0 {
		// The model replies with nothing for some non-transaction emails despite
		// the prompt; treat it as a skip so the batch survives — retrying at
		// temperature 0 would deterministically fail again.
		log.Warn("empty extraction response, treating email as non-transaction")
		return &sharedModel.ExtractedEmailResponse{
			EmailText: text,
			Skipped:   true,
			Reasoning: "extractor returned no content",
		}, nil
	}

	extracted, err := utils.UnmarshalResponse[sharedModel.ExtractedEmailResponse](
		[]byte(chatRes.Message.Content[0].Text),
	)
	if err != nil {
		return nil, err
	}

	extracted.EmailText = text

	log.Info("email extraction done", "skipped", extracted.Skipped)
	return &extracted, nil
}
