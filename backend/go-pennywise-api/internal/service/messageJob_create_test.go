package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

type fakeRunNotifier struct {
	WebsocketService
	events []string
	err    error
}

func (n *fakeRunNotifier) SendNotification(_ context.Context, _ uuid.UUID, name string, _ any) error {
	n.events = append(n.events, name)
	return n.err
}

type createAccounts struct {
	repository.AccountRepository
	account *model.Account
}

// GetBySuffix is like the repo: no account is ErrNotFound, not nil.
func (f createAccounts) GetBySuffix(context.Context, uuid.UUID, string) (*model.Account, error) {
	if f.account == nil {
		return nil, repository.ErrNotFound
	}
	return f.account, nil
}

// GetById finds only the fixture's account, like the repo scoped to a budget.
func (f createAccounts) GetById(_ context.Context, _ uuid.UUID, id uuid.UUID) (*model.Account, error) {
	if f.account == nil || f.account.ID != id {
		return nil, errors.New("no rows in result set")
	}
	return f.account, nil
}

type createCategories struct {
	repository.CategoryRepository
	id uuid.UUID
}

func (f createCategories) GetAllSimplified(context.Context, uuid.UUID) ([]model.CategorySimplified, error) {
	return []model.CategorySimplified{{ID: f.id, Name: "Food"}}, nil
}

type createPayees struct {
	PayeeService
	id      uuid.UUID
	created []string
}

func (f *createPayees) Search(context.Context, string) ([]model.Payee, error) {
	return []model.Payee{{ID: f.id, Name: "Swiggy"}}, nil
}

func (f *createPayees) Create(_ context.Context, p model.Payee) (*model.Payee, error) {
	f.created = append(f.created, p.Name)
	return &model.Payee{ID: uuid.New(), Name: p.Name}, nil
}

type createTransactions struct {
	TransactionService
	created bool
	got     model.Transaction
}

func (f *createTransactions) CreateDeduped(_ context.Context, txn model.Transaction) (*model.Transaction, bool, error) {
	f.got = txn
	txn.ID = uuid.New()
	return &txn, f.created, nil
}

type createTransactionRepo struct {
	repository.TransactionRepository
	existing *model.Transaction
	onlyHash func(hash string) bool // nil: existing is found by every hash
	hashes   []string
	locks    int
}

func (f *createTransactionRepo) LockForDedupe(context.Context, uuid.UUID, uuid.UUID, float64) error {
	f.locks++
	return nil
}

type createPredictionRepo struct {
	repository.CipherPredictionRepository
	alreadyLearned bool
	claims         int
	marked         []uuid.UUID
}

func (f *createPredictionRepo) ClaimLearning(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	f.claims++
	return !f.alreadyLearned, nil
}

func (f *createPredictionRepo) MarkLearned(_ context.Context, _ uuid.UUID, txnID uuid.UUID) error {
	f.marked = append(f.marked, txnID)
	return nil
}

func (f *createTransactionRepo) FindByDedupeHash(_ context.Context, _ uuid.UUID, hash string) (*model.Transaction, error) {
	f.hashes = append(f.hashes, hash)
	if f.onlyHash != nil && !f.onlyHash(hash) {
		return nil, nil
	}
	return f.existing, nil
}

type createPredictions struct {
	PredictionService
	records []model.CipherPredictionRecord
}

func (f *createPredictions) CreateCipherPrediction(
	_ context.Context, r model.CipherPredictionRecord,
) (*model.CipherPredictionRecord, error) {
	f.records = append(f.records, r)
	return &r, nil
}

type createAliases struct {
	repository.CounterpartyAliasRepository
	learned   []model.CounterpartyAliasLearn
	confirmed []model.CounterpartyAliasConfirm
}

func (f *createAliases) Confirm(_ context.Context, in model.CounterpartyAliasConfirm) error {
	f.confirmed = append(f.confirmed, in)
	return nil
}

func (f *createAliases) Learn(_ context.Context, in model.CounterpartyAliasLearn) error {
	f.learned = append(f.learned, in)
	return nil
}

type createSources struct {
	repository.TransactionSourceRepository
	transfer    *model.SourceMatchCandidate
	recorded    []model.MessageSource
	recordedFor []uuid.UUID
	existing    bool
	key         *model.LookupKey
	candidates  []model.SourceMatchCandidate
	queries     []model.SourceMatchQuery
	unsourced   []model.UnsourcedMatch
	handQueries []model.SourceMatchQuery
	handDays    int
}

func (f *createSources) FindUnsourced(
	_ context.Context,
	q model.SourceMatchQuery,
	days int,
) ([]model.UnsourcedMatch, error) {
	f.handQueries, f.handDays = append(f.handQueries, q), days
	return f.unsourced, nil
}

