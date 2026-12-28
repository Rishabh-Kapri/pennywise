package llmAdapter

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/billread"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/categorymatch"
	cipherModel "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/model"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/refundread"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	sharedUtils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// Config is what one adapter runs with.
type Config struct {
	Client     *llm.ObservedLLM
	Provider   string
	Model      string
	MaxTokens  int // 0 leaves it to the provider
	Categories repository.CategoryRepository
	// History lets Predict see what similar payments to people were for. Nil
	// leaves it out.
	History PastPayments
	// Merchants lets Predict see where payments to the same merchant went. Nil
	// leaves it out.
	Merchants PastChoices
	// CallTimeout bounds each model call (CIPHER_LLM_CALL_TIMEOUT).
	CallTimeout time.Duration
}

type adapter struct {
	cfg Config
}

type LLM interface {
	ports.CheckTransaction
	ports.ExtractTxn
	ports.PredictTxn
	ports.StatementImport
}

func NewLLMAdapter(cfg Config) LLM {
	return &adapter{cfg: cfg}
}

// ask sends one system + user message pair and returns the reply's text.
// tune changes the request a call sends, beyond the adapter's defaults.
func (a *adapter) ask(
	ctx context.Context,
	failCode errs.Code,
	system, user string,
	tune ...func(*sharedModel.ChatRequest),
) (string, *ports.Usage, error) {
	ctx, cancel := context.WithTimeout(ctx, a.cfg.CallTimeout)
	defer cancel()

	req := sharedModel.ChatRequest{
		Model:     a.cfg.Model,
		MaxTokens: a.cfg.MaxTokens,
		Format:    "json",
		Messages: []sharedModel.AgentMessage{
			{Role: sharedModel.RoleSystem, Content: []sharedModel.ContentBlock{{Type: "text", Text: system}}},
			{Role: sharedModel.RoleUser, Content: []sharedModel.ContentBlock{{Type: "text", Text: user}}},
		},
	}
	for _, t := range tune {
		t(&req)
	}
	res, err := a.cfg.Client.Chat(ctx, req, nil)
	if err != nil {
		return "", nil, err
	}
	text, err := replyText(res, a.cfg.Model, failCode)
	if err != nil {
		return "", nil, err
	}

	var usage *ports.Usage
	if res.Usage.Available {
		usage = &ports.Usage{
			Provider:         a.cfg.Provider,
			Model:            a.cfg.Model,
			InputTokens:      res.Usage.InputTokens,
			OutputTokens:     res.Usage.OutputTokens,
			CacheReadTokens:  &res.Usage.CacheReadTokens,
			CacheWriteTokens: &res.Usage.CacheWriteTokens,
			Cost:             res.Usage.Cost,
		}
	}
	return text, usage, nil
}

// replyText returns the reply's text. A cut-off reply is reported as that, not
// as broken JSON: reasoning models spend the same token budget before answering.
func replyText(res *sharedModel.ChatResponse, model string, failCode errs.Code) (string, error) {
	if res.StopReason == sharedModel.StopReasonMaxTokens {
		return "", errs.New(failCode, "%s reached its token limit before finishing", model)
	}
	for _, block := range res.Message.Content {
		if strings.TrimSpace(block.Text) != "" {
			return block.Text, nil
		}
	}
	return "", errs.New(failCode, "empty response from %s", model)
}

// Check implements [ports.CheckTransaction]
func (a *adapter) Check(ctx context.Context, msg ports.Message) (ports.TxnVerdict, error) {
	text, usage, err := a.ask(ctx, errs.CodeMessageCheckFailed, checkTransactionPrompt, msg.Text())
	if err != nil {
		return ports.TxnVerdict{}, err
	}
	res, err := sharedUtils.UnmarshalResponse[ports.TxnVerdict]([]byte(text))
	if err != nil {
		return ports.TxnVerdict{}, err
	}
	res.Usage = usage
	return res, nil
}

// extraction is the JSON ExtractionPrompt asks for.
type extraction struct {
	Account     string   `json:"account"`
	AccountCard string   `json:"account_card"` // some models use the older name
	Merchant    string   `json:"merchant"`
	Currency    string   `json:"currency"`
	Amount      flexible `json:"amount"`
	Date        string   `json:"date"`
	Time        string   `json:"time"`
}

// flexible is a number that models sometimes send as a string ("13.04").
type flexible float64

func (f *flexible) UnmarshalJSON(data []byte) error {
	text := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if text == "" || text == "null" {
		*f = 0
		return nil
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", ""), 64)
	if err != nil {
		return err
	}
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("not a finite number: %q", text)
	}
	*f = flexible(value)
	return nil
}

var extractionDateLayouts = []string{
	"2006-01-02",
	"02-01-2006",
	"02-01-06",
	"02/01/2006",
	"2 Jan, 2006",
	"2 Jan 2006",
	"2-Jan-2006",
}

