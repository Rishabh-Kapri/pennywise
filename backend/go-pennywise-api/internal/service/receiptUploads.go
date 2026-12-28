package service

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// ReceiptUploads take bills added on their own: Intake has cipher read each,
// Matching settles it, Answers settles the ones that need a person, and Inbox
// shows them all.
type ReceiptUploads struct {
	Intake   ReceiptIntake
	Matching ReceiptMatching
	Answers  ReceiptAnswers
	Inbox    ReceiptInbox
}

// ReceiptUploadDeps are what the services are built from.
type ReceiptUploadDeps struct {
	Uploads         repository.ReceiptUploadRepository
	Memory          ReceiptMemory
	Reads           repository.ReceiptReadRepository
	Accounts        repository.AccountRepository
	TransactionRepo repository.TransactionRepository
	Transactions    inTxCreator
	Payees          PayeeService
	Documents       receiptDocuments
	Store           storage.Store
	Access          *DocumentAccessPolicy
	Broker          job.Broker
	Websocket       WebsocketService
	DBTxn           repository.DBTxn
}

func NewReceiptUploads(d ReceiptUploadDeps) ReceiptUploads {
	shelf := receiptShelf{uploads: d.Uploads}
	settler := receiptSettler{
		shelf:     shelf,
		reads:     d.Reads,
		memory:    d.Memory,
		payments:  d.TransactionRepo,
		documents: d.Documents,
		websocket: d.Websocket,
		tx:        d.DBTxn,
	}
	booker := receiptBooker{transactions: d.Transactions, payees: d.Payees}
	return ReceiptUploads{
		Intake: ReceiptIntake{shelf: shelf, accounts: d.Accounts, store: d.Store, broker: d.Broker, tx: d.DBTxn},
		Matching: ReceiptMatching{
			shelf:    shelf,
			settler:  settler,
			booker:   booker,
			payments: d.TransactionRepo,
			access:   d.Access,
		},
		Answers: ReceiptAnswers{
			shelf:     shelf,
			settler:   settler,
			booker:    booker,
			accounts:  d.Accounts,
			payments:  d.TransactionRepo,
			documents: d.Documents,
		},
		Inbox: ReceiptInbox{shelf: shelf, store: d.Store, tx: d.DBTxn},
	}
}