func (f *createSources) RecordFromPipeline(_ context.Context, _, txnID uuid.UUID, s model.MessageSource) (bool, error) {
	f.recorded = append(f.recorded, s)
	f.recordedFor = append(f.recordedFor, txnID)
	return !f.existing, nil
}

func (f *createSources) FindCrossChannel(_ context.Context, q model.SourceMatchQuery) ([]model.SourceMatchCandidate, error) {
	f.queries = append(f.queries, q)
	return f.candidates, nil
}

func (f *createSources) LookupKey(context.Context, uuid.UUID, uuid.UUID) (*model.LookupKey, error) {
	return f.key, nil
}

type createFixture struct {
	svc          MessageJobService
	transactions *createTransactions
	repo         *createTransactionRepo
	predRepo     *createPredictionRepo
	payees       *createPayees
	predictions  *createPredictions
	aliases      *createAliases
	sources      *createSources
	notifier     *fakeRunNotifier
	categoryID   uuid.UUID // the budget's one category, "Food"
}

func newCreateFixture(account *model.Account, created bool) createFixture {
	f := createFixture{
		categoryID:   uuid.New(),
		transactions: &createTransactions{created: created},
		repo:         &createTransactionRepo{},
		predRepo:     &createPredictionRepo{},
		payees:       &createPayees{id: uuid.New()},
		predictions:  &createPredictions{},
		aliases:      &createAliases{},
		sources:      &createSources{},
		notifier:     &fakeRunNotifier{},
	}
	f.svc = NewMessageJobService(MessageJobDeps{
		Transactions:        f.transactions,
		TransactionRepo:     f.repo,
		Payees:              f.payees,
		Predictions:         f.predictions,
		Websocket:           f.notifier,
		DBTxn:               fakeDBTxn{},
		Accounts:            createAccounts{account: account},
		Categories:          createCategories{id: f.categoryID},
		CounterpartyAliases: f.aliases,
		TransactionSources:  f.sources,
		CipherPredictions:   f.predRepo,
	})
	return f
}

func createPayload() model.TransactionCreatePayload {
	return model.TransactionCreatePayload{
		Verdict:  model.MessageVerdict{Type: "debit"},
		Entities: model.MessageEntities{Account: "HDFC 4567", Amount: 450, Date: time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC)},
		Prediction: model.MessagePrediction{
			PayeeName: "swiggy", CategoryName: "food", Confidence: 0.9, Source: model.MessagePredictionPredictor,
		},
		Source: &model.MessageSource{Kind: "EMAIL", Text: "Rs 450 debited", Channel: "UPI", Merchant: "SWIGGY"},
	}
}

func createContext() context.Context {
	return utils.WithBudgetID(context.Background(), uuid.New())
}

func TestCreateTransactionSavesAndSaysWhatToLearn(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	res, err := f.svc.CreateTransaction(createContext(), createPayload())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.TransactionIDs) != 1 || res.Learn == nil || res.Learn.Source == nil || res.Learn.PayeeID != f.payees.id {
		t.Fatalf("result = %+v, learn = %+v", res, res.Learn)
	}
	txn := f.transactions.got
	if txn.Amount != -450 || string(txn.Date) != "2026-11-08" || txn.Status != model.TransactionStatusUnapproved {
		t.Fatalf("transaction = %+v", txn)
	}
	if *txn.PayeeID != f.payees.id || len(f.payees.created) != 0 {
		t.Fatalf("payee = %v, created %v", *txn.PayeeID, f.payees.created)
	}
	if len(f.predictions.records) != 1 || f.predictions.records[0].Source != model.PredictionSourceLLM {
		t.Fatalf("predictions = %+v", f.predictions.records)
	}
	// The source is saved with the transaction, so the other channel's
	// message can find it. The alias is still the learn job's.
	if len(f.sources.recorded) != 1 || len(f.aliases.learned) != 0 {
		t.Fatalf("sources %d, aliases %d", len(f.sources.recorded), len(f.aliases.learned))
	}
}

func TestCreateTransactionDuplicateStillQueuesLearning(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, false)
	res, err := f.svc.CreateTransaction(createContext(), createPayload())
	if err != nil || len(res.TransactionIDs) != 1 || res.Learn == nil {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if len(f.predictions.records) != 0 {
		t.Fatal("a duplicate must not record a prediction")
	}
}

