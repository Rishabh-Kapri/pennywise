package privacy

import (
	"context"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// ErrNotAllowed is what a call gets when the owner keeps this model away from
// the task. The next model in line, if there is one, takes over.
var ErrNotAllowed = errs.New(errs.CodeAIModelNotAllowed,
	"this model's privacy settings don't allow it to do this; change them in Settings → AI")

// totalsTools are the tools whose results are totals or no money at all. A
// model that may not see single transactions gets only these.
var totalsTools = []string{
	"get_today", "find", "summarize_money", "get_budget", "get_net_worth", "update_working_memory",
	// Older chats have answers from these; no model is offered them now.
	"get_budget_info", "get_spending_summary",
}

// PurchasesTool is the tool that returns what was read off receipts.
const PurchasesTool = "find_purchases"

const (
	withheldRows      = "Withheld: the user's privacy settings for this model don't allow single transactions or free-form queries. Use totals, or say this needs a model with more access."
	withheldPurchases = "Withheld: this model isn't allowed to see receipts. Tell the user they can allow it in Settings → AI, or use a model on their own server."
	withheldNotes     = "Withheld: the user's privacy settings leave out transaction notes. Query again without the note column, naming each column you need."

	aggregatesNote = "\n\n## Privacy setting\nThe user lets you see totals only. You can't look up single transactions, balances or amounts from earlier answers; fetch totals again when you need them. If a question needs more, say their privacy setting for this model prevents it and that they can change it in Settings → AI."
	noAmountsNote  = "\n\n## Privacy setting\nThe user doesn't let you see any amounts. They appear as " + hiddenAmount + ". You can still use names, dates, counts and the order of results. Never guess an amount. If a question needs one, say their privacy setting for this model prevents it and that they can change it in Settings → AI."
)

var (
	noteWordRe   = regexp.MustCompile(`(?i)\bnotes?\b`)
	noteFieldRe  = regexp.MustCompile(`"note"\s*:\s*"(?:[^"\\]|\\.)*"\s*,?|\\"note\\"\s*:\s*\\"(?:[^"\\]|\\\\.|\\[^"])*?\\"\s*,?`)
	rowSourceRe  = regexp.MustCompile(`(?i)\b(?:from|join)\s+(?:public\.)?(transactions|transaction_lines|monthly_budgets|categories)(?:\s+(?:as\s+)?([a-z_][a-z0-9_]*))?`)
	columnNameRe = regexp.MustCompile(`(?i)\bas\s+"?\w+"?`)
	sqlWords     = []string{"where", "join", "left", "right", "inner", "outer", "full", "cross", "on", "group", "order", "limit", "union", "having", "using", "natural"}
	// countKeys are the numbers in tool results that aren't money.
	countKeys = []string{"transactionCount", "transactions", "more_matches", "count", "limit", "month", "year"}
)

// Session filters one call: it knows the model's rule and the aliases given so
// far. Safe for concurrent use.
type Session struct {
	mu      sync.Mutex
	rule    model.LLMPrivacyRule
	task    model.LLMPrivacyTask
	purpose model.LLMUsagePurpose
	names   *aliases
	redacts bool // see ForModel
	refused bool
	// purchases: the model may see what was read off receipts.
	purchases bool
}

// NewSession starts filtering calls made for purpose by a model with these
// rules.
func NewSession(rules model.LLMPrivacy, purpose model.LLMUsagePurpose) *Session {
	task := purpose.PrivacyTask()
	return &Session{rule: rules.Rule(task), task: task, purpose: purpose, names: newAliases()}
}

// Purpose is what the call is for.
func (s *Session) Purpose() model.LLMUsagePurpose { return s.purpose }

// Purchases reports whether the model may see what was read off receipts.
func (s *Session) Purchases() bool { return s.purchases }

// Strict is the session to trace with when the model isn't known: no amounts.
func Strict() *Session {
	return NewSession(
		model.LLMPrivacy{model.LLMPrivacyAssistant: {Mode: model.LLMPrivacyNoAmounts}},
		model.LLMPurposeAgentTurn,
	)
}

func (s *Session) limited() bool {
	return s.rule.Mode != model.LLMPrivacyExact && s.rule.Mode != model.LLMPrivacyRedacted
}

// Allowed fails when the owner keeps the model away from this task. Testing a
// model sends nothing of the user's, so it always works.
func (s *Session) Allowed() error {
	if s.refused && s.purpose != model.LLMPurposeModelTest {
		return ErrNotRebuilt
	}
	if s.rule.Mode == model.LLMPrivacyOff && s.purpose != model.LLMPurposeModelTest {
		return ErrNotAllowed
	}
	return nil
}

// Identifiers masks identifiers and credentials only.
func (s *Session) Identifiers(text string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.names.identifiers(text)
}

// Text filters free text: identifiers always, and amounts when the rule holds
// them back.
func (s *Session) Text(text string) string {
	if !s.rule.Notes {
		text = noteFieldRe.ReplaceAllString(text, "")
	}
	text = s.Identifiers(text)
	if s.limited() {
		text = amounts(text)
	}
	return text
}

// userText filters what the user wrote. A model limited to totals still gets
// the amounts in the question, since the user chose to ask it.
func (s *Session) userText(text string) string {
	if s.rule.Mode == model.LLMPrivacyAggregates && s.purpose == model.LLMPurposeAgentTurn {
		return s.Identifiers(text)
	}
	return s.Text(text)
}

// Restore turns aliases in an answer back into the real values.
func (s *Session) Restore(text string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.names.restore(text)
}

// Request returns a copy of req with everything the model may not see masked.
func (s *Session) Request(req model.ChatRequest) (model.ChatRequest, error) {
	if err := s.Allowed(); err != nil {
		return req, err
	}
	calls := map[string]model.ToolCall{}
	messages := make([]model.AgentMessage, len(req.Messages))
	for i, message := range req.Messages {
		message.Content = slices.Clone(message.Content)
		for j, block := range message.Content {
			switch {
			case block.Cacheable: // fixed prompt text
			case message.Role == model.RoleUser:
				message.Content[j].Text = s.userText(block.Text)
			default:
				message.Content[j].Text = s.Text(block.Text)
			}
		}
		message.Reasoning = s.Text(message.Reasoning)
		message.ToolCalls = slices.Clone(message.ToolCalls)
		for j, call := range message.ToolCalls {
			calls[call.ID] = call
			message.ToolCalls[j] = s.ToolCall(call)
		}
		if message.ToolResult != nil {
			result := s.ToolResult(calls[message.ToolResult.ToolCallId], *message.ToolResult)
			message.ToolResult = &result
		}
		messages[i] = message
	}
	req.Messages = messages
	req.NoRetention = s.task != model.LLMPrivacyAssistant

	if s.limited() && len(req.Tools) > 0 {
		req.Tools = slices.DeleteFunc(slices.Clone(req.Tools), func(tool model.ToolDefiniton) bool {
			return !slices.Contains(totalsTools, tool.Name)
		})
		note := aggregatesNote
		if s.rule.Mode == model.LLMPrivacyNoAmounts {
			note = noAmountsNote
		}
		for i, message := range req.Messages {
			if message.Role == model.RoleSystem {
				req.Messages[i].Content = append(message.Content, model.ContentBlock{Type: "text", Text: note})
				break
			}
		}
	}
	return req, nil
}

// ToolCall filters a tool call's arguments.
func (s *Session) ToolCall(call model.ToolCall) model.ToolCall {
	if len(call.Arguments) == 0 {
		return call
	}
	masked := s.jsonText(string(call.Arguments), false)
	if json.Valid([]byte(masked)) {
		call.Arguments = json.RawMessage(masked)
	} else {
		call.Arguments = json.RawMessage(`{}`)
	}
	return call
}

// ToolResult filters what a tool returned. call is the request it answers,
// which says whether a query read the notes.
func (s *Session) ToolResult(call model.ToolCall, result model.ToolResult) model.ToolResult {
	name := result.Name
	if name == "" {
		name = call.Name
	}
	withheld := ""
	switch {
	case s.limited() && !slices.Contains(totalsTools, name):
		withheld = withheldRows
	case name == PurchasesTool && !s.purchases:
		withheld = withheldPurchases
	// No model is offered this tool now; older chats still hold its results.
	case name == "execute_sql" && !s.rule.Notes && !result.IsError && readsNotes(call.Arguments):
		withheld = withheldNotes
	}
	if withheld != "" {
		result.Content = []model.ContentBlock{{Type: "text", Text: withheld}}
		return result
	}
	result.Content = slices.Clone(result.Content)
	for i, block := range result.Content {
		// A total from an earlier answer is a total still, so aggregates keeps it.
		result.Content[i].Text = s.jsonText(block.Text, s.rule.Mode == model.LLMPrivacyNoAmounts)
	}
	return result
}

// jsonText filters a JSON document value by value, so it stays valid JSON.
// Anything else is filtered as text.
func (s *Session) jsonText(text string, hideNumbers bool) string {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil || decoder.More() {
		if hideNumbers {
			return s.Text(text)
		}
		return s.Identifiers(text)
	}
	out, err := json.Marshal(s.value("", value, hideNumbers))
	if err != nil {
		return "{}"
	}
	return string(out)
}

func (s *Session) value(key string, value any, hideNumbers bool) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			// A summary's own note explains it; a row's note is the user's.
			if (k == "note" && key != "" || k == "notes") && !s.rule.Notes {
				continue
			}
			out[k] = s.value(k, item, hideNumbers)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			if key == "" {
				key = "rows"
			}
			out[i] = s.value(key, item, hideNumbers)
		}
		return out
	case string:
		text := s.Identifiers(v)
		if hideNumbers {
			text = amounts(text)
		}
		return text
	case json.Number:
		if hideNumbers && !slices.Contains(countKeys, key) {
			return hiddenAmount
		}
		if masked := s.Identifiers(v.String()); masked != v.String() && !strings.ContainsAny(v.String(), ".-") {
			return masked
		}
	}
	return value
}

