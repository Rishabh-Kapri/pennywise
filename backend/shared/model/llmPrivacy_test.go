package model

import "testing"

func TestLocal(t *testing.T) {
	for name, tt := range map[string]struct {
		m    UserLLMModel
		want bool
	}{
		"own server":                {UserLLMModel{Provider: LLMProviderOllama, Slug: "qwen3.5:9b", BaseURL: "http://192.0.2.4:11434"}, true},
		"passed on to the cloud":    {UserLLMModel{Provider: LLMProviderOllama, Slug: "big:120b-cloud"}, false},
		"the cloud itself":          {UserLLMModel{Provider: LLMProviderOllama, Slug: "big", BaseURL: "https://ollama.com"}, false},
		"someone else's endpoint":   {UserLLMModel{Provider: LLMProviderOllama, Slug: "jev", BaseURL: "http://192.0.2.4:11434", Endpoint: "https://api.example.com/v1"}, false},
		"own server's own endpoint": {UserLLMModel{Provider: LLMProviderOllama, Slug: "jev", BaseURL: "http://192.0.2.4:11434", Endpoint: "http://192.0.2.4:8000/v1"}, true},
		"openrouter":                {UserLLMModel{Provider: LLMProviderOpenRouter, Slug: "x"}, false},
	} {
		if got := tt.m.Local(); got != tt.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestRedacts(t *testing.T) {
	home := UserLLMModel{Provider: LLMProviderOllama, Slug: "home"}
	away := UserLLMModel{Provider: LLMProviderOpenRouter, Slug: "away"}
	for name, tt := range map[string]struct {
		m       UserLLMModel
		task    LLMPrivacyTask
		saved   LLMPrivacyMode
		mode    LLMPrivacyMode
		redacts bool
	}{
		"cloud by default":       {away, LLMPrivacyMessages, "", LLMPrivacyRedacted, true},
		"cloud, exact saved":     {away, LLMPrivacyMessages, LLMPrivacyExact, LLMPrivacyRedacted, true},
		"cloud, no amounts":      {away, LLMPrivacyCategories, LLMPrivacyNoAmounts, LLMPrivacyNoAmounts, true},
		"cloud, off":             {away, LLMPrivacyCategories, LLMPrivacyOff, LLMPrivacyOff, true},
		"cloud, statements":      {away, LLMPrivacyStatements, LLMPrivacyExact, LLMPrivacyOff, false},
		"cloud, the chat":        {away, LLMPrivacyAssistant, "", LLMPrivacyExact, false},
		"own server by default":  {home, LLMPrivacyMessages, "", LLMPrivacyExact, false},
		"own server, redacted":   {home, LLMPrivacyMessages, LLMPrivacyRedacted, LLMPrivacyRedacted, true},
		"own server, other task": {home, LLMPrivacyCategories, "", LLMPrivacyExact, false},
		"own server, no amounts": {home, LLMPrivacyCategories, LLMPrivacyNoAmounts, LLMPrivacyNoAmounts, false},
	} {
		if tt.saved != "" {
			tt.m.Privacy = LLMPrivacy{tt.task: {Mode: tt.saved}}
		}
		if got := tt.m.PrivacyRule(tt.task).Mode; got != tt.mode {
			t.Errorf("%s: mode %s", name, got)
		}
		if got := tt.m.Redacts(tt.task); got != tt.redacts {
			t.Errorf("%s: redacts %v", name, got)
		}
	}
}

func TestNotesGoToTheOwnersServerUnlessTurnedOff(t *testing.T) {
	home, away := UserLLMModel{Provider: LLMProviderOllama, Slug: "home"}, UserLLMModel{Provider: LLMProviderOpenRouter, Slug: "away"}
	if !home.PrivacyRule(LLMPrivacyAssistant).Notes || away.PrivacyRule(LLMPrivacyAssistant).Notes || home.PrivacyRule(LLMPrivacyMessages).Notes {
		t.Error("wrong default for notes")
	}
	home.Privacy = LLMPrivacy{LLMPrivacyAssistant: {Mode: LLMPrivacyExact}}
	if home.PrivacyRule(LLMPrivacyAssistant).Notes {
		t.Error("notes were turned off for this model")
	}
}
