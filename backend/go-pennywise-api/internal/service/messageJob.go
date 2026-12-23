package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// MessageJobService writes what cipher decided about a message: the
// message pipeline's last steps, run by the job worker. The budget is in ctx.
type MessageJobService interface {
	// CreateTransaction creates the transaction and its cipher prediction for
	// a classified message and tells the budget's clients. Its result says what
	// to learn from it.
	//
	// Runs at least once, so it must be safe to repeat. A message naming no
	// account of the budget comes back with UnknownAccount set and nothing
	// created. Returns CodeAccountLookupFailed or CodeCategoryLookupFailed when
	// they can't be looked up (or a chosen one isn't the budget's),
	// CodeCategoryLookupFailed for a category name the budget lacks, and
	// CodeTransactionCreateFailed or CodePayeeCreateFailed otherwise.
	CreateTransaction(ctx context.Context, p model.TransactionCreatePayload) (model.TransactionCreateResult, error)

	// LearnTransaction teaches the lookup step who a transaction was. Safe to
	// repeat. Returns CodeTransactionLearnFailed.
	LearnTransaction(ctx context.Context, p model.TransactionLearnPayload) error

	// RecordReport saves how a message's run ended, from its pipeline.report
	// job: the message's first report creates its inbound_messages row, a later
	// one moves it out of processing. Only the current report may queue learning.
	RecordReport(ctx context.Context, reportJobID uuid.UUID, reportedAt time.Time, p model.PipelineReportPayload) (bool, error)
}

// MessageJobDeps are what the methods need. CreateTransactionActivity and
// PipelineStatusActivity use the same ones for the Temporal pipeline.
type MessageJobDeps struct {
	Transactions TransactionService
	Payees       PayeeService
	Predictions  PredictionService
	Websocket    WebsocketService
	Push         PushNotificationService
	DBTxn        repository.DBTxn

	TransactionRepo     repository.TransactionRepository
	Accounts            repository.AccountRepository
	Categories          repository.CategoryRepository
	CounterpartyAliases repository.CounterpartyAliasRepository
	TransactionSources  repository.TransactionSourceRepository
	CipherPredictions   repository.CipherPredictionRepository
	InboundMessages     repository.InboundMessageRepository
}

type messageJobService struct {
	deps MessageJobDeps
}

func NewMessageJobService(deps MessageJobDeps) MessageJobService {
	return &messageJobService{deps: deps}
}

// createTransactionTimeout limits the database work of creating a transaction,
// the same as transactionService.Create.
const createTransactionTimeout = 30 * time.Second

