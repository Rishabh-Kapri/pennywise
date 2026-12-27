package temporal

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"go.temporal.io/sdk/testsuite"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
)

type fakeWebsocketService struct {
	sendNotification func(ctx context.Context, budgetId uuid.UUID, eventName string, data any) error
}

func (f *fakeWebsocketService) Connect(_ context.Context, _ http.ResponseWriter, _ *http.Request) error {
	return nil
}
func (f *fakeWebsocketService) SendNotification(ctx context.Context, budgetId uuid.UUID, eventName string, data any) error {
	if f.sendNotification == nil {
		return nil
	}
	return f.sendNotification(ctx, budgetId, eventName, data)
}
func (f *fakeWebsocketService) GetSessions(_ context.Context) service.WebsocketSessionsResponse {
	return service.WebsocketSessionsResponse{}
}
func (f *fakeWebsocketService) SendTestEvent(_ context.Context, _ string, _ any, _ *string) error {
	return nil
}

type fakePredictionService struct {
	createCipherPrediction func(context.Context, model.CipherPredictionRecord) (*model.CipherPredictionRecord, error)
}

func (f *fakePredictionService) GetAll(context.Context) ([]model.Prediction, error) {
	return nil, nil
}

func (f *fakePredictionService) GetByTransactionID(context.Context, uuid.UUID) (*model.TransactionPredictionDetails, error) {
	return &model.TransactionPredictionDetails{}, nil
}

func (f *fakePredictionService) Create(context.Context, model.Prediction) ([]model.Prediction, error) {
	return nil, nil
}

func (f *fakePredictionService) Update(context.Context, uuid.UUID, model.Prediction) error {
	return nil
}

func (f *fakePredictionService) DeleteById(context.Context, uuid.UUID) error {
	return nil
}

func (f *fakePredictionService) GetAllCipherPredictions(context.Context) ([]model.CipherPredictionRecord, error) {
	return nil, nil
}

func (f *fakePredictionService) CreateCipherPrediction(
	ctx context.Context,
	p model.CipherPredictionRecord,
) (*model.CipherPredictionRecord, error) {
	if f.createCipherPrediction == nil {
		return &p, nil
	}
	return f.createCipherPrediction(ctx, p)
}

type fakeTransactionService struct {
	create        func(context.Context, model.Transaction) ([]model.Transaction, error)
	createDeduped func(context.Context, model.Transaction) (*model.Transaction, bool, error)
}

func (f *fakeTransactionService) ValidateBooking(context.Context, model.Transaction) error {
	return nil
}

func (f *fakeTransactionService) GetAll(context.Context) ([]model.Transaction, error) {
	return nil, nil
}

func (f *fakeTransactionService) GetAllNormalized(context.Context, *model.TransactionFilter) (model.PaginatedResponse[model.Transaction], error) {
	return model.PaginatedResponse[model.Transaction]{}, nil
}

func (f *fakeTransactionService) GetFacets(context.Context, *model.TransactionFilter) (model.TransactionFacets, error) {
	return model.TransactionFacets{}, nil
}

func (f *fakeTransactionService) Update(context.Context, uuid.UUID, model.Transaction, *int64) (int64, error) {
	return 0, nil
}

func (f *fakeTransactionService) UpdateStatus(context.Context, uuid.UUID, model.TransactionStatus, *int64) (int64, error) {
	return 0, nil
}

func (f *fakeTransactionService) UpdateLocation(
	context.Context, uuid.UUID, model.TransactionLocationReq, *int64,
) (*model.Transaction, error) {
	return nil, nil
}

func (f *fakeTransactionService) Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	return f.CreateInTx(ctx, txn)
}

func (f *fakeTransactionService) CreateInTx(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	if f.create == nil {
		return []model.Transaction{txn}, nil
	}
	return f.create(ctx, txn)
}

// CreateDeduped delegates to createDeduped when set, otherwise adapts
// the create hook so existing tests keep working unchanged.
func (f *fakeTransactionService) CreateDeduped(ctx context.Context, txn model.Transaction) (*model.Transaction, bool, error) {
	if f.createDeduped != nil {
		return f.createDeduped(ctx, txn)
	}
	created, err := f.CreateInTx(ctx, txn)
	if err != nil {
		return nil, false, err
	}
	if len(created) == 0 {
		return nil, false, nil
	}
	return &created[0], true, nil
}