// readsNotes reports a query that names the note column or takes a whole row,
// which carries the note with it.
func readsNotes(arguments json.RawMessage) bool {
	var args struct {
		Query string `json:"query"`
	}
	if json.Unmarshal(arguments, &args) != nil {
		return false
	}
	if noteWordRe.MatchString(args.Query) {
		return true
	}
	rest := columnNameRe.ReplaceAllString(rowSourceRe.ReplaceAllString(args.Query, " "), " ")
	for _, m := range rowSourceRe.FindAllStringSubmatch(args.Query, -1) {
		alias := strings.ToLower(m[2])
		if alias == "" || slices.Contains(sqlWords, alias) {
			alias = m[1]
		}
		whole := regexp.MustCompile(`(?i)(?:^|[^.\w'])` + regexp.QuoteMeta(alias) + `\b(?:\s*[^.\s]|\s*$)`)
		if whole.MatchString(rest) {
			return true
		}
	}
	return false
}

// Response turns aliases in a complete answer back.
func (s *Session) Response(res *model.ChatResponse) *model.ChatResponse {
	if res == nil {
		return nil
	}
	out := *res
	out.Reasoning = s.Restore(res.Reasoning)
	out.Message.Content = slices.Clone(res.Message.Content)
	for i := range out.Message.Content {
		out.Message.Content[i].Text = s.Restore(out.Message.Content[i].Text)
	}
	out.Message.ToolCalls = slices.Clone(res.Message.ToolCalls)
	for i := range out.Message.ToolCalls {
		out.Message.ToolCalls[i].Arguments = json.RawMessage(s.Restore(string(out.Message.ToolCalls[i].Arguments)))
	}
	return &out
}