// parseTimestamp reads the date and time the model extracted. A blank date is
// a zero time. The bank's timezone isn't known, so the clock reading is stored
// as UTC, which keeps the calendar date as written.
func parseTimestamp(date, clock string) (time.Time, error) {
	date, clock = strings.TrimSpace(date), strings.TrimSpace(clock)
	if date == "" {
		return time.Time{}, nil
	}
	for _, layout := range extractionDateLayouts {
		day, err := time.Parse(layout, date)
		if err != nil {
			continue
		}
		if at, err := time.Parse("15:04:05", clock); err == nil {
			return day.Add(time.Duration(at.Hour())*time.Hour +
				time.Duration(at.Minute())*time.Minute +
				time.Duration(at.Second())*time.Second), nil
		}
		return day, nil
	}
	return time.Time{}, fmt.Errorf("unrecognised date %q", date)
}

func toEntities(e extraction) (ports.ExtractedEntities, error) {
	timestamp, err := parseTimestamp(e.Date, e.Time)
	if err != nil {
		return ports.ExtractedEntities{}, errs.Wrap(errs.CodeMessageExtractFailed, "reading the extracted date", err)
	}
	account := e.Account
	if account == "" {
		account = e.AccountCard
	}
	return ports.ExtractedEntities{
		Account:   account,
		Merchant:  e.Merchant,
		Currency:  e.Currency,
		Amount:    float64(e.Amount),
		Timestamp: timestamp,
	}, nil
}

// Extract implements [ports.ExtractTxn].
func (a *adapter) Extract(ctx context.Context, msg ports.Message) (ports.ExtractedEntities, error) {
	text, usage, err := a.ask(ctx, errs.CodeMessageExtractFailed, extractionPrompt, msg.Text())
	if err != nil {
		return ports.ExtractedEntities{}, err
	}
	parsed, err := sharedUtils.UnmarshalResponse[extraction]([]byte(text))
	if err != nil {
		return ports.ExtractedEntities{}, err
	}
	entities, err := toEntities(parsed)
	if err != nil {
		return ports.ExtractedEntities{}, err
	}
	entities.Usage = usage
	return entities, nil
}

// ExtractBill implements [ports.ExtractTxn].
func (a *adapter) ExtractBill(ctx context.Context, msg ports.Message) (sharedModel.BillNotice, error) {
	text, err := a.copyOut(ctx, billread.Prompt, billread.Schema, msg)
	if err != nil {
		return sharedModel.BillNotice{}, err
	}
	return billread.Parse([]byte(text))
}

// ExtractRefund implements [ports.ExtractTxn].
func (a *adapter) ExtractRefund(ctx context.Context, msg ports.Message) (sharedModel.RefundRead, error) {
	text, err := a.copyOut(ctx, refundread.Prompt, refundread.Schema, msg)
	if err != nil {
		return sharedModel.RefundRead{}, err
	}
	return refundread.Parse([]byte(text))
}

// copyOut asks for fields copied from a message, in schema's shape.
func (a *adapter) copyOut(ctx context.Context, prompt string, schema json.RawMessage, msg ports.Message) (string, error) {
	text, _, err := a.ask(ctx, errs.CodeMessageExtractFailed, prompt, msg.Text(),
		func(req *sharedModel.ChatRequest) {
			// A small model skips fields it isn't made to fill in.
			req.Format = schema
			if a.cfg.Provider == string(sharedModel.LLMProviderOllama) {
				req.Temperature = 0.01 // copying, not writing; 0 would mean unset
			}
		})
	return text, err
}

// predictTemperature steadies a local model's category pick. Ollama models
// otherwise run at their own default (1.0 for qwen), so the same message could
// land in a different category on a rerun. Cloud models keep their default:
// some reasoning models reject any other temperature.
const predictTemperature = 0.2