// CreateTransaction implements [MessageJobService]. The transaction and its
// cipher prediction are saved together. A retried job finds the transaction by
// its dedupe hash and adds nothing.
func (s *messageJobService) CreateTransaction(
	ctx context.Context,
	p model.TransactionCreatePayload,
) (model.TransactionCreateResult, error) {
	var result model.TransactionCreateResult
	budgetID := utils.MustBudgetID(ctx)

	account, err := s.account(ctx, budgetID, p)
	if err != nil {
		return result, err
	}
	if account == nil {
		named := p.Entities.Account
		result.UnknownAccount = &named
		return result, nil
	}
	byPerson := p.Prediction.Source == model.MessagePredictionPerson
	if p.Message.UnverifiedEmail() && !byPerson && !p.AllowUnverifiedSender {
		from := p.Message.Sender
		result.UnverifiedSender = &from
		return result, nil
	}
	if cur := foreignCurrency(p); cur != "" && !byPerson && !p.AllowForeignCurrency {
		result.ForeignCurrency = &cur
		return result, nil
	}
	categoryID, ok, err := s.chosenCategory(ctx, budgetID, p)
	if err != nil {
		return result, err
	}
	if !ok {
		named := p.Prediction.CategoryName
		result.UnknownCategory = &named
		return result, nil
	}

	text := p.Message.Body
	if p.Source != nil {
		text = p.Source.Text
	}
	amount := signedAmount(p)
	date := p.Entities.Date.Format("2006-01-02")

	// The whole text is in the older hash, so the same payment's email and SMS
	// differ. A bank reference is the same in both.
	textHash := utils.Hash(account.ID.String() + date + fmt.Sprintf("%.2f", amount) + text)
	hash := textHash
	// The signed amount is in the ref hash: a ref read wrongly (a helpline
	// number, a short auth code) can repeat across payments, and two payments
	// with one ref but different amounts aren't one payment. Rows saved
	// before held the ref alone; one of those counts only for the same amount.
	var legacyRefHash string
	if ref := strings.ToUpper(strings.TrimSpace(p.Entities.Ref)); ref != "" {
		hash = utils.Hash(account.ID.String() + "|ref|" + ref + "|" + fmt.Sprintf("%.2f", amount))
		legacyRefHash = utils.Hash(account.ID.String() + "|ref|" + ref)
	}

	var (
		txn      *model.Transaction
		created  bool
		matched  bool // another channel's message already created it
		possible *uuid.UUID
		reason   string // why possible may be this payment
	)
	txCtx, cancel := context.WithTimeout(ctx, createTransactionTimeout)
	defer cancel()
	err = s.deps.DBTxn.Do(txCtx, func(ctx context.Context) error {
		txn, created, matched, possible, reason = nil, false, false, nil, "" // the transaction may run again
		// The email and SMS of one payment can arrive together, so only one
		// of them looks for the other's transaction at a time.
		if err := s.deps.TransactionRepo.LockForDedupe(ctx, budgetID, account.ID, amount); err != nil {
			return err
		}
		if p.SameAs != nil {
			// A person said so in Review. If it was deleted since, the message
			// is treated like any other.
			same, err := s.deps.TransactionRepo.GetById(ctx, budgetID, *p.SameAs)
			if err != nil && !errors.Is(err, repository.ErrNotFound) {
				return errs.Wrap(errs.CodeTransactionLookupFailed, "get the payment chosen in Review", err)
			}
			if err == nil && !same.Deleted {
				txn, matched = same, true
				return s.recordSource(ctx, budgetID, txn.ID, p)
			}
		}
		if hash != textHash {
			// A transaction saved before refs were read has only the text hash,
			// and importing that email again must still find it.
			existing, err := s.deps.TransactionRepo.FindByDedupeHash(ctx, budgetID, textHash)
			if err != nil {
				return err
			}
			if existing != nil {
				txn = existing
				return s.recordSource(ctx, budgetID, txn.ID, p)
			}
			existing, err = s.deps.TransactionRepo.FindByDedupeHash(ctx, budgetID, legacyRefHash)
			if err != nil {
				return err
			}
			if existing != nil && math.Abs(existing.Amount-amount) < 0.005 {
				txn = existing
				return s.recordSource(ctx, budgetID, txn.ID, p)
			}
		}
		if !p.AllowDuplicate {
			match, maybe, err := s.otherChannelMatch(ctx, budgetID, account.ID, amount, p)
			if err != nil {
				return err
			}
			if match != nil {
				txn, matched = match, true
				return s.recordSource(ctx, budgetID, txn.ID, p)
			}
			if maybe != nil {
				possible, reason = &maybe.TransactionID, otherChannelReason(*maybe, amount)
				return nil
			}
			// One added by hand or from a statement has no message to compare
			// with, so it can't be sure either: a person decides.
			hand, err := s.unsourcedMatch(ctx, budgetID, account.ID, amount, p)
			if err != nil {
				return err
			}
			if hand != nil {
				possible, reason = &hand.TransactionID, unsourcedReason(*hand, amount)
				return nil
			}
		}
		payeeID, err := s.payeeID(ctx, p.Prediction.PayeeName)
		if err != nil {
			return err
		}
		// A person's choice in Review is theirs, like a transaction they added.
		status := model.TransactionStatusUnapproved
		if byPerson {
			status = model.TransactionStatusManual
		}
		if !byPerson {
			ctx = WithAuditSource(ctx, "INGEST")
		}
		txn, created, err = s.deps.Transactions.CreateDeduped(ctx, model.Transaction{
			BudgetID:    budgetID,
			AccountID:   &account.ID,
			PayeeID:     &payeeID,
			CategoryID:  &categoryID,
			Amount:      amount,
			Date:        model.Date(date),
			Status:      status,
			DedupeHash:  &hash,
			RawBankText: &text,
		})
		if err != nil {
			return err
		}
		// Nothing was predicted for a person's choice, so there's nothing to review.
		if created && !byPerson {
			if _, err := s.deps.Predictions.CreateCipherPrediction(ctx, cipherPrediction(budgetID, txn, p, text, amount)); err != nil {
				return err
			}
		}
		// Saved with the transaction, so the other channel's message finds it.
		return s.recordSource(ctx, budgetID, txn.ID, p)
	})
	if err != nil {
		return result, err
	}
	if possible != nil {
		result.PossibleDuplicateOf = possible
		result.PossibleDuplicateReason = reason
		logger.Logger(ctx).Info("message may be a payment already added from another channel",
			"transactionId", *possible, "messageId", p.Message.ExternalID)
		return result, nil
	}
	if txn == nil {
		return result, errs.New(errs.CodeTransactionNotCreated, "no transaction was created")
	}
	result.TransactionIDs = []uuid.UUID{txn.ID}
	result.Created = created
	result.Duplicate = matched
	if !created {
		result.ExistingSince = txn.CreatedAt
		logger.Logger(ctx).Info("transaction already exists, nothing added",
			"transactionId", txn.ID, "existingSince", txn.CreatedAt, "messageId", p.Message.ExternalID,
			"otherChannel", matched)
	}
	// Also set when the row was already there: a retry after the transaction
	// was saved still has to queue this. LearnTransaction makes repeating it
	// safe. A message matched to another channel's transaction teaches nothing
	// that one didn't.
	// An unverified sender a person let through is still not learned from:
	// they said the payment is real, not what it should teach.
	if p.Source != nil && txn.PayeeID != nil && !matched && !p.Message.UnverifiedEmail() &&
		(byPerson || learnable(p.Prediction)) {
		source := *p.Source
		source.SMSOrigin = p.Message.SMSOrigin
		result.Learn = &model.TransactionLearnPayload{
			TransactionID: txn.ID,
			PayeeID:       *txn.PayeeID,
			CategoryID:    txn.CategoryID,
			Source:        &source,
			// A person's choice replaces what the alias says.
			Confirmed: byPerson,
		}
	}
	if created {
		s.notifyCreated(ctx, budgetID, *txn)
	}
	return result, nil
}