// A message naming no account of the budget creates nothing and says which
// account it named, for Review.
func TestCreateTransactionNeedsAnAccount(t *testing.T) {
	f := newCreateFixture(nil, true)
	res, err := f.svc.CreateTransaction(createContext(), createPayload())
	if err != nil || res.UnknownAccount == nil || *res.UnknownAccount != "HDFC 4567" {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if f.transactions.got.ID != uuid.Nil || f.transactions.got.Amount != 0 {
		t.Fatalf("created %+v", f.transactions.got)
	}
}

// A person's choice in Review: their account and category win, the
// transaction is saved as entered by hand with no prediction to review, and
// the choice is learned as confirmed.
func TestCreateTransactionFromAPersonsChoice(t *testing.T) {
	account := &model.Account{ID: uuid.New()}
	f := newCreateFixture(account, true)
	categoryID := f.categoryID
	p := createPayload()
	p.Entities.Account = "HDFC 9999" // names no account; the chosen one wins
	p.AccountID, p.CategoryID = &account.ID, &categoryID
	p.Prediction = model.MessagePrediction{PayeeName: "swiggy", Source: model.MessagePredictionPerson, Confidence: 1}

	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil || res.UnknownAccount != nil {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	txn := f.transactions.got
	if *txn.AccountID != account.ID || *txn.CategoryID != categoryID || txn.Status != model.TransactionStatusManual {
		t.Fatalf("transaction = %+v", txn)
	}
	if len(f.predictions.records) != 0 {
		t.Fatal("a person's choice isn't a prediction to review")
	}
	if res.Learn == nil || !res.Learn.Confirmed {
		t.Fatalf("learn = %+v", res.Learn)
	}
}

func TestCreateTransactionRefusesAChoiceFromAnotherBudget(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)

	p := createPayload()
	other := uuid.New()
	p.CategoryID = &other
	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil || res.UnknownCategory == nil || f.transactions.got.AccountID != nil {
		t.Fatalf("category: res = %+v, err = %v, created %+v", res, err, f.transactions.got)
	}

	p = createPayload()
	p.AccountID = &other
	if _, err := f.svc.CreateTransaction(createContext(), p); !errs.HasCode(err, errs.CodeAccountLookupFailed) {
		t.Fatalf("account: err = %v", err)
	}
}

func learnPayload() model.TransactionLearnPayload {
	category := uuid.New()
	return model.TransactionLearnPayload{
		TransactionID: uuid.New(),
		PayeeID:       uuid.New(),
		CategoryID:    &category,
		Source:        &model.MessageSource{Kind: "EMAIL", Text: "t", Channel: "UPI", Merchant: "SWIGGY"},
	}
}

func TestLearnTransactionFromSource(t *testing.T) {
	f := newCreateFixture(nil, true)
	if err := f.svc.LearnTransaction(createContext(), learnPayload()); err != nil {
		t.Fatal(err)
	}
	if len(f.sources.recorded) != 1 || len(f.aliases.learned) != 1 || f.aliases.learned[0].Merchant != "SWIGGY" {
		t.Fatalf("sources %+v, aliases %+v", f.sources.recorded, f.aliases.learned)
	}
}

func TestLearnTransactionRetryDoesntCountTwice(t *testing.T) {
	f := newCreateFixture(nil, true)
	f.predRepo.alreadyLearned = true
	if err := f.svc.LearnTransaction(createContext(), learnPayload()); err != nil {
		t.Fatal(err)
	}
	if len(f.aliases.learned) != 0 {
		t.Fatalf("learned %+v", f.aliases.learned)
	}
}

func TestLearnTransactionNoKeyStillSavesSource(t *testing.T) {
	f := newCreateFixture(nil, true)
	p := learnPayload()
	p.Source = &model.MessageSource{Kind: "EMAIL", Text: "Payment received"}
	if err := f.svc.LearnTransaction(createContext(), p); err != nil {
		t.Fatal(err)
	}
	if len(f.sources.recorded) != 1 || len(f.aliases.learned) != 0 {
		t.Fatalf("sources %+v, aliases %+v", f.sources.recorded, f.aliases.learned)
	}
}

func TestLearnTransactionConfirmed(t *testing.T) {
	f := newCreateFixture(nil, true)
	f.sources.key = &model.LookupKey{Channel: "UPI", Merchant: "SWIGGY"}
	p := learnPayload()
	p.Source, p.Confirmed = nil, true
	if err := f.svc.LearnTransaction(createContext(), p); err != nil {
		t.Fatal(err)
	}
	if len(f.aliases.confirmed) != 1 || f.aliases.confirmed[0].PayeeID != p.PayeeID {
		t.Fatalf("confirmed %+v", f.aliases.confirmed)
	}

	// A transaction with no key has nothing to confirm.
	f = newCreateFixture(nil, true)
	if err := f.svc.LearnTransaction(createContext(), p); err != nil || len(f.aliases.confirmed) != 0 {
		t.Fatalf("no key: %v, %+v", err, f.aliases.confirmed)
	}
}

func TestCreateTransactionDedupesOnRefAcrossSources(t *testing.T) {
	account := &model.Account{ID: uuid.New()}
	create := func(text string, amount float64, ref string) string {
		t.Helper()
		f := newCreateFixture(account, true)
		p := createPayload()
		p.Source.Text, p.Entities.Amount, p.Entities.Ref = text, amount, ref
		if _, err := f.svc.CreateTransaction(createContext(), p); err != nil {
			t.Fatal(err)
		}
		return *f.transactions.got.DedupeHash
	}

	email := create("Rs.450 debited, reference no.: 900000000001", 450, "900000000001")
	sms := create("Sent Rs.450 Ref 900000000001", 450, " 900000000001 ")
	if email != sms {
		t.Fatal("the same payment's email and SMS got different hashes")
	}
	if other := create("Rs.450 debited, reference no.: 900000000002", 450, "900000000002"); other == email {
		t.Fatal("two payments share a hash")
	}
	if a, b := create("email text", 450, ""), create("sms text", 450, ""); a == b {
		t.Fatal("without a ref, different text must stay different")
	}
	// K4: a ref that repeats (a helpline number read as the ref) on a
	// different amount is a different payment.
	if other := create("Rs.120 debited, call 18002586161", 120, "18002586161"); other ==
		create("Rs.450 debited, call 18002586161", 450, "18002586161") {
		t.Fatal("two amounts with one ref share a hash")
	}
}

// K4: a row saved under the ref-only hash is the same payment only for the
// same amount.
func TestCreateTransactionMatchesTheOldRefHashOnlyForTheSameAmount(t *testing.T) {
	for _, tc := range []struct {
		existing float64
		same     bool
	}{{-450, true}, {-120, false}} {
		f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
		payee := uuid.New()
		f.repo.existing = &model.Transaction{ID: uuid.New(), PayeeID: &payee, Amount: tc.existing}
		f.repo.onlyHash = func(h string) bool { return len(f.repo.hashes) == 2 } // the legacy lookup
		p := createPayload()
		p.Entities.Ref = "900000000001"
		res, err := f.svc.CreateTransaction(createContext(), p)
		if err != nil {
			t.Fatal(err)
		}
		if matched := !res.Created && len(res.TransactionIDs) == 1 && res.TransactionIDs[0] == f.repo.existing.ID; matched != tc.same {
			t.Fatalf("existing %v: matched = %v, want %v (res %+v)", tc.existing, matched, tc.same, res)
		}
	}
}

func TestCreateTransactionWithoutARefSkipsTheOlderHashCheck(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	if _, err := f.svc.CreateTransaction(createContext(), createPayload()); err != nil {
		t.Fatal(err)
	}
	if len(f.repo.hashes) != 0 {
		t.Fatalf("looked up %v", f.repo.hashes)
	}
}

func TestCreateTransactionFindsARowSavedBeforeRefs(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	payee := uuid.New()
	f.repo.existing = &model.Transaction{ID: uuid.New(), PayeeID: &payee, CreatedAt: time.Now().Add(-time.Hour)}
	p := createPayload()
	p.Entities.Ref = "900000000001"

	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created || len(res.TransactionIDs) != 1 || res.TransactionIDs[0] != f.repo.existing.ID {
		t.Fatalf("result %+v", res)
	}
	if f.transactions.got.DedupeHash != nil {
		t.Fatal("created a second transaction")
	}
	if !res.ExistingSince.Equal(f.repo.existing.CreatedAt) {
		t.Fatalf("existing since %v", res.ExistingSince)
	}
}

// cardSource is a card alert's source, as cipher builds it.
func cardSource(kind string, at *time.Time) *model.MessageSource {
	on := time.Date(2026, 11, 10, 0, 0, 0, 0, time.FixedZone("IST", 5*3600+1800))
	return &model.MessageSource{
		Kind: kind, Text: kind + " text", Channel: "CARD", Merchant: "POLICYBAZAAR COM", OccurredOn: &on, OccurredAt: at,
	}
}

func istClock(h, m, sec int) *time.Time {
	at := time.Date(2026, 11, 10, h, m, sec, 0, time.FixedZone("IST", 5*3600+1800))
	return &at
}

func TestCreateTransactionJoinsTheOtherChannelsTransaction(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	payee, existing := uuid.New(), uuid.New()
	f.sources.candidates = []model.SourceMatchCandidate{
		{TransactionID: uuid.New(), OccurredAt: istClock(20, 30, 0)}, // same day, too far apart
		{TransactionID: existing, PayeeID: &payee, OccurredAt: istClock(20, 41, 11), CreatedAt: time.Now().Add(-time.Minute)},
	}
	p := createPayload()
	p.Source = cardSource("SMS", istClock(20, 41, 10))

	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created || !res.Duplicate || len(res.TransactionIDs) != 1 || res.TransactionIDs[0] != existing || res.Learn != nil {
		t.Fatalf("result %+v", res)
	}
	if f.transactions.got.DedupeHash != nil || len(f.predictions.records) != 0 {
		t.Fatal("created a second transaction or prediction")
	}
	if len(f.sources.recordedFor) != 1 || f.sources.recordedFor[0] != existing || f.sources.recorded[0].Kind != "SMS" {
		t.Fatalf("recorded %v", f.sources.recordedFor)
	}
	q := f.sources.queries[0]
	if q.Kind != "SMS" || q.Amount != -450 || q.On.Format(time.DateOnly) != "2026-11-10" || q.Text != "SMS text" {
		t.Fatalf("query %+v", q)
	}
	if f.repo.locks != 1 {
		t.Fatalf("locks %d", f.repo.locks)
	}
}

func TestCreateTransactionKeepsPaymentsMinutesApart(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	f.sources.candidates = []model.SourceMatchCandidate{{TransactionID: uuid.New(), OccurredAt: istClock(20, 38, 0)}}
	p := createPayload()
	p.Source = cardSource("SMS", istClock(20, 41, 10))

	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.Duplicate || res.PossibleDuplicateOf != nil {
		t.Fatalf("result %+v", res)
	}
	if len(f.sources.recordedFor) != 1 || f.sources.recordedFor[0] != res.TransactionIDs[0] {
		t.Fatalf("source saved on %v, want the new transaction", f.sources.recordedFor)
	}
}

func TestCreateTransactionAsksWhenATimeIsMissing(t *testing.T) {
	maybe := uuid.New()
	for name, times := range map[string][2]*time.Time{
		"this message has no time":  {nil, istClock(20, 41, 11)},
		"the other one has no time": {istClock(20, 41, 10), nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
			f.sources.candidates = []model.SourceMatchCandidate{{TransactionID: maybe, OccurredAt: times[1]}}
			p := createPayload()
			p.Source = cardSource("SMS", times[0])

			res, err := f.svc.CreateTransaction(createContext(), p)
			if err != nil {
				t.Fatal(err)
			}
			if res.PossibleDuplicateOf == nil || *res.PossibleDuplicateOf != maybe || res.Created || len(res.TransactionIDs) != 0 {
				t.Fatalf("result %+v", res)
			}
			if f.transactions.got.DedupeHash != nil || len(f.sources.recorded) != 0 {
				t.Fatal("saved something for a message waiting for a person")
			}
		})
	}
}