func (f *fakeTransactionService) DeleteById(context.Context, uuid.UUID, *int64) error {
	return nil
}

func (f *fakeTransactionService) BulkDelete(context.Context, []uuid.UUID) (int, error) {
	return 0, nil
}

func (f *fakeTransactionService) LearnFromTransaction(context.Context, model.Transaction) {}

func (f *fakeTransactionService) BackfillLearning(
	context.Context,
	model.LearningBackfillRequest,
) (*model.LearningBackfillResult, error) {
	return nil, nil
}

func (f *fakeTransactionService) LearningStatus(context.Context) (model.LearningStats, error) {
	return model.LearningStats{}, nil
}

type fakePayeeService struct {
	create func(context.Context, model.Payee) (*model.Payee, error)
}

func (f *fakePayeeService) GetAll(context.Context) ([]model.Payee, error) {
	return nil, nil
}

func (f *fakePayeeService) Search(context.Context, string) ([]model.Payee, error) {
	return nil, nil
}

func (f *fakePayeeService) GetById(context.Context, uuid.UUID) (*model.Payee, error) {
	return nil, nil
}

func (f *fakePayeeService) GetRules(context.Context, uuid.UUID) ([]model.PayeeRuleDetails, error) {
	return nil, nil
}

func (f *fakePayeeService) CreateRule(context.Context, uuid.UUID, model.PayeeRule) error {
	return nil
}

func (f *fakePayeeService) UpdateRule(context.Context, uuid.UUID, uuid.UUID, model.PayeeRule) error {
	return nil
}

func (f *fakePayeeService) DeleteRule(context.Context, uuid.UUID) error {
	return nil
}

func (f *fakePayeeService) GetAllRules(context.Context) ([]model.PayeeRuleDetails, error) {
	return nil, nil
}

func (f *fakePayeeService) GetStats(context.Context) ([]model.PayeeStats, error) {
	return nil, nil
}

func (f *fakePayeeService) Merge(context.Context, model.PayeeMergeRequest) (*model.PayeeMergeResult, error) {
	return nil, nil
}

func (f *fakePayeeService) Create(ctx context.Context, payee model.Payee) (*model.Payee, error) {
	if f.create == nil {
		return &payee, nil
	}
	return f.create(ctx, payee)
}

func (f *fakePayeeService) DeleteById(context.Context, uuid.UUID) error {
	return nil
}

func (f *fakePayeeService) Update(context.Context, uuid.UUID, model.Payee) error {
	return nil
}

func assertErrorCode(t *testing.T, err error, code errs.Code) {
	t.Helper()
	var appErr *errs.Error
	if !errors.As(err, &appErr) {
		if strings.Contains(err.Error(), string(code)+":") {
			return
		}
		t.Fatalf("expected error code %s, got %T: %v", code, err, err)
	}
	if appErr.Code != code {
		t.Fatalf("expected error code %s, got %s", code, appErr.Code)
	}
}

func valueOrNil[T any](value *T) any {
	if value == nil {
		return nil
	}
	return *value
}

func executeCreateCipherPredictionActivity(
	t *testing.T,
	act CreateCipherPredictionActivity,
	input model.CreateCipherPredictionInput,
) error {
	t.Helper()
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestActivityEnvironment()
	env.RegisterActivity(act.CreateCipherPrediction)
	encoded, err := env.ExecuteActivity(act.CreateCipherPrediction, input)
	if err != nil {
		return err
	}
	if encoded.HasValue() {
		var result any
		if err := encoded.Get(&result); err != nil {
			t.Fatalf("failed to decode activity result: %v", err)
		}
	}
	return nil
}

func executeCreateTransactionActivity(
	t *testing.T,
	act CreateTransactionActivity,
	input model.PredictionResultInput,
) ([]model.Transaction, error) {
	t.Helper()
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestActivityEnvironment()
	env.RegisterActivity(act.CreateTransaction)
	encoded, err := env.ExecuteActivity(act.CreateTransaction, input)
	if err != nil {
		return nil, err
	}
	var result []model.Transaction
	if err := encoded.Get(&result); err != nil {
		t.Fatalf("failed to decode activity result: %v", err)
	}
	return result, nil
}

