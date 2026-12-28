package utils

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

func parseHeaderUUID(value string) *uuid.UUID {
	if value == "" {
		return nil
	}

	parsed, err := uuid.Parse(value)
	if err != nil {
		return nil
	}

	return &parsed
}

// Extracts the relevant headers from the incoming http request
// Converts those headers to an internally consistent struct: [RequestMetadata]
func RequestMetadataFromHeaders(headers http.Header) RequestMetadata {
	metadata := RequestMetadata{
		CorrelationID: headers.Get(HeaderCorrelationID),
		CallerService: headers.Get(HeaderCallerService),
		OriginService: headers.Get(HeaderOriginService),
		BudgetID:      parseHeaderUUID(headers.Get(HeaderBudgetID)),
		UserID:        parseHeaderUUID(headers.Get(HeaderUserID)),
	}

	if metadata.CallerService == "" {
		metadata.CallerService = headers.Get(HeaderServiceName)
	}
	if headers.Get(HeaderInternalService) == "true" || headers.Get(HeaderInternalToken) != "" {
		metadata.InternalRequest = true
	}

	return metadata.normalized()
}

// BuildInternalHeaders returns canonical internal headers plus legacy compatibility headers.
func BuildInternalHeaders(ctx context.Context) map[string][]string {
	metadata := RequestMetadataFromContext(ctx)
	headers := make(map[string][]string)
	callerService := metadata.LocalService
	if callerService == "" {
		callerService = metadata.CallerService
	}
	originService := metadata.OriginService
	if originService == "" && callerService != "" {
		originService = callerService
	}

	// Keep the legacy internal marker until all services adopt the canonical metadata.
	headers[HeaderInternalService] = []string{"true"}

	if metadata.CorrelationID != "" {
		headers[HeaderCorrelationID] = []string{metadata.CorrelationID}
	}
	if callerService != "" {
		headers[HeaderCallerService] = []string{callerService}
		headers[HeaderServiceName] = []string{callerService}
	}
	if originService != "" {
		headers[HeaderOriginService] = []string{originService}
	}

	if metadata.BudgetID != nil {
		headers[HeaderBudgetID] = []string{metadata.BudgetID.String()}
	}
	if metadata.UserID != nil {
		headers[HeaderUserID] = []string{metadata.UserID.String()}
	}
	if token := InternalAuthTokenFromContext(ctx); token != "" {
		headers[HeaderInternalToken] = []string{token}
	}

	return headers
}

// sensitiveLogHeaders lists headers (lowercase) whose values carry
// credentials — provider API keys, internal service tokens, session cookies —
// and must never reach logs.
var sensitiveLogHeaders = map[string]struct{}{
	"authorization":       {},
	"proxy-authorization": {},
	"cookie":              {},
	"set-cookie":          {},
	"x-api-key":           {},
	"api-key":             {},
	"x-goog-api-key":      {},
	"x-internal-token":    {},
}

func SanitizeHeadersForLogging(headers map[string][]string) map[string][]string {
	if headers == nil {
		return nil
	}

	sanitized := make(map[string][]string, len(headers))
	for key, values := range headers {
		copied := append([]string(nil), values...)
		if _, sensitive := sensitiveLogHeaders[strings.ToLower(key)]; sensitive {
			for i := range copied {
				copied[i] = "[REDACTED]"
			}
		}
		sanitized[key] = copied
	}

	return sanitized
}