func TestCreateTransactionGoesByTheRefFirst(t *testing.T) {
	t.Run("the same ref is the same payment, however far apart", func(t *testing.T) {
		f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
		existing := uuid.New()
		f.sources.candidates = []model.SourceMatchCandidate{
			{TransactionID: uuid.New(), OccurredAt: istClock(20, 41, 11), Ref: "999"},
			{TransactionID: existing, OccurredAt: istClock(9, 0, 0), Ref: " 123456 "},
		}
		p := createPayload()
		p.Source = cardSource("SMS", istClock(20, 41, 10))
		p.Source.Ref = "123456"

		res, err := f.svc.CreateTransaction(createContext(), p)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Duplicate || len(res.TransactionIDs) != 1 || res.TransactionIDs[0] != existing {
			t.Fatalf("result %+v", res)
		}
	})
	t.Run("different refs are different payments, however close", func(t *testing.T) {
		f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
		f.sources.candidates = []model.SourceMatchCandidate{{TransactionID: uuid.New(), OccurredAt: nil, Ref: "999"}}
		p := createPayload()
		p.Source = cardSource("SMS", nil)
		p.Source.Ref = "123456"

		res, err := f.svc.CreateTransaction(createContext(), p)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Created || res.Duplicate || res.PossibleDuplicateOf != nil {
			t.Fatalf("result %+v", res)
		}
	})
}