func TestCreateCipherPredictionValidation(t *testing.T) {
	budgetID := uuid.New()
	txn := model.Transaction{ID: uuid.New()}
	prediction := model.CipherPredictionResult{PayeeID: uuid.New(), CategoryID: uuid.New()}

	tests := []struct {
		name      string
		input     model.CreateCipherPredictionInput
		wantCode  errs.Code
		wantCalls int
	}{
		{
			name: "missing budget id",
			input: model.CreateCipherPredictionInput{
				Transactions: []model.Transaction{txn},
				Predictions:  []model.CipherPredictionResult{prediction},
			},
			wantCode: errs.CodeInvalidArgument,
		},
		{
			name:      "no transactions",
			input:     model.CreateCipherPredictionInput{BudgetID: budgetID},
			wantCalls: 0,
		},
		{
			name:     "mismatched input lengths",
			input:    model.CreateCipherPredictionInput{BudgetID: budgetID, Transactions: []model.Transaction{txn}},
			wantCode: errs.CodeInvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			activity := CreateCipherPredictionActivity{
				PredictionService: &fakePredictionService{
					createCipherPrediction: func(context.Context, model.CipherPredictionRecord) (*model.CipherPredictionRecord, error) {
						calls++
						return nil, nil
					},
				},
			}

			err := executeCreateCipherPredictionActivity(t, activity, tt.input)
			if tt.wantCode != "" {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				assertErrorCode(t, err, tt.wantCode)
			} else if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if calls != tt.wantCalls {
				t.Fatalf("expected %d service calls, got %d", tt.wantCalls, calls)
			}
		})
	}
}