// otherChannelWindow is how far apart an email and an SMS can say one payment
// happened. Banks send both within seconds, with the time to the second.
const otherChannelWindow = 2 * time.Minute

// minLearnConfidence is how sure a prediction must be to become an alias
// before a person has looked at it.
const minLearnConfidence = 0.8

// learnable reports whether a prediction is good enough to learn from on its
// own. Anything else is learned once the user approves or edits it.
func learnable(prediction model.MessagePrediction) bool {
	if model.IsUncategorized(prediction.CategoryName) {
		return false
	}
	return prediction.Source == model.MessagePredictionMemory || prediction.Confidence >= minLearnConfidence
}

// unsourcedWindowDays is how far apart a message and a transaction added
// without one can be dated and still be one payment: a payment made late at
// night, or entered a day later.
const unsourcedWindowDays = 2

// unsourcedMatch finds a transaction on the account for the same amount,
// within unsourcedWindowDays of the message's date, that no email or SMS
// created: added by hand or from a statement. A mailbox backfill re-reading
// old emails would otherwise add those payments again.
func (s *messageJobService) unsourcedMatch(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	amount float64,
	p model.TransactionCreatePayload,
) (*model.UnsourcedMatch, error) {
	on := p.Entities.Date
	if p.Source != nil && p.Source.OccurredOn != nil {
		on = *p.Source.OccurredOn
	}
	if on.IsZero() {
		return nil, nil
	}
	found, err := s.deps.TransactionSources.FindUnsourced(ctx, model.SourceMatchQuery{
		BudgetID: budgetID, AccountID: accountID, Amount: amount, On: on,
	}, unsourcedWindowDays)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// unsourcedReason tells the reviewer which transaction this message may repeat.
func unsourcedReason(m model.UnsourcedMatch, amount float64) string {
	what := m.PayeeName
	if what == "" {
		what = "a transaction"
	}
	day := m.Date
	if d, err := time.Parse(time.DateOnly, m.Date); err == nil {
		day = d.Format("2 Jan 2006")
	}
	return fmt.Sprintf(
		"This may be the same payment as %s, %.2f on %s, which was added by hand or from a statement. "+
			"Continue adds it as a new transaction.", what, amount, day)
}

// otherChannelMatch finds the transaction another channel's message already
// created for this payment. Two messages giving different bank references are
// different payments, and the same reference is the same one. Without both,
// it goes by account, amount and the time each message gives (card alerts
// have no reference). When a time is missing it can't be sure, and returns the
// transaction as maybe instead.
func (s *messageJobService) otherChannelMatch(
	ctx context.Context,
	budgetID, accountID uuid.UUID,
	amount float64,
	p model.TransactionCreatePayload,
) (match *model.Transaction, maybe *model.SourceMatchCandidate, err error) {
	src := p.Source
	if src == nil || (src.Kind != "EMAIL" && src.Kind != "SMS") {
		return nil, nil, nil
	}
	on := p.Entities.Date
	if src.OccurredOn != nil {
		on = *src.OccurredOn
	}
	if on.IsZero() {
		return nil, nil, nil
	}
	q := model.SourceMatchQuery{
		BudgetID: budgetID, AccountID: accountID, Amount: amount, Kind: src.Kind, On: on, Text: src.Text,
	}
	// Only a reference read from the alert itself can identify a generated transfer leg.
	bankAmount, parseErr := strconv.ParseFloat(src.Amount, 64)
	if ref := normalRef(src.Ref); len(ref) >= 6 && !p.Message.UnverifiedEmail() &&
		parseErr == nil && bankAmount == math.Abs(amount) && (src.Currency == "" || src.Currency == "INR") &&
		((amount < 0 && src.Direction == "DEBIT") || (amount > 0 && src.Direction == "CREDIT")) {
		c, err := s.deps.TransactionSources.FindTransferByRef(ctx, q, ref, unsourcedWindowDays)
		if err != nil {
			return nil, nil, err
		}
		if c != nil {
			return &model.Transaction{ID: c.TransactionID, BudgetID: budgetID, CreatedAt: c.CreatedAt}, nil, nil
		}
	}
	candidates, err := s.deps.TransactionSources.FindCrossChannel(ctx, q)
	if err != nil {
		return nil, nil, err
	}
	ref := normalRef(src.Ref)
	if ref == "" {
		ref = normalRef(p.Entities.Ref)
	}
	var (
		best    *model.SourceMatchCandidate
		bestGap time.Duration
	)
	for i := range candidates {
		c := &candidates[i]
		if theirs := normalRef(c.Ref); ref != "" && theirs != "" {
			if theirs == ref {
				best, bestGap = c, 0
				break
			}
			continue
		}
		if src.OccurredAt == nil || c.OccurredAt == nil {
			if maybe == nil {
				maybe = c
			}
			continue
		}
		gap := src.OccurredAt.Sub(*c.OccurredAt)
		if gap < 0 {
			gap = -gap
		}
		if gap <= otherChannelWindow && (best == nil || gap < bestGap) {
			best, bestGap = c, gap
		}
	}
	if best != nil {
		return &model.Transaction{
			ID: best.TransactionID, BudgetID: budgetID, PayeeID: best.PayeeID, CategoryID: best.CategoryID,
			CreatedAt: best.CreatedAt,
		}, nil, nil
	}
	return nil, maybe, nil
}

func normalRef(ref string) string {
	return strings.ToUpper(strings.TrimSpace(ref))
}

// otherChannelReason tells the reviewer which transaction this message may
// repeat, and why it couldn't tell.
func otherChannelReason(c model.SourceMatchCandidate, amount float64) string {
	what := c.PayeeName
	if what == "" {
		what = "a transaction"
	}
	day := c.Date
	if d, err := time.Parse(time.DateOnly, c.Date); err == nil {
		day = d.Format("2 Jan 2006")
	}
	from := "another message"
	switch c.Kind {
	case "EMAIL":
		from = "an email"
	case "SMS":
		from = "an SMS"
	}
	return fmt.Sprintf(
		"This may be the same payment as %s, %.2f on %s, which was added from %s. "+
			"One of the two messages gives no time, so they can't be compared. "+
			"Continue adds it as a new transaction.", what, math.Abs(amount), day, from)
}

// recordSource saves the message the transaction came from. A transaction
// keeps one message per kind; saving the same one again changes nothing.
func (s *messageJobService) recordSource(
	ctx context.Context,
	budgetID, transactionID uuid.UUID,
	p model.TransactionCreatePayload,
) error {
	if p.Source == nil || p.Source.Kind == "" {
		return nil
	}
	source := *p.Source
	source.SMSOrigin = p.Message.SMSOrigin
	source.MailAccount = p.Message.MailAccount
	_, err := s.deps.TransactionSources.RecordFromPipeline(ctx, budgetID, transactionID, source)
	return err
}

// LearnTransaction implements [MessageJobService].
func (s *messageJobService) LearnTransaction(ctx context.Context, p model.TransactionLearnPayload) error {
	budgetID := utils.MustBudgetID(ctx)
	var err error
	if p.Confirmed {
		err = s.confirmAlias(ctx, budgetID, p)
	} else if p.Source != nil {
		err = s.deps.DBTxn.Do(ctx, func(ctx context.Context) error {
			return s.learnFromSource(ctx, budgetID, p)
		})
	}
	if err != nil {
		return errs.Wrap(errs.CodeTransactionLearnFailed, "learn from transaction", err)
	}
	return nil
}

// confirmAlias applies what the user decided to the transaction's merchant.
func (s *messageJobService) confirmAlias(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.TransactionLearnPayload,
) error {
	key, err := s.deps.TransactionSources.LookupKey(ctx, budgetID, p.TransactionID)
	if err != nil || key == nil {
		return err
	}
	if err := s.deps.CounterpartyAliases.Confirm(ctx, model.CounterpartyAliasConfirm{
		BudgetID:   budgetID,
		Channel:    key.Channel,
		Merchant:   key.Merchant,
		PayeeID:    p.PayeeID,
		CategoryID: p.CategoryID,
		Split:      p.Split,
	}); err != nil {
		return err
	}
	if err := s.deps.CipherPredictions.MarkLearned(ctx, budgetID, p.TransactionID); err != nil &&
		!errors.Is(err, repository.ErrNotFound) {
		return err
	}
	logger.Logger(ctx).Info("alias confirmed", "transactionId", p.TransactionID, "channel", key.Channel, "merchant", key.Merchant)
	return nil
}

// learnFromSource teaches the lookup step who the transaction's merchant was.
// The prediction's learned_at is claimed first, so a retry doesn't count the
// merchant twice.
func (s *messageJobService) learnFromSource(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.TransactionLearnPayload,
) error {
	// Creating the transaction saves its source now. Jobs queued before that
	// still carry it, and saving it twice changes nothing.
	if p.Source.Kind != "" {
		if _, err := s.deps.TransactionSources.RecordFromPipeline(ctx, budgetID, p.TransactionID, *p.Source); err != nil {
			return err
		}
	}
	if p.Source.Channel == "" || p.Source.Merchant == "" {
		return nil
	}
	first, err := s.deps.CipherPredictions.ClaimLearning(ctx, budgetID, p.TransactionID)
	if err != nil || !first {
		return err
	}
	return s.deps.CounterpartyAliases.Learn(ctx, model.CounterpartyAliasLearn{
		BudgetID:   budgetID,
		Channel:    p.Source.Channel,
		Merchant:   p.Source.Merchant,
		PayeeID:    p.PayeeID,
		CategoryID: p.CategoryID,
	})
}

// account is the account a person chose for the message, else the one whose
// number ends in the digits the message names. Nil when none does.
func (s *messageJobService) account(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
) (*model.Account, error) {
	if p.AccountID != nil {
		account, err := s.deps.Accounts.GetById(ctx, budgetID, *p.AccountID)
		if err != nil {
			return nil, errs.Wrap(errs.CodeAccountLookupFailed, "get chosen account", err)
		}
		if account == nil || account.Deleted {
			return nil, errs.New(errs.CodeAccountLookupFailed, "the chosen account isn't in this budget")
		}
		return account, nil
	}
	suffix := utils.CleanAccountString(p.Entities.Account)
	account, err := s.deps.Accounts.GetBySuffix(ctx, budgetID, suffix)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil // an unknown account: parked for review, not retried
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeAccountLookupFailed, "find account", err)
	}
	return account, nil
}