func TestCreateTransactionSaysWhichTransactionItMayRepeat(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	f.sources.candidates = []model.SourceMatchCandidate{
		{TransactionID: uuid.New(), Kind: "EMAIL", PayeeName: "Policybazaar", Date: "2026-11-10"},
	}
	p := createPayload()
	p.Source = cardSource("SMS", nil)

	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	want := "This may be the same payment as Policybazaar, 450.00 on 10 Nov 2026, which was added from an email."
	if !strings.HasPrefix(res.PossibleDuplicateReason, want) {
		t.Fatalf("reason %q", res.PossibleDuplicateReason)
	}
}

func TestCreateTransactionAllowDuplicateSkipsTheMatch(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	f.sources.candidates = []model.SourceMatchCandidate{{TransactionID: uuid.New()}}
	p := createPayload()
	p.Source, p.AllowDuplicate = cardSource("SMS", nil), true

	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || len(f.sources.queries) != 0 {
		t.Fatalf("result %+v, queries %d", res, len(f.sources.queries))
	}
}

func TestCreateTransactionLearnsOnlyWhatItCanTrust(t *testing.T) {
	tests := []struct {
		name       string
		prediction model.MessagePrediction
		learn      bool
	}{
		{"confident prediction", model.MessagePrediction{CategoryName: "food", Confidence: 0.9, Source: model.MessagePredictionPredictor}, true},
		{"unsure prediction", model.MessagePrediction{CategoryName: "food", Confidence: 0.45, Source: model.MessagePredictionPredictor}, false},
		{"catch-all category", model.MessagePrediction{CategoryName: "Uncategorized", Confidence: 0.95, Source: model.MessagePredictionPredictor}, false},
		{"known merchant", model.MessagePrediction{CategoryName: "food", Confidence: 0.8, Source: model.MessagePredictionMemory}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := learnable(tt.prediction); got != tt.learn {
				t.Fatalf("learnable = %v, want %v", got, tt.learn)
			}
		})
	}

	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	p := createPayload()
	p.Prediction.Confidence = 0.45
	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || res.Learn != nil || len(f.sources.recorded) != 1 {
		t.Fatalf("result %+v, sources %d: the source is saved even when nothing is learned", res, len(f.sources.recorded))
	}
}

