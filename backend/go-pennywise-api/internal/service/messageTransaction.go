package service

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// dedupedCreator books a transaction once per dedupe hash.
type dedupedCreator interface {
	CreateDeduped(ctx context.Context, txn model.Transaction) (*model.Transaction, bool, error)
}

// MessageTransactions books the transaction a classified message describes.
type MessageTransactions struct {
	refs         messageRefs
	matcher      paymentMatcher
	transactions dedupedCreator
	predictions  PredictionService
	sources      repository.TransactionSourceRepository
	notifier     transactionNotifier
	tx           repository.DBTxn
}

// createTransactionTimeout limits the database work of creating a transaction,
// the same as TransactionWriter.Create.
const createTransactionTimeout = 30 * time.Second

// CreateTransaction creates the transaction and its cipher prediction for a
// classified message and tells the budget's clients. Its result says what to
// learn from it, or why the message needs a person instead.
//
// Runs at least once, so it must be safe to repeat: the transaction and its
// prediction are saved together, and a retried job finds the transaction by its
// dedupe hash and adds nothing. Returns CodeAccountLookupFailed or
// CodeCategoryLookupFailed when they can't be looked up (or a chosen account
// isn't the budget's), and CodeTransactionCreateFailed or CodePayeeCreateFailed
// otherwise.
func (s *MessageTransactions) CreateTransaction(
	ctx context.Context,
	p model.TransactionCreatePayload,
) (model.TransactionCreateResult, error) {
	var result model.TransactionCreateResult
	budgetID := utils.MustBudgetID(ctx)

	account, err := s.refs.account(ctx, budgetID, p)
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
	if cur := foreignCurrency(p); cur != "" && !byPerson {
		result.ForeignCurrency = &cur
		return result, nil
	}
	categoryID, ok, err := s.refs.chosenCategory(ctx, budgetID, p)
	if err != nil {
		return result, err
	}
	if !ok {
		named := p.Prediction.CategoryName
		result.UnknownCategory = &named
		return result, nil
	}

	txn, created, match, err := s.book(ctx, budgetID, account.ID, categoryID, p, byPerson)
	if errors.Is(err, ErrAccountClosed) {
		// Retrying can't help, and the message mustn't be lost: a person decides.
		result.ClosedAccount = closedReason(err)
		return result, nil
	}
	if err != nil {
		return result, err
	}
	if match.possible != nil {
		result.PossibleDuplicateOf = match.possible
		result.PossibleDuplicateReason = match.reason
		logger.Logger(ctx).Info("message may be a payment already added from another channel",
			"transactionId", *match.possible, "messageId", p.Message.ExternalID)
		return result, nil
	}
	if txn == nil {
		return result, errs.New(errs.CodeTransactionNotCreated, "no transaction was created")
	}
	result.TransactionIDs = []uuid.UUID{txn.ID}
	result.Created = created
	result.Duplicate = match.otherChannel
	if !created {
		result.ExistingSince = txn.CreatedAt
		logger.Logger(ctx).Info("transaction already exists, nothing added",
			"transactionId", txn.ID, "existingSince", txn.CreatedAt, "messageId", p.Message.ExternalID,
			"otherChannel", match.otherChannel)
	}
	// A message matched to another channel's transaction teaches nothing that
	// one didn't.
	if !match.otherChannel {
		result.Learn = whatToLearn(txn, p, byPerson)
	}
	if created {
		s.notifier.created(ctx, budgetID, *txn)
	}
	return result, nil
}

// closedReason is ErrAccountClosed for the person who reviews the message.
func closedReason(err error) string {
	reason := "The account is closed"
	if problem, ok := errors.AsType[*errs.Error](err); ok {
		reason = problem.Message
	}
	return reason + ", so reopen it or choose another account or payee."
}