// foreignCurrency is the currency the message gave its amount in, when that
// isn't the budget's. Blank when it's the budget's or the message didn't say.
func foreignCurrency(p model.TransactionCreatePayload) string {
	// The normalized source only preserves ISO codes. An explicit
	// symbol or an unrecognized currency in the original extraction
	// must not silently become an INR amount.
	values := []string{p.Entities.Currency}
	if p.Source != nil {
		values = append(values, p.Source.Currency)
	}
	for _, value := range values {
		cur := strings.ToUpper(strings.TrimSpace(value))
		switch cur {
		case "", model.BudgetCurrency, "RS", "RS.", "₹", "RUPEE", "RUPEES":
			continue
		}
		return cur
	}
	return ""
}

// chosenCategory is the category a person chose, else the one the prediction
// matched, else the one it names. ok is false when that isn't a category a
// transaction can be filed under: hidden, deleted, Ready to Assign, or a name
// that more than one category has. The message then goes to Review.
func (s *messageJobService) chosenCategory(
	ctx context.Context,
	budgetID uuid.UUID,
	p model.TransactionCreatePayload,
) (id uuid.UUID, ok bool, err error) {
	categories, err := s.deps.Categories.GetAllSimplified(ctx, budgetID)
	if err != nil {
		return uuid.Nil, false, errs.Wrap(errs.CodeCategoryLookupFailed, "list categories", err)
	}
	want := p.CategoryID
	if want == nil {
		want = p.Prediction.CategoryID
	}
	if want != nil {
		for _, category := range categories {
			if category.ID == *want {
				return category.ID, true, nil
			}
		}
		return uuid.Nil, false, nil
	}
	return categoryNamed(categories, p.Prediction.CategoryName)
}