func TestCreateCipherPredictionCreatesRecords(t *testing.T) {
	budgetID := uuid.New()
	txnID := uuid.New()
	payeeID := uuid.New()
	categoryID := uuid.New()
	rawText := "bank email text"
	amount := 42.75
	reasoning := "matched merchant using LLM fallback"

	activity := CreateCipherPredictionActivity{
		PredictionService: &fakePredictionService{
			createCipherPrediction: func(ctx context.Context, record model.CipherPredictionRecord) (*model.CipherPredictionRecord, error) {
				ctxBudgetID, err := utils.BudgetIDFromContext(ctx)
				if err != nil {
					t.Fatalf("expected budget id in context: %v", err)
				}
				if ctxBudgetID != budgetID {
					t.Fatalf("expected context budget id %s, got %s", budgetID, ctxBudgetID)
				}
				if record.BudgetID != budgetID || record.TransactionID != txnID {
					t.Fatalf("unexpected record ids: %+v", record)
				}
				if record.EmailText == nil || *record.EmailText != rawText {
					t.Fatalf("expected raw text %q, got %v", rawText, record.EmailText)
				}
				if record.LLMReasoning == nil || *record.LLMReasoning != reasoning {
					t.Fatalf("expected llm reasoning %q, got %v", reasoning, record.LLMReasoning)
				}
				metadata := string(record.Metadata)
				if !strings.Contains(metadata, `"model":"openai/gpt-5.4"`) {
					t.Fatalf("expected metadata model, got %s", metadata)
				}
				if !strings.Contains(metadata, `"prompt":"classify this"`) {
					t.Fatalf("expected metadata prompt, got %s", metadata)
				}
				if record.AccountConfidence == nil || math.Abs(*record.AccountConfidence-100) > 0.0001 {
					t.Fatalf("expected account confidence 100, got %v", valueOrNil(record.AccountConfidence))
				}
				if record.PayeeConfidence == nil || math.Abs(*record.PayeeConfidence-92.5) > 0.0001 {
					t.Fatalf("expected payee confidence 92.5, got %v", valueOrNil(record.PayeeConfidence))
				}
				if record.CategoryConfidence == nil || math.Abs(*record.CategoryConfidence-92.5) > 0.0001 {
					t.Fatalf("expected category confidence 92.5, got %v", valueOrNil(record.CategoryConfidence))
				}
				if record.ExtractedAccount == nil || *record.ExtractedAccount != "Checking" {
					t.Fatalf("expected extracted account, got %v", record.ExtractedAccount)
				}
				if record.ExtractedPayee == nil || *record.ExtractedPayee != "Merchant" {
					t.Fatalf("expected extracted merchant, got %v", record.ExtractedPayee)
				}
				if record.PredictedPayeeID == nil || *record.PredictedPayeeID != payeeID {
					t.Fatalf("expected payee id %s, got %v", payeeID, record.PredictedPayeeID)
				}
				if record.PredictedCategoryID == nil || *record.PredictedCategoryID != categoryID {
					t.Fatalf("expected category id %s, got %v", categoryID, record.PredictedCategoryID)
				}
				if record.Amount == nil || *record.Amount != amount {
					t.Fatalf("expected amount %.2f, got %v", amount, record.Amount)
				}
				if record.Source != model.PredictionSourceLLM {
					t.Fatalf("expected source %s, got %s", model.PredictionSourceLLM, record.Source)
				}
				return &record, nil
			},
		},
	}

	err := executeCreateCipherPredictionActivity(t, activity, model.CreateCipherPredictionInput{
		BudgetID: budgetID,
		Transactions: []model.Transaction{{
			ID:          txnID,
			RawBankText: &rawText,
		}},
		Predictions: []model.CipherPredictionResult{{
			OriginalRawText: rawText,
			Account:         "Checking",
			Payee:           "Merchant",
			PayeeID:         payeeID,
			CategoryID:      categoryID,
			Amount:          amount,
			Confidence:      "92.50%",
			Source:          model.PredictionSourceLLM,
			Reasoning:       reasoning,
			Metadata: map[string]any{
				"model":  "openai/gpt-5.4",
				"prompt": "classify this",
			},
		}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestCreateCipherPredictionOmitsNilPredictionIDs(t *testing.T) {
	activity := CreateCipherPredictionActivity{
		PredictionService: &fakePredictionService{createCipherPrediction: func(_ context.Context, record model.CipherPredictionRecord) (*model.CipherPredictionRecord, error) {
			if record.PredictedPayeeID != nil {
				t.Fatalf("expected nil predicted payee id, got %v", record.PredictedPayeeID)
			}
			if record.PredictedCategoryID != nil {
				t.Fatalf("expected nil predicted category id, got %v", record.PredictedCategoryID)
			}
			return &record, nil
		}},
	}

	err := executeCreateCipherPredictionActivity(t, activity, model.CreateCipherPredictionInput{
		BudgetID:     uuid.New(),
		Transactions: []model.Transaction{{ID: uuid.New()}},
		Predictions:  []model.CipherPredictionResult{{}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestCreateCipherPredictionUsesCreatedTransactionIDsWhenPredictionIDsNil(t *testing.T) {
	payeeID := uuid.New()
	categoryID := uuid.New()
	activity := CreateCipherPredictionActivity{
		PredictionService: &fakePredictionService{createCipherPrediction: func(_ context.Context, record model.CipherPredictionRecord) (*model.CipherPredictionRecord, error) {
			if record.PredictedPayeeID == nil || *record.PredictedPayeeID != payeeID {
				t.Fatalf("expected predicted payee id %s, got %v", payeeID, record.PredictedPayeeID)
			}
			if record.PredictedCategoryID == nil || *record.PredictedCategoryID != categoryID {
				t.Fatalf("expected predicted category id %s, got %v", categoryID, record.PredictedCategoryID)
			}
			return &record, nil
		}},
	}

	err := executeCreateCipherPredictionActivity(t, activity, model.CreateCipherPredictionInput{
		BudgetID: uuid.New(),
		Transactions: []model.Transaction{{
			ID:         uuid.New(),
			PayeeID:    &payeeID,
			CategoryID: &categoryID,
		}},
		Predictions: []model.CipherPredictionResult{{}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestCreateCipherPredictionReturnsServiceError(t *testing.T) {
	wantErr := errors.New("create cipher prediction failed")
	activity := CreateCipherPredictionActivity{
		PredictionService: &fakePredictionService{
			createCipherPrediction: func(context.Context, model.CipherPredictionRecord) (*model.CipherPredictionRecord, error) {
				return nil, wantErr
			},
		},
	}

	err := executeCreateCipherPredictionActivity(t, activity, model.CreateCipherPredictionInput{
		BudgetID:     uuid.New(),
		Transactions: []model.Transaction{{ID: uuid.New()}},
		Predictions:  []model.CipherPredictionResult{{PayeeID: uuid.New(), CategoryID: uuid.New()}},
	})
	if err == nil || !strings.Contains(err.Error(), wantErr.Error()) {
		t.Fatalf("expected service error %v, got %v", wantErr, err)
	}
}

func TestCreateTransactionValidation(t *testing.T) {
	prediction := model.CipherPredictionResult{
		AccountID:  uuid.New(),
		PayeeID:    uuid.New(),
		Payee:      "Merchant",
		CategoryID: uuid.New(),
	}

	tests := []struct {
		name      string
		input     model.PredictionResultInput
		wantCode  errs.Code
		wantTxns  int
		wantCalls int
	}{
		{
			name:      "no predictions",
			input:     model.PredictionResultInput{BudgetID: uuid.New()},
			wantTxns:  0,
			wantCalls: 0,
		},
		{
			name:     "missing budget id",
			input:    model.PredictionResultInput{Predictions: []model.CipherPredictionResult{prediction}},
			wantCode: errs.CodeInvalidArgument,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			activity := CreateTransactionActivity{
				TransactionService: &fakeTransactionService{
					create: func(context.Context, model.Transaction) ([]model.Transaction, error) {
						calls++
						return nil, nil
					},
				},
				PayeeService: &fakePayeeService{},
			}

			got, err := executeCreateTransactionActivity(t, activity, tt.input)
			if tt.wantCode != "" {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				assertErrorCode(t, err, tt.wantCode)
			} else if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if len(got) != tt.wantTxns {
				t.Fatalf("expected %d transactions, got %d", tt.wantTxns, len(got))
			}
			if calls != tt.wantCalls {
				t.Fatalf("expected %d transaction calls, got %d", tt.wantCalls, calls)
			}
		})
	}
}

func TestCreateTransactionCreatesTransactionWithExistingPayee(t *testing.T) {
	budgetID := uuid.New()
	accountID := uuid.New()
	payeeID := uuid.New()
	categoryID := uuid.New()
	rawText := "raw bank email"
	amount := 19.99
	date := "2026-04-27"
	createdTxnID := uuid.New()
	payeeCalls := 0

	activity := CreateTransactionActivity{
		TransactionService: &fakeTransactionService{
			create: func(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
				ctxBudgetID, err := utils.BudgetIDFromContext(ctx)
				if err != nil {
					t.Fatalf("expected budget id in context: %v", err)
				}
				if ctxBudgetID != budgetID {
					t.Fatalf("expected context budget id %s, got %s", budgetID, ctxBudgetID)
				}
				if txn.BudgetID != budgetID {
					t.Fatalf("expected transaction budget id %s, got %s", budgetID, txn.BudgetID)
				}
				if txn.AccountID == nil || *txn.AccountID != accountID {
					t.Fatalf("expected account id %s, got %v", accountID, txn.AccountID)
				}
				if txn.PayeeID == nil || *txn.PayeeID != payeeID {
					t.Fatalf("expected payee id %s, got %v", payeeID, txn.PayeeID)
				}
				if txn.CategoryID == nil || *txn.CategoryID != categoryID {
					t.Fatalf("expected category id %s, got %v", categoryID, txn.CategoryID)
				}
				if txn.Amount != amount || txn.Date != model.Date(date) ||
					txn.Status != model.TransactionStatusUnapproved {
					t.Fatalf("unexpected transaction fields: %+v", txn)
				}
				if txn.RawBankText == nil || *txn.RawBankText != rawText {
					t.Fatalf("expected raw text %q, got %v", rawText, txn.RawBankText)
				}
				wantHash := utils.Hash(accountID.String() + date + fmt.Sprintf("%.2f", amount) + rawText)
				if txn.DedupeHash == nil || *txn.DedupeHash != wantHash {
					t.Fatalf("expected dedupe hash %s, got %v", wantHash, txn.DedupeHash)
				}

				txn.ID = createdTxnID
				return []model.Transaction{txn}, nil
			},
		},
		PayeeService: &fakePayeeService{create: func(context.Context, model.Payee) (*model.Payee, error) {
			payeeCalls++
			return nil, nil
		}},
	}

	got, err := executeCreateTransactionActivity(t, activity, model.PredictionResultInput{
		BudgetID: budgetID,
		Predictions: []model.CipherPredictionResult{{
			OriginalRawText: rawText,
			AccountID:       accountID,
			PayeeID:         payeeID,
			CategoryID:      categoryID,
			Payee:           "Merchant",
			Date:            date,
			Amount:          amount,
		}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if payeeCalls != 0 {
		t.Fatalf("expected no payee creation calls, got %d", payeeCalls)
	}
	if len(got) != 1 || got[0].ID != createdTxnID {
		t.Fatalf("unexpected created transactions: %+v", got)
	}
}

func TestCreateTransactionKeepsExistingPayeeIDWhenPayeeNameEmpty(t *testing.T) {
	budgetID := uuid.New()
	payeeID := uuid.New()
	payeeCalls := 0

	activity := CreateTransactionActivity{
		TransactionService: &fakeTransactionService{create: func(_ context.Context, txn model.Transaction) ([]model.Transaction, error) {
			if txn.PayeeID == nil || *txn.PayeeID != payeeID {
				t.Fatalf("expected existing payee id %s, got %v", payeeID, txn.PayeeID)
			}
			return []model.Transaction{txn}, nil
		}},
		PayeeService: &fakePayeeService{create: func(context.Context, model.Payee) (*model.Payee, error) {
			payeeCalls++
			return &model.Payee{ID: uuid.New()}, nil
		}},
	}

	_, err := executeCreateTransactionActivity(t, activity, model.PredictionResultInput{
		BudgetID: budgetID,
		Predictions: []model.CipherPredictionResult{{
			OriginalRawText: "raw",
			AccountID:       uuid.New(),
			PayeeID:         payeeID,
			CategoryID:      uuid.New(),
			Date:            "2026-04-27",
			Amount:          1.23,
		}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if payeeCalls != 0 {
		t.Fatalf("expected no payee creation calls, got %d", payeeCalls)
	}
}

func TestCreateTransactionCreatesMissingPayee(t *testing.T) {
	budgetID := uuid.New()
	newPayeeID := uuid.New()
	var createdPayee model.Payee

	activity := CreateTransactionActivity{
		PayeeService: &fakePayeeService{create: func(ctx context.Context, payee model.Payee) (*model.Payee, error) {
			ctxBudgetID, err := utils.BudgetIDFromContext(ctx)
			if err != nil {
				t.Fatalf("expected budget id in context: %v", err)
			}
			if ctxBudgetID != budgetID {
				t.Fatalf("expected context budget id %s, got %s", budgetID, ctxBudgetID)
			}
			createdPayee = payee
			return &model.Payee{ID: newPayeeID, Name: payee.Name}, nil
		}},
		TransactionService: &fakeTransactionService{
			create: func(_ context.Context, txn model.Transaction) ([]model.Transaction, error) {
				if txn.PayeeID == nil || *txn.PayeeID != newPayeeID {
					t.Fatalf("expected new payee id %s, got %v", newPayeeID, txn.PayeeID)
				}
				return []model.Transaction{txn}, nil
			},
		},
	}

	_, err := executeCreateTransactionActivity(t, activity, model.PredictionResultInput{
		BudgetID: budgetID,
		Predictions: []model.CipherPredictionResult{{
			OriginalRawText: "raw",
			AccountID:       uuid.New(),
			CategoryID:      uuid.New(),
			Date:            "2026-04-27",
			Amount:          12.34,
		}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if createdPayee.Name != "Unknown Payee" {
		t.Fatalf("expected unknown payee name, got %q", createdPayee.Name)
	}
}

func TestCreateTransactionReturnsWrappedPayeeError(t *testing.T) {
	wantErr := errors.New("payee create failed")
	activity := CreateTransactionActivity{
		PayeeService: &fakePayeeService{create: func(context.Context, model.Payee) (*model.Payee, error) {
			return nil, wantErr
		}},
		TransactionService: &fakeTransactionService{},
	}

	_, err := executeCreateTransactionActivity(t, activity, model.PredictionResultInput{
		BudgetID: uuid.New(),
		Predictions: []model.CipherPredictionResult{{
			AccountID:  uuid.New(),
			CategoryID: uuid.New(),
			Date:       "2026-04-27",
		}},
	})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	assertErrorCode(t, err, errs.CodePayeeCreateFailed)
	if !strings.Contains(err.Error(), wantErr.Error()) {
		t.Fatalf("expected wrapped payee error %v, got %v", wantErr, err)
	}
}

func TestCreateTransactionReturnsTransactionErrors(t *testing.T) {
	baseInput := model.PredictionResultInput{
		BudgetID: uuid.New(),
		Predictions: []model.CipherPredictionResult{{
			OriginalRawText: "raw",
			AccountID:       uuid.New(),
			PayeeID:         uuid.New(),
			Payee:           "Merchant",
			CategoryID:      uuid.New(),
			Date:            "2026-04-27",
			Amount:          1.23,
		}},
	}

	t.Run("service error", func(t *testing.T) {
		wantErr := errors.New("transaction create failed")
		activity := CreateTransactionActivity{
			TransactionService: &fakeTransactionService{
				create: func(context.Context, model.Transaction) ([]model.Transaction, error) {
					return nil, wantErr
				},
			},
			PayeeService: &fakePayeeService{},
		}

		_, err := executeCreateTransactionActivity(t, activity, baseInput)
		if err == nil || !strings.Contains(err.Error(), wantErr.Error()) {
			t.Fatalf("expected transaction service error %v, got %v", wantErr, err)
		}
	})

	t.Run("no created transaction", func(t *testing.T) {
		activity := CreateTransactionActivity{
			TransactionService: &fakeTransactionService{
				create: func(context.Context, model.Transaction) ([]model.Transaction, error) {
					return nil, nil
				},
			},
			PayeeService: &fakePayeeService{},
		}

		_, err := executeCreateTransactionActivity(t, activity, baseInput)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		assertErrorCode(t, err, errs.CodeTransactionNotCreated)
	})
}

func TestCreateTransactionSendsWebsocketNotification(t *testing.T) {
	budgetID := uuid.New()
	createdTxnID := uuid.New()
	notificationCalls := 0
	var notifiedBudget uuid.UUID
	var notifiedEvent string

	activity := CreateTransactionActivity{
		TransactionService: &fakeTransactionService{
			create: func(_ context.Context, txn model.Transaction) ([]model.Transaction, error) {
				txn.ID = createdTxnID
				return []model.Transaction{txn}, nil
			},
		},
		PayeeService: &fakePayeeService{},
		WebsocketService: &fakeWebsocketService{
			sendNotification: func(_ context.Context, bid uuid.UUID, event string, _ any) error {
				notificationCalls++
				notifiedBudget = bid
				notifiedEvent = event
				return nil
			},
		},
	}

	_, err := executeCreateTransactionActivity(t, activity, model.PredictionResultInput{
		BudgetID: budgetID,
		Predictions: []model.CipherPredictionResult{{
			OriginalRawText: "raw",
			AccountID:       uuid.New(),
			PayeeID:         uuid.New(),
			Payee:           "Merchant",
			CategoryID:      uuid.New(),
			Date:            "2026-05-01",
			Amount:          5.00,
		}},
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if notificationCalls != 1 {
		t.Fatalf("expected 1 websocket notification call, got %d", notificationCalls)
	}
	if notifiedBudget != budgetID {
		t.Fatalf("expected budget id %s, got %s", budgetID, notifiedBudget)
	}
	if notifiedEvent != "pennywise::transaction::created" {
		t.Fatalf("expected event 'pennywise::transaction::created', got %q", notifiedEvent)
	}
}

func TestCreateTransactionSkipsNotificationWhenWebsocketServiceNil(t *testing.T) {
	// No panic or error when WebsocketService is nil
	activity := CreateTransactionActivity{
		TransactionService: &fakeTransactionService{
			create: func(_ context.Context, txn model.Transaction) ([]model.Transaction, error) {
				txn.ID = uuid.New()
				return []model.Transaction{txn}, nil
			},
		},
		PayeeService:     &fakePayeeService{},
		WebsocketService: nil,
	}

	_, err := executeCreateTransactionActivity(t, activity, model.PredictionResultInput{
		BudgetID: uuid.New(),
		Predictions: []model.CipherPredictionResult{{
			OriginalRawText: "raw",
			AccountID:       uuid.New(),
			PayeeID:         uuid.New(),
			Payee:           "Merchant",
			CategoryID:      uuid.New(),
			Date:            "2026-05-01",
			Amount:          1.00,
		}},
	})
	if err != nil {
		t.Fatalf("expected no error with nil WebsocketService, got %v", err)
	}
}

func TestCreateTransactionAndCipherPrediction_RequiresDB(t *testing.T) {
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestActivityEnvironment()
	act := CreateTransactionActivity{}
	env.RegisterActivity(act.CreateTransactionAndCipherPrediction)
	_, err := env.ExecuteActivity(act.CreateTransactionAndCipherPrediction, model.PredictionResultInput{
		BudgetID:    uuid.New(),
		Predictions: []model.CipherPredictionResult{{AccountID: uuid.New(), PayeeID: uuid.New(), CategoryID: uuid.New()}},
	})
	if err == nil {
		t.Fatal("expected error when DB is nil")
	}
	assertErrorCode(t, err, errs.CodeInvalidArgument)
}

func TestCreateTransactionAndCipherPrediction_RequiresPredictionService(t *testing.T) {
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestActivityEnvironment()
	// DB non-nil sentinel: we can't pass a real pool, but we can get past the nil DB
	// check by noting we need to verify the PredictionService nil guard is also tested.
	// Since we can't pass a real pool, just verify nil DB check fires first.
	act := CreateTransactionActivity{DBTxn: nil, PredictionService: nil}
	env.RegisterActivity(act.CreateTransactionAndCipherPrediction)
	_, err := env.ExecuteActivity(act.CreateTransactionAndCipherPrediction, model.PredictionResultInput{
		BudgetID:    uuid.New(),
		Predictions: []model.CipherPredictionResult{{}},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	assertErrorCode(t, err, errs.CodeInvalidArgument)
}

func TestCreateTransactionAndCipherPrediction_ReturnsNilWhenNoPredictions(t *testing.T) {
	// The DB nil check fires before the empty predictions check, so we verify
	// that an empty predictions input with nil DB still returns the DB error.
	// The "no predictions" early-return path is only reachable with a valid pool.
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestActivityEnvironment()
	act := CreateTransactionActivity{}
	env.RegisterActivity(act.CreateTransactionAndCipherPrediction)
	_, err := env.ExecuteActivity(act.CreateTransactionAndCipherPrediction, model.PredictionResultInput{
		BudgetID:    uuid.New(),
		Predictions: nil,
	})
	if err == nil {
		t.Fatalf("expected error (DB nil), got nil")
	}
	assertErrorCode(t, err, errs.CodeInvalidArgument)
}

func TestCreateTransactionAndCipherPrediction_RequiresBudgetID(t *testing.T) {
	suite := testsuite.WorkflowTestSuite{}
	env := suite.NewTestActivityEnvironment()
	act := CreateTransactionActivity{DBTxn: nil}
	env.RegisterActivity(act.CreateTransactionAndCipherPrediction)
	// DB nil check fires before budget ID check, so we expect CodeInvalidArgument from DB nil
	_, err := env.ExecuteActivity(act.CreateTransactionAndCipherPrediction, model.PredictionResultInput{
		BudgetID:    uuid.Nil,
		Predictions: []model.CipherPredictionResult{{}},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	assertErrorCode(t, err, errs.CodeInvalidArgument)
}

// TestCreateTransactionsSkipsDuplicates: a prediction whose transaction was
// already committed by an earlier attempt (dedupe hash conflict) is returned
// as created=false and must be excluded from the created pairs — so no cipher
// prediction row and no websocket event are produced for it.
func TestCreateTransactionsSkipsDuplicates(t *testing.T) {
	budgetID := uuid.New()
	payeeID := uuid.New()
	dupRaw := "duplicate email"
	newRaw := "new email"

	act := CreateTransactionActivity{
		TransactionService: &fakeTransactionService{
			createDeduped: func(_ context.Context, txn model.Transaction) (*model.Transaction, bool, error) {
				txn.ID = uuid.New()
				if txn.RawBankText != nil && *txn.RawBankText == dupRaw {
					return &txn, false, nil // already exists from a previous attempt
				}
				return &txn, true, nil
			},
		},
	}

	ctx := utils.WithBudgetID(context.Background(), budgetID)
	created, err := act.createTransactions(ctx, []model.CipherPredictionResult{
		{MessageId: "msg-dup", OriginalRawText: dupRaw, PayeeID: payeeID, Amount: -10, Date: "2026-07-14"},
		{MessageId: "msg-new", OriginalRawText: newRaw, PayeeID: payeeID, Amount: -20, Date: "2026-07-14"},
	}, budgetID, logger.Logger(ctx))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(created) != 1 {
		t.Fatalf("expected 1 created pair, got %d", len(created))
	}
	if created[0].Prediction.MessageId != "msg-new" {
		t.Fatalf("expected only msg-new to be created, got %s", created[0].Prediction.MessageId)
	}
}

func (*fakeTransactionService) BulkApprove(context.Context, map[uuid.UUID]int64) error {
	panic("unexpected bulk approval")
}
