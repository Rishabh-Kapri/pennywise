package service

import (
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// MessageJobs write what cipher decided about a message: the message
// pipeline's last steps, run by the job worker. The budget is in ctx.
type MessageJobs struct {
	*MessageTransactions
	*MessageLearning
	*MessageReports
}

// MessageJobDeps is what the message jobs are built from.
type MessageJobDeps struct {
	Transactions dedupedCreator
	Payees       PayeeService
	Predictions  PredictionService
	Websocket    WebsocketService
	Push         *PushNotificationService
	DBTxn        repository.DBTxn

	TransactionRepo     repository.TransactionRepository
	Accounts            repository.AccountRepository
	Categories          repository.CategoryRepository
	CounterpartyAliases repository.CounterpartyAliasRepository
	TransactionSources  repository.TransactionSourceRepository
	CipherPredictions   repository.CipherPredictionRepository
	InboundMessages     repository.InboundMessageRepository
}

func NewMessageJobs(d MessageJobDeps) MessageJobs {
	return MessageJobs{
		MessageTransactions: &MessageTransactions{
			refs:         messageRefs{accounts: d.Accounts, categories: d.Categories, payees: d.Payees},
			matcher:      paymentMatcher{transactions: d.TransactionRepo, sources: d.TransactionSources},
			transactions: d.Transactions,
			predictions:  d.Predictions,
			sources:      d.TransactionSources,
			notifier:     transactionNotifier{websocket: d.Websocket, push: d.Push},
			tx:           d.DBTxn,
		},
		MessageLearning: &MessageLearning{
			sources:     d.TransactionSources,
			aliases:     d.CounterpartyAliases,
			predictions: d.CipherPredictions,
			tx:          d.DBTxn,
		},
		MessageReports: &MessageReports{messages: d.InboundMessages},
	}
}