// categoryNamed finds the one category with name: the exact spelling first,
// then ignoring case. Two with the name is no answer, not the first one.
func categoryNamed(categories []model.CategorySimplified, name string) (uuid.UUID, bool, error) {
	name = strings.TrimSpace(name)
	for _, sameCase := range []bool{true, false} {
		var found []uuid.UUID
		for _, category := range categories {
			n := strings.TrimSpace(category.Name)
			if (sameCase && n == name) || (!sameCase && strings.EqualFold(n, name)) {
				found = append(found, category.ID)
			}
		}
		if len(found) == 1 {
			return found[0], true, nil
		}
		if len(found) > 1 {
			return uuid.Nil, false, nil
		}
	}
	return uuid.Nil, false, nil
}

// payeeID finds the payee by name, or creates it.
func (s *messageJobService) payeeID(ctx context.Context, name string) (uuid.UUID, error) {
	if name == "" {
		name = "Unknown Payee"
	}
	found, err := s.deps.Payees.Search(ctx, name)
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodePayeeLookupFailed, "search payees", err)
	}
	for _, payee := range found {
		if strings.EqualFold(payee.Name, name) {
			return payee.ID, nil
		}
	}
	created, err := s.deps.Payees.Create(ctx, model.Payee{Name: name})
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodePayeeCreateFailed, "create payee", err)
	}
	return created.ID, nil
}