func TestCreateTransactionRecordsWhatEachStepSaid(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	p := createPayload()
	verified, payeeSure, checked := 0.97, 0.6, 0.91
	p.Message = model.ReceivedMessage{Source: "sms", ExternalID: "m1"}
	p.Verdict = model.MessageVerdict{Type: "debit", Confidence: &checked, Model: "jev"}
	p.Entities.Merchant, p.Entities.VerifiedConfidence, p.Entities.VerifiedBy = "POLICYBAZAAR COM", &verified, "jev"
	p.Prediction.PayeeName, p.Prediction.PayeeConfidence = "PolicyBazaar", &payeeSure
	p.Prediction.Reasoning, p.Prediction.Model = "Insurance premium.", "haiku"

	if _, err := f.svc.CreateTransaction(createContext(), p); err != nil {
		t.Fatal(err)
	}
	r := f.predictions.records[0]
	if *r.ExtractedPayee != "POLICYBAZAAR COM" || *r.AccountConfidence != 97 || *r.PayeeConfidence != 60 ||
		*r.CategoryConfidence != 90 || *r.LLMReasoning != "Insurance premium." {
		t.Fatalf("record %+v", r)
	}
	var trail struct {
		MessageSource          string `json:"messageSource"`
		Check, Verify, Predict map[string]any
	}
	if err := json.Unmarshal(r.Metadata, &trail); err != nil {
		t.Fatal(err)
	}
	if trail.MessageSource != "sms" || trail.Check["model"] != "jev" || trail.Verify["confidence"] != 0.97 ||
		trail.Predict["model"] != "haiku" {
		t.Fatalf("metadata %s", r.Metadata)
	}
}

func TestCreateTransactionWithoutAVerifyScoreLeavesAccountConfidenceEmpty(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	if _, err := f.svc.CreateTransaction(createContext(), createPayload()); err != nil {
		t.Fatal(err)
	}
	if f.predictions.records[0].AccountConfidence != nil {
		t.Fatal("account confidence without a verify score")
	}
}

func TestLearnTransactionConfirmedStampsLearned(t *testing.T) {
	f := newCreateFixture(nil, true)
	f.sources.key = &model.LookupKey{Channel: "CARD", Merchant: "POLICYBAZAAR COM"}
	p := learnPayload()
	p.Source, p.Confirmed = nil, true
	if err := f.svc.LearnTransaction(createContext(), p); err != nil {
		t.Fatal(err)
	}
	if len(f.predRepo.marked) != 1 || f.predRepo.marked[0] != p.TransactionID {
		t.Fatalf("marked %v", f.predRepo.marked)
	}
}