// Stream turns aliases back in a streamed answer. An alias can arrive split
// over chunks, so the end of a chunk that could be starting one waits for the
// next.
func (s *Session) Stream(ctx context.Context, in <-chan model.StreamChunk) <-chan model.StreamChunk {
	out := make(chan model.StreamChunk)
	go func() {
		defer close(out)
		type part struct {
			kind  model.ChunkEvent
			index int
		}
		waiting := map[part]model.StreamChunk{}
		order := []part{}
		send := func(chunk model.StreamChunk) bool {
			select {
			case out <- chunk:
				return true
			case <-ctx.Done():
				return false
			}
		}
		textOf := func(chunk *model.StreamChunk) *string {
			switch chunk.Type {
			case model.ChunkEventText, model.ChunkEventReasoning:
				return &chunk.Text
			case model.ChunkEventToolCallDelta:
				return &chunk.ToolArgsDelta
			}
			return nil
		}
		flush := func(except part) bool {
			for _, id := range order {
				chunk, ok := waiting[id]
				if !ok || id == except {
					continue
				}
				delete(waiting, id)
				if !send(chunk) {
					return false
				}
			}
			return true
		}
		// The provider's goroutine must be able to finish once nobody reads.
		defer func() {
			for range in {
			}
		}()
		for chunk := range in {
			id := part{chunk.Type, chunk.OutputIndex}
			if textOf(&chunk) == nil {
				if !flush(part{}) || !send(chunk) {
					return
				}
				continue
			}
			if !flush(id) {
				return
			}
			text := textOf(&chunk)
			if before, ok := waiting[id]; ok {
				*text = *textOf(&before) + *text
				delete(waiting, id)
			}
			s.mu.Lock()
			hold := s.names.held(*text)
			ready := s.names.restore((*text)[:len(*text)-hold])
			s.mu.Unlock()
			if hold > 0 {
				rest := chunk
				*textOf(&rest) = (*text)[len(*text)-hold:]
				waiting[id] = rest
				if !slices.Contains(order, id) {
					order = append(order, id)
				}
			}
			if ready == "" && hold > 0 {
				continue
			}
			*text = ready
			if !send(chunk) {
				return
			}
		}
		flush(part{})
	}()
	return out
}

