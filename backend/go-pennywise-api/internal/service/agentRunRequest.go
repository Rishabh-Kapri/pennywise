package service

import (
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const (
	defaultAgentKey    = "chat"
	defaultTemperature = 0.2
	defaultMaxTokens   = 1024
)

// maxAgentMaxTokens caps what one chat turn may spend on the owner's key.
const maxAgentMaxTokens = 16384

func normalizeAgentKey(agentKey *string) (string, error) {
	value := defaultAgentKey
	if agentKey != nil {
		value = strings.TrimSpace(*agentKey)
	}
	if value == "" {
		value = defaultAgentKey
	}
	if value != defaultAgentKey {
		return "", errs.New(errs.CodeInvalidArgument, "unsupported agent key")
	}
	return value, nil
}

func normalizeAgentModel(req *sharedModel.AgentRunCreateRequest) error {
	req.ModelProvider = trimOptionalString(req.ModelProvider)
	req.ModelName = trimOptionalString(req.ModelName)
	if (req.ModelProvider == nil) != (req.ModelName == nil) {
		return errs.New(errs.CodeInvalidArgument, "modelProvider and modelName must be provided together")
	}
	if req.Temperature != nil && *req.Temperature < 0 {
		return errs.New(errs.CodeInvalidArgument, "temperature must be non-negative")
	}
	if req.MaxTokens != nil && *req.MaxTokens <= 0 {
		return errs.New(errs.CodeInvalidArgument, "maxTokens must be greater than zero")
	}
	if req.MaxTokens != nil && *req.MaxTokens > maxAgentMaxTokens {
		return errs.New(errs.CodeInvalidArgument, "maxTokens must be at most %d", maxAgentMaxTokens)
	}
	if req.Temperature != nil && *req.Temperature > 2 {
		return errs.New(errs.CodeInvalidArgument, "temperature must be at most 2")
	}
	return nil
}

// modelLabel names the run's model for metadata. Both fields are optional:
// without them cipher uses the owner's default chat model.
func modelLabel(req sharedModel.AgentRunCreateRequest) string {
	if req.ModelProvider == nil || req.ModelName == nil {
		return "default"
	}
	return *req.ModelProvider + "/" + *req.ModelName
}

func trimOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