func TestCreateTransactionAsksAboutOneAddedByHand(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	hand := uuid.New()
	f.sources.unsourced = []model.UnsourcedMatch{{TransactionID: hand, Date: "2026-11-07", PayeeName: "Swiggy", Amount: -449.60}}

	res, err := f.svc.CreateTransaction(createContext(), createPayload())
	if err != nil {
		t.Fatal(err)
	}
	if res.PossibleDuplicateOf == nil || *res.PossibleDuplicateOf != hand || res.Created || len(res.TransactionIDs) != 0 {
		t.Fatalf("result %+v", res)
	}
	if !strings.Contains(res.PossibleDuplicateReason, "Swiggy, -449.60 on 7 Nov 2026") {
		t.Fatalf("reason %q", res.PossibleDuplicateReason)
	}
	if f.transactions.got.DedupeHash != nil || len(f.sources.recorded) != 0 {
		t.Fatal("saved something for a message waiting for a person")
	}
	q := f.sources.handQueries[0]
	if q.Amount != -450 || q.On.Format(time.DateOnly) != "2026-11-08" || f.sources.handDays != 2 {
		t.Fatalf("query %+v, days %d", q, f.sources.handDays)
	}
}

func TestCreateTransactionAllowDuplicateSkipsTheHandCheck(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	f.sources.unsourced = []model.UnsourcedMatch{{TransactionID: uuid.New(), Date: "2026-11-08"}}
	p := createPayload()
	p.AllowDuplicate = true

	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created || len(f.sources.handQueries) != 0 {
		t.Fatalf("result %+v, hand queries %d", res, len(f.sources.handQueries))
	}
}

func TestCreateTransactionWithoutADateSkipsTheHandCheck(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	f.sources.unsourced = []model.UnsourcedMatch{{TransactionID: uuid.New()}}
	p := createPayload()
	p.Entities.Date = time.Time{}

	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if res.PossibleDuplicateOf != nil || len(f.sources.handQueries) != 0 {
		t.Fatalf("result %+v", res)
	}
}

// K1: an alias to Ready to Assign or a hidden category names a category the
// budget's assignable list doesn't have. The message goes to Review instead
// of failing every attempt.
func TestCreateTransactionParksACategoryThatCantBeUsed(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	p := createPayload()
	hidden := uuid.New()
	p.Prediction.CategoryID = &hidden
	p.Prediction.CategoryName = "Inflow: Ready to Assign"
	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if res.UnknownCategory == nil || *res.UnknownCategory != "Inflow: Ready to Assign" || len(res.TransactionIDs) != 0 {
		t.Fatalf("res = %+v", res)
	}
}

// K8: the prediction's category id wins over its name.
func TestCreateTransactionUsesThePredictionsCategoryID(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	p := createPayload()
	p.Prediction.CategoryID = &f.categoryID
	p.Prediction.CategoryName = "a renamed category"
	if _, err := f.svc.CreateTransaction(createContext(), p); err != nil {
		t.Fatal(err)
	}
	if got := f.transactions.got.CategoryID; got == nil || *got != f.categoryID {
		t.Fatalf("category = %v, want %s", got, f.categoryID)
	}
}

// K8: a name two categories share is no answer.
func TestCategoryNamedRefusesASharedName(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	categories := []model.CategorySimplified{{ID: a, Name: "Misc"}, {ID: b, Name: "misc"}}
	if id, ok, _ := categoryNamed(categories, "Misc"); !ok || id != a {
		t.Fatalf("exact spelling: %s %v", id, ok)
	}
	if _, ok, _ := categoryNamed(categories, "MISC"); ok {
		t.Fatal("two categories match ignoring case; neither should be picked")
	}
	if _, ok, _ := categoryNamed(append(categories, model.CategorySimplified{ID: uuid.New(), Name: "Misc"}), "Misc"); ok {
		t.Fatal("two categories share the exact name; neither should be picked")
	}
}

// K3: an amount in another currency isn't booked as rupees.
func TestCreateTransactionParksAForeignCurrency(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	p := createPayload()
	p.Entities.Currency = "dollars"
	if result, err := f.svc.CreateTransaction(createContext(), p); err != nil || result.ForeignCurrency == nil || f.transactions.got.AccountID != nil {
		t.Fatalf("lost currency: %+v %v", result, err)
	}
	p.Entities.Currency = ""
	p.Source.Currency = "USD"
	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if res.ForeignCurrency == nil || *res.ForeignCurrency != "USD" || f.transactions.got.AccountID != nil {
		t.Fatalf("res = %+v, created %+v", res, f.transactions.got)
	}

	p.AllowForeignCurrency = true // an old Continue request already in the queue
	if res, err := f.svc.CreateTransaction(createContext(), p); err != nil || res.ForeignCurrency == nil || f.transactions.got.AccountID != nil {
		t.Fatalf("legacy Continue: res = %+v, err = %v", res, err)
	}

	p = createPayload()
	p.Source.Currency = "INR"
	if res, err := f.svc.CreateTransaction(createContext(), p); err != nil || res.ForeignCurrency != nil {
		t.Fatalf("INR: res = %+v, err = %v", res, err)
	}
}