// signedAmount uses the check step's debit or credit for the sign, in case the
// extraction got it wrong. Outflows are negative.
func signedAmount(p model.TransactionCreatePayload) float64 {
	switch p.Verdict.Type {
	case "debit":
		return -math.Abs(p.Entities.Amount)
	case "credit":
		return math.Abs(p.Entities.Amount)
	}
	return p.Entities.Amount
}

func cipherPrediction(
	budgetID uuid.UUID,
	txn *model.Transaction,
	p model.TransactionCreatePayload,
	text string,
	amount float64,
) model.CipherPredictionRecord {
	source := model.PredictionSourceLLM
	if p.Prediction.Source == model.MessagePredictionMemory {
		source = model.PredictionSourceRule
	}
	categoryConfidence := p.Prediction.Confidence * 100
	payeeConfidence := categoryConfidence
	if c := p.Prediction.PayeeConfidence; c != nil {
		payeeConfidence = *c * 100
	}
	// Verify checks the account against the message with the other details.
	var accountConfidence *float64
	if c := p.Entities.VerifiedConfidence; c != nil {
		accountConfidence = new(*c * 100)
	}
	merchant := p.Entities.Merchant
	var reasoning *string
	if r := strings.TrimSpace(p.Prediction.Reasoning); r != "" {
		reasoning = &r
	}
	return model.CipherPredictionRecord{
		BudgetID:            budgetID,
		TransactionID:       txn.ID,
		EmailText:           &text,
		LLMReasoning:        reasoning,
		Metadata:            predictionTrail(p),
		ExtractedAccount:    &p.Entities.Account,
		ExtractedPayee:      &merchant,
		PredictedPayeeID:    txn.PayeeID,
		PredictedCategoryID: txn.CategoryID,
		AccountConfidence:   accountConfidence,
		PayeeConfidence:     &payeeConfidence,
		CategoryConfidence:  &categoryConfidence,
		Amount:              &amount,
		Source:              source,
	}
}