// Decision returns a copy of req with identifiers masked, answers and all. A
// choice the query hides for good (a one-time code) is left out.
func (s *Session) Decision(req model.DecisionRequest) (model.DecisionRequest, error) {
	if err := s.Allowed(); err != nil {
		return req, err
	}
	query := req.State.Query
	req.State.Query = s.Text(query)
	questions := make(map[string]model.Intent, len(req.Questions))
	for name, question := range req.Questions {
		criteria := make(map[string]*string, len(question.Criteria))
		for _, choice := range slices.Sorted(maps.Keys(question.Criteria)) {
			meaning := question.Criteria[choice]
			s.mu.Lock()
			label, ok := s.names.choice(choice, query, req.State.Query)
			s.mu.Unlock()
			// Two values must not share a label, or the answer is a guess.
			if _, taken := criteria[label]; !ok || taken {
				continue
			}
			if meaning != nil {
				masked := s.Identifiers(*meaning)
				meaning = &masked
			}
			criteria[label] = meaning
		}
		if len(criteria) < 2 && len(question.Criteria) > 1 {
			continue // nothing left to choose between
		}
		question.Criteria = criteria
		questions[name] = question
	}
	req.Questions = questions
	return req, nil
}

// DecisionAnswer turns aliases in the chosen answers back.
func (s *Session) DecisionAnswer(res *model.DecisionResponse) *model.DecisionResponse {
	if res == nil {
		return nil
	}
	out := *res
	out.Answers = make(map[string]model.Answer, len(res.Answers))
	for name, answer := range res.Answers {
		if answer.Choice != nil {
			choice := s.Restore(*answer.Choice)
			answer.Choice = &choice
		}
		if len(answer.Probabilities) > 0 {
			probabilities := make(map[string]float64, len(answer.Probabilities))
			for choice, p := range answer.Probabilities {
				probabilities[s.Restore(choice)] = p
			}
			answer.Probabilities = probabilities
		}
		out.Answers[name] = answer
	}
	return &out
}