// book saves the transaction and what it came from in one database transaction,
// or returns the match that makes a new one wrong.
func (s *MessageTransactions) book(
	ctx context.Context,
	budgetID, accountID, categoryID uuid.UUID,
	p model.TransactionCreatePayload,
	byPerson bool,
) (txn *model.Transaction, created bool, match paymentMatch, err error) {
	text := p.Message.Body
	if p.Source != nil {
		text = p.Source.Text
	}
	amount := signedAmount(p)
	date := p.Entities.Date.Format("2006-01-02")
	hashes := hashPayment(accountID, date, amount, text, p.Entities.Ref)

	txCtx, cancel := context.WithTimeout(ctx, createTransactionTimeout)
	defer cancel()
	err = s.tx.Do(txCtx, func(ctx context.Context) (err error) {
		created = false // the transaction may run again
		if match, err = s.matcher.find(ctx, budgetID, accountID, amount, hashes, p); err != nil {
			return err
		}
		if txn = match.txn; txn != nil {
			return s.recordSource(ctx, budgetID, txn.ID, p)
		}
		if match.possible != nil {
			return nil
		}
		payeeID, err := s.refs.payeeID(ctx, p.Prediction.PayeeName)
		if err != nil {
			return err
		}
		// A person's choice in Review is theirs, like a transaction they added.
		status := model.TransactionStatusManual
		if !byPerson {
			status = model.TransactionStatusUnapproved
			ctx = WithAuditSource(ctx, "INGEST")
		}
		txn, created, err = s.transactions.CreateDeduped(ctx, model.Transaction{
			BudgetID:    budgetID,
			AccountID:   &accountID,
			PayeeID:     &payeeID,
			CategoryID:  &categoryID,
			Amount:      amount,
			Date:        model.Date(date),
			Status:      status,
			DedupeHash:  &hashes.current,
			RawBankText: &text,
		})
		if err != nil {
			return err
		}
		// Nothing was predicted for a person's choice, so there's nothing to review.
		if created && !byPerson {
			if _, err := s.predictions.CreateCipherPrediction(ctx, cipherPrediction(budgetID, txn, p, text, amount)); err != nil {
				return err
			}
		}
		// Saved with the transaction, so the other channel's message finds it.
		return s.recordSource(ctx, budgetID, txn.ID, p)
	})
	return txn, created, match, err
}

// whatToLearn is the learning to queue for a message's transaction, or nil.
// It's also given when the row was already there: a retry after the transaction
// was saved still has to queue it. LearnTransaction makes repeating it safe.
//
// An unverified sender a person let through is still not learned from: they
// said the payment is real, not what it should teach.
func whatToLearn(txn *model.Transaction, p model.TransactionCreatePayload, byPerson bool) *model.TransactionLearnPayload {
	if p.Source == nil || txn.PayeeID == nil || p.Message.UnverifiedEmail() || !byPerson {
		return nil
	}
	source := *p.Source
	source.SMSOrigin = p.Message.SMSOrigin
	return &model.TransactionLearnPayload{
		TransactionID: txn.ID,
		PayeeID:       *txn.PayeeID,
		CategoryID:    txn.CategoryID,
		Source:        &source,
		Confirmed:     true,
	}
}

// recordSource saves the message the transaction came from. A transaction
// keeps one message per kind; saving the same one again changes nothing.
func (s *MessageTransactions) recordSource(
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
	_, err := s.sources.RecordFromPipeline(ctx, budgetID, transactionID, source)
	return err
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

// transactionNotifier tells the budget's clients about a new transaction.
type transactionNotifier struct {
	websocket WebsocketService
	push      *PushNotificationService
}

// created runs after the commit. Failures are logged, not returned: the
// transaction exists, and a retry would notify twice.
func (s transactionNotifier) created(ctx context.Context, budgetID uuid.UUID, txn model.Transaction) {
	txns := []model.Transaction{txn}
	if err := s.websocket.SendNotification(ctx, budgetID, model.EventTransactionCreated, txns); err != nil {
		logger.Logger(ctx).Warn("failed to send transaction created notification", "transactionId", txn.ID, "error", err)
	}
	if s.push != nil {
		s.push.NotifyTransactionsCreated(ctx, budgetID, txns)
	}
}
