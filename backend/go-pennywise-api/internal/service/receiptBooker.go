package service

import (
	"context"
	"strings"

	"github.com/google/uuid"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// inTxCreator creates a transaction inside the caller's database transaction.
type inTxCreator interface {
	CreateInTx(ctx context.Context, txn model.Transaction) ([]model.Transaction, error)
}

// receiptBooker makes the transaction a bill asks for.
type receiptBooker struct {
	transactions inTxCreator
	payees       PayeeService
}

func (s receiptBooker) create(ctx context.Context, u model.ReceiptUpload, d model.ReceiptDraft, status model.TransactionStatus) (*uuid.UUID, error) {
	payee, err := s.payee(ctx, d.Shop)
	if err != nil {
		return nil, err
	}
	txn := model.Transaction{
		AccountID: &u.AccountID, PayeeID: &payee, CategoryID: d.CategoryID,
		Amount: -d.Amount, Date: model.Date(d.Date), Status: status,
	}
	for _, p := range d.Parts {
		txn.CategoryParts = append(txn.CategoryParts, model.CategoryPart{CategoryID: p.CategoryID, Amount: -p.Amount})
	}
	created, err := s.transactions.CreateInTx(ctx, txn)
	if err != nil {
		return nil, err
	}
	return &created[0].ID, nil
}

// payee finds the shop by name, or adds it.
func (s receiptBooker) payee(ctx context.Context, name string) (uuid.UUID, error) {
	found, err := s.payees.Search(ctx, name)
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodePayeeLookupFailed, "search payees", err)
	}
	for _, p := range found {
		if strings.EqualFold(p.Name, name) && p.TransferAccountID == nil {
			return p.ID, nil
		}
	}
	created, err := s.payees.Create(ctx, model.Payee{Name: name})
	if err != nil {
		return uuid.Nil, errs.Wrap(errs.CodePayeeCreateFailed, "create payee", err)
	}
	return created.ID, nil
}