// predictionTrail is what each step decided and which model decided it, kept in
// the prediction's metadata so a person can see later why it came out as it did.
func predictionTrail(p model.TransactionCreatePayload) json.RawMessage {
	type check struct {
		Type       string   `json:"type,omitempty"`
		Confidence *float64 `json:"confidence,omitempty"`
		Model      string   `json:"model,omitempty"`
	}
	type verify struct {
		Confidence *float64 `json:"confidence,omitempty"`
		Model      string   `json:"model,omitempty"`
		Channel    string   `json:"channel,omitempty"`
		VPA        string   `json:"vpa,omitempty"`
		Ref        string   `json:"ref,omitempty"`
	}
	type predict struct {
		Source          model.MessagePredictionSource `json:"source"`
		Confidence      float64                       `json:"confidence"`
		PayeeConfidence *float64                      `json:"payeeConfidence,omitempty"`
		Model           string                        `json:"model,omitempty"`
	}
	trail, err := json.Marshal(struct {
		MessageSource string  `json:"messageSource,omitempty"`
		MessageID     string  `json:"messageId,omitempty"`
		Check         check   `json:"check"`
		Verify        verify  `json:"verify"`
		Predict       predict `json:"predict"`
	}{
		MessageSource: p.Message.Source,
		MessageID:     p.Message.ExternalID,
		Check:         check{Type: p.Verdict.Type, Confidence: p.Verdict.Confidence, Model: p.Verdict.Model},
		Verify: verify{
			Confidence: p.Entities.VerifiedConfidence, Model: p.Entities.VerifiedBy,
			Channel: p.Entities.Channel, VPA: p.Entities.VPA, Ref: p.Entities.Ref,
		},
		Predict: predict{
			Source: p.Prediction.Source, Confidence: p.Prediction.Confidence,
			PayeeConfidence: p.Prediction.PayeeConfidence, Model: p.Prediction.Model,
		},
	})
	if err != nil {
		return nil
	}
	return trail
}

// notifyCreated runs after the commit. Failures are logged, not returned: the
// transaction exists, and a retry would notify twice.
func (s *messageJobService) notifyCreated(ctx context.Context, budgetID uuid.UUID, txn model.Transaction) {
	created := []model.Transaction{txn}
	if err := s.deps.Websocket.SendNotification(ctx, budgetID, model.EventTransactionCreated, created); err != nil {
		logger.Logger(ctx).Warn("failed to send transaction created notification", "transactionId", txn.ID, "error", err)
	}
	if s.deps.Push != nil {
		s.deps.Push.NotifyTransactionsCreated(ctx, budgetID, created)
	}
}

// RecordReport implements [MessageJobService]. A report the row refuses (it
// wasn't waiting on a run) is logged, not retried: the row is right and the
// report is kept on its job.
func (s *messageJobService) RecordReport(
	ctx context.Context,
	reportJobID uuid.UUID,
	reportedAt time.Time,
	p model.PipelineReportPayload,
) (bool, error) {
	if s.deps.InboundMessages == nil {
		return true, nil
	}
	key := p.Message.Key(utils.MustBudgetID(ctx))
	wrote, err := s.deps.InboundMessages.RecordReport(ctx, model.InboundMessageReport{
		SMSOrigin: p.Message.SMSOrigin, MailAccount: p.Message.MailAccount,
		Key:            key,
		Outcome:        p.Outcome,
		Reason:         p.Reason,
		Review:         p.Review,
		TransactionIDs: p.TransactionIDs,
		ReportJobID:    reportJobID,
		ReportedAt:     reportedAt,
	})
	if err != nil {
		return false, errs.Wrap(errs.CodePipelineReportFailed, "record message outcome", err)
	}
	if wrote {
		return true, nil
	}
	row, err := s.deps.InboundMessages.Get(ctx, key)
	if err != nil {
		return false, errs.Wrap(errs.CodePipelineReportFailed, "read message outcome", err)
	}
	if row.ReportJobID != reportJobID {
		logger.Logger(ctx).Warn("a run reported for a message that wasn't waiting on one",
			"status", row.Status, "outcome", p.Outcome, "reportJobId", reportJobID)
		return false, nil
	}
	return row.Status == model.InboundMessageDone, nil
}
