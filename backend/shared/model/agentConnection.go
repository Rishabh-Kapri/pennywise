package model

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"time"

	"github.com/google/uuid"
)

// AgentAccess is what a connected agent may do.
type AgentAccess string

const AgentAccessRead AgentAccess = "read"

// AgentPrivacy is what a connected agent gets to see.
type AgentPrivacy string

const (
	// AgentPrivacyExact shows names as they are, but never account numbers,
	// phone numbers or payment addresses in them.
	AgentPrivacyExact AgentPrivacy = "exact"
	// AgentPrivacyRedacted shows shops, and calls people and anything else it
	// isn't sure of "Payee 3f9a2c".
	AgentPrivacyRedacted AgentPrivacy = "redacted"
	// AgentPrivacyTotals is redacted without single transactions or accounts.
	AgentPrivacyTotals AgentPrivacy = "totals"
)

func (p AgentPrivacy) Valid() bool {
	return p == AgentPrivacyExact || p == AgentPrivacyRedacted || p == AgentPrivacyTotals
}

// AgentConnection lets one outside agent use one budget through /api/mcp.
type AgentConnection struct {
	ID         uuid.UUID    `json:"id"`
	BudgetID   uuid.UUID    `json:"budgetId"`
	UserID     uuid.UUID    `json:"-"`
	Name       string       `json:"name"`
	KeyHash    string       `json:"-"`
	KeyHint    string       `json:"keyHint"`
	Access     AgentAccess  `json:"access"`
	Privacy    AgentPrivacy `json:"privacy"`
	CreatedAt  time.Time    `json:"createdAt"`
	LastUsedAt *time.Time   `json:"lastUsedAt,omitempty"`
}

// agentKeyPrefix sets these keys apart from API keys (pwk_v1_), which the REST
// API takes and the agent endpoint doesn't.
const (
	agentKeyPrefix = "pwa_v1_"
	agentKeyBytes  = 32
)

// NewAgentKey makes the secret an agent connects with.
func NewAgentKey() (string, error) {
	secret := make([]byte, agentKeyBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", err
	}
	return agentKeyPrefix + base64.RawURLEncoding.EncodeToString(secret), nil
}

// ValidAgentKey reports whether key has an agent key's form.
func ValidAgentKey(key string) bool {
	secret, ok := strings.CutPrefix(key, agentKeyPrefix)
	if !ok {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(secret)
	return err == nil && len(raw) == agentKeyBytes
}