// Predict implements [ports.PredictTxn]. A reply whose category isn't one of
// the budget's is asked once more to pick from the list. When that also fails
// the result has no CategoryName.
func (a *adapter) Predict(
	ctx context.Context,
	msg ports.Message,
	entities ports.ExtractedEntities,
) (ports.PredictionResult, error) {
	log := logger.Logger(ctx)
	budgetID, err := sharedUtils.BudgetIDFromContext(ctx)
	if err != nil {
		return ports.PredictionResult{}, err
	}
	all, err := a.cfg.Categories.GetAllSimplified(ctx, budgetID)
	if err != nil {
		return ports.PredictionResult{}, err
	}
	// Uncategorized is no answer, so it isn't offered: a model unsure of the
	// category would take it every time.
	categories := make([]sharedModel.CategorySimplified, 0, len(all))
	for _, c := range all {
		if !sharedModel.IsUncategorized(c.Name) {
			categories = append(categories, c)
		}
	}
	system := strings.ReplaceAll(predictionPrompt, "{categories}", categorymatch.PromptList(categories))
	user := fmt.Sprintf("Merchant: %s\nAmount: %.2f\nAccount: %s\n\n%s",
		entities.Merchant, entities.Amount, entities.Account, msg.Text())
	choices := a.loadChoices(ctx, budgetID, categories, entities)
	var history paymentHistory
	if len(choices) == 0 {
		// Other people's payments say less than this merchant's own.
		history = a.loadHistory(ctx, budgetID, categories, entities)
	}
	user += choices.prompt() + history.prompt()

	var tune []func(*sharedModel.ChatRequest)
	if a.cfg.Provider == string(sharedModel.LLMProviderOllama) {
		tune = append(tune, func(r *sharedModel.ChatRequest) { r.Temperature = predictTemperature })
	}

	text, usage, err := a.ask(ctx, errs.CodeMessagePredictFailed, system, user, tune...)
	if err != nil {
		return ports.PredictionResult{}, err
	}
	parsed, err := sharedUtils.UnmarshalResponse[cipherModel.LLMPrediction]([]byte(text))
	if err != nil {
		return ports.PredictionResult{}, err
	}
	match, ok, err := a.matchCategory(ctx, budgetID, categories, parsed.SuggestedTag)
	if err != nil {
		return ports.PredictionResult{}, err
	}

	if !ok {
		log.Info("predicted category isn't the budget's, asking again",
			"suggested", parsed.SuggestedTag, "model", a.cfg.Model)
		retry := append(slices.Clone(tune), func(r *sharedModel.ChatRequest) {
			r.Messages = append(r.Messages,
				sharedModel.AgentMessage{
					Role:    sharedModel.RoleAssistant,
					Content: []sharedModel.ContentBlock{{Type: "text", Text: text}},
				},
				sharedModel.AgentMessage{
					Role:    sharedModel.RoleUser,
					Content: []sharedModel.ContentBlock{{Type: "text", Text: retryReason(parsed.SuggestedTag) + " " + predictionRetryPrompt}},
				},
			)
		})
		againText, againUsage, err := a.ask(ctx, errs.CodeMessagePredictFailed, system, user, retry...)
		if err != nil {
			return ports.PredictionResult{}, err
		}
		again, err := sharedUtils.UnmarshalResponse[cipherModel.LLMPrediction]([]byte(againText))
		if err != nil {
			return ports.PredictionResult{}, err
		}
		match, ok, err = a.matchCategory(ctx, budgetID, categories, again.SuggestedTag)
		if err != nil {
			return ports.PredictionResult{}, err
		}
		if ok {
			parsed, usage = again, againUsage
		} else {
			log.Warn("no budget category matches the prediction",
				"suggested", parsed.SuggestedTag, "again", again.SuggestedTag, "model", a.cfg.Model)
		}
	}
	result := toPrediction(parsed, match.Name, entities.Merchant, a.cfg.Model, usage)
	if match.ID != uuid.Nil {
		result.CategoryID = &match.ID
	}
	return choices.apply(history.apply(result, parsed.BusinessType)), nil
}

// matchCategory resolves the model's category to the budget's. Uncategorized
// counts as no match, also when the trigram search lands on it.
func (a *adapter) matchCategory(
	ctx context.Context,
	budgetID uuid.UUID,
	categories []sharedModel.CategorySimplified,
	suggested string,
) (categorymatch.Result, bool, error) {
	match, ok, err := categorymatch.Match(ctx, a.cfg.Categories, budgetID, categories, suggested)
	if err != nil || !ok || sharedModel.IsUncategorized(match.Name) {
		return categorymatch.Result{}, false, err
	}
	return match, true, nil
}

// retryReason says what was wrong with the category the model gave.
func retryReason(suggested string) string {
	if strings.TrimSpace(suggested) == "" {
		return "You left suggestedTag empty."
	}
	return fmt.Sprintf("%q is not a category name from the CATEGORIES list.", suggested)
}

// toPrediction is the step's answer from the model's reply. The category is
// what it matched in the budget; the model's own merchant name wins over the
// extracted one.
func toPrediction(
	parsed cipherModel.LLMPrediction,
	category, extractedMerchant, model string,
	usage *ports.Usage,
) ports.PredictionResult {
	payee := parsed.MerchantName
	if payee == "" {
		payee = extractedMerchant
	}
	result := ports.PredictionResult{
		PayeeName:    payee,
		CategoryName: category,
		Confidence:   float64(parsed.Confidence) / 100,
		Reasoning:    strings.TrimSpace(parsed.Reasoning),
		Model:        model,
	}
	if parsed.PayeeConfidence != nil {
		result.PayeeConfidence = new(float64(*parsed.PayeeConfidence) / 100)
	}
	if usage != nil && usage.Model != "" {
		result.Model = usage.Model
	}
	return result
}
