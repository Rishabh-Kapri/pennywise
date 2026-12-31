package service

import (
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// Jobs are the services behind the Jobs and Review screens.
type Jobs struct {
	Queries *JobQueries
	Actions *JobActions
	Review  *MessageReview
	Reruns  *MessageRerun
	Cleanup *JobCleanup
}

// JobDeps is what the job services are built from.
type JobDeps struct {
	Store        job.JobStore // nil when JOB_DRIVER is unset or memory
	Broker       job.Broker
	Schedules    job.ScheduleStore // nil like Store
	Connections  repository.MailConnectionRepository
	Messages     repository.InboundMessageRepository
	Statements   repository.StatementImportRepository
	Uploads      repository.ReceiptUploadRepository
	Reads        repository.ReceiptReadRepository
	Usage        sentRequests
	Accounts     repository.AccountRepository
	Categories   repository.CategoryRepository
	Transactions repository.TransactionRepository
	LLMModels    repository.UserLLMModelRepository
	// RefetchGmail is nil without ingest.
	RefetchGmail GmailRefetch
	Websocket    WebsocketService
}

func NewJobs(d JobDeps) Jobs {
	jobs := budgetJobs{store: d.Store, connections: d.Connections}
	messages := messageStates{repo: d.Messages, jobs: jobs, broker: d.Broker}
	actions := &JobActions{jobs: jobs, messages: messages, transactions: d.Transactions, websocket: d.Websocket}
	return Jobs{
		Queries: &JobQueries{jobs: jobs, statements: d.Statements, uploads: d.Uploads, reads: d.Reads, usage: d.Usage, payments: d.Transactions},
		Actions: actions,
		Review: &MessageReview{
			jobs:       jobs,
			messages:   messages,
			actions:    actions,
			accounts:   d.Accounts,
			categories: d.Categories,
		},
		Cleanup: &JobCleanup{jobs: jobs, schedules: d.Schedules},
		Reruns:  &MessageRerun{jobs: jobs, messages: messages, models: d.LLMModels, refetchGmail: d.RefetchGmail},
	}
}
