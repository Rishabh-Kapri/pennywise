package model

// ExtractedEmailResponse is the structured output from Phase 1 LLM extraction.
type ExtractedEmailResponse struct {
	EmailText   string  `json:"emailText"`
	Summary     string  `json:"summary"`
	Merchant    string  `json:"merchant"`
	Amount      float64 `json:"amount"`
	Date        string  `json:"date"`
	Time        string  `json:"time"`
	AccountCard string  `json:"account_card"`
	Reasoning   string  `json:"reasoning"`
	// When skipped
	Skipped bool `json:"skipped,omitempty"`
}