// K6: an email whose sender couldn't be authenticated isn't booked, and once
// a person lets it through it still teaches no alias.
func TestCreateTransactionParksAnUnverifiedSender(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	p := createPayload()
	no := false
	p.Message.Source, p.Message.Sender, p.Message.SenderVerified = "email", "alerts@bank.example", &no
	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil {
		t.Fatal(err)
	}
	if res.UnverifiedSender == nil || f.transactions.got.AccountID != nil {
		t.Fatalf("res = %+v, created %+v", res, f.transactions.got)
	}

	p.AllowUnverifiedSender = true
	res, err = f.svc.CreateTransaction(createContext(), p)
	if err != nil || res.UnverifiedSender != nil || len(res.TransactionIDs) != 1 {
		t.Fatalf("allowed: res = %+v, err = %v", res, err)
	}
	if res.Learn != nil {
		t.Fatalf("learned from an unverified sender: %+v", res.Learn)
	}

	yes := true
	p = createPayload()
	p.Message.SenderVerified = &yes
	if res, err := f.svc.CreateTransaction(createContext(), p); err != nil || res.UnverifiedSender != nil || res.Learn == nil {
		t.Fatalf("verified: res = %+v, err = %v", res, err)
	}
}

func (f *createSources) FindTransferByRef(_ context.Context, q model.SourceMatchQuery, ref string, days int) (*model.SourceMatchCandidate, error) {
	return f.transfer, nil
}

func TestLateTransferAlert(t *testing.T) {
	f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
	existing := uuid.New()
	f.sources.transfer = &model.SourceMatchCandidate{TransactionID: existing, CreatedAt: time.Now()}
	p := createPayload()
	p.Source = cardSource("SMS", istClock(20, 41, 10))
	p.Source.Ref, p.Source.Amount, p.Source.Direction = "123456", "450.00", "DEBIT"
	res, err := f.svc.CreateTransaction(createContext(), p)
	if err != nil || res.Created || !res.Duplicate || len(res.TransactionIDs) != 1 || res.TransactionIDs[0] != existing || res.Learn != nil || len(f.sources.recordedFor) != 1 || f.sources.recordedFor[0] != existing {
		t.Fatalf("late alert result %+v, recorded %v, error %v", res, f.sources.recordedFor, err)
	}
}

// GetById finds only existing, like the repo.
func (f *createTransactionRepo) GetById(_ context.Context, _ uuid.UUID, id uuid.UUID) (*model.Transaction, error) {
	if f.existing == nil || f.existing.ID != id {
		return nil, repository.ErrNotFound
	}
	return f.existing, nil
}

// "Same payment" in Review records the message on that payment. If the payment
// was deleted since, the message makes its own transaction.
func TestCreateTransactionForThePaymentChosenInReview(t *testing.T) {
	payee, payment := uuid.New(), uuid.New()
	for name, tc := range map[string]struct {
		existing *model.Transaction
		same     bool
	}{
		"there":         {&model.Transaction{ID: payment, PayeeID: &payee, Amount: -450}, true},
		"rounded bill":  {&model.Transaction{ID: payment, PayeeID: &payee, Amount: -449.60}, true},
		"deleted":       {&model.Transaction{ID: payment, PayeeID: &payee, Amount: -450, Deleted: true}, false},
		"gone for good": {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newCreateFixture(&model.Account{ID: uuid.New()}, true)
			f.repo.existing = tc.existing
			var originalAmount float64
			if tc.existing != nil {
				originalAmount = tc.existing.Amount
			}
			p := createPayload()
			p.SameAs = &payment
			p.Source.Amount = "450.00"
			res, err := f.svc.CreateTransaction(createContext(), p)
			if err != nil || len(res.TransactionIDs) != 1 {
				t.Fatalf("res = %+v, err = %v", res, err)
			}
			if same := res.TransactionIDs[0] == payment; same != tc.same || res.Created == tc.same {
				t.Fatalf("res = %+v, want the same payment: %v", res, tc.same)
			}
			if len(f.sources.recordedFor) != 1 || f.sources.recordedFor[0] != res.TransactionIDs[0] {
				t.Fatalf("recorded for %v", f.sources.recordedFor)
			}
			if tc.same && (f.repo.existing.Amount != originalAmount || f.sources.recorded[0].Amount != "450.00") {
				t.Error("lost the original payment amount or the bank amount")
			}
		})
	}
}
