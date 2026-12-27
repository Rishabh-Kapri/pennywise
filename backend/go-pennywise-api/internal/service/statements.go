package service

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/storage"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// Statements are the statement services: one for each thing done with a
// bank or card statement.
type Statements struct {
	Uploads    *StatementUploads
	Extraction *StatementExtraction
	Imports    *StatementImports
	Jobs       *StatementJobs
	Reconciler *StatementReconciler
	Editor     *StatementEditor
	Links      *StatementLinks
	Booking    *StatementBooking
	Passwords  *StatementPasswords
}

// StatementDeps is what the statement services are built from.
type StatementDeps struct {
	Imports      repository.StatementImportRepository
	Transactions repository.TransactionRepository
	Accounts     repository.AccountRepository
	Payees       repository.PayeesRepository
	Categories   repository.CategoryRepository
	Sources      repository.TransactionSourceRepository
	EMIs         repository.EMIPlanRepository
	Passwords    repository.StatementPasswordRepository
	Tx           repository.DBTxn
	Files        storage.Store
	Box          *utils.SecretBox
	// Broker is nil without a job queue, and JobStore also on the memory one.
	Broker   job.Broker
	JobStore job.JobStore
	// Booker creates the transactions booked from rows.
	Booker inTxCreator
}

func NewStatements(d StatementDeps) Statements {
	imports := statementStore{d.Imports}
	ledger := statementLedger{
		transactions: d.Transactions,
		accounts:     d.Accounts,
		payees:       d.Payees,
		categories:   d.Categories,
		sources:      d.Sources,
	}
	jobs := &StatementJobs{imports: imports, store: d.JobStore, tx: d.Tx}
	reconciler := &StatementReconciler{imports: imports, jobs: jobs, ledger: ledger, sources: d.Sources, emis: d.EMIs}
	recorder := &statementRecorder{imports: imports, reconciler: reconciler, sources: d.Sources, tx: d.Tx}
	changes := &statementChanges{imports: imports, reconciler: reconciler, recorder: recorder}
	return Statements{
		Uploads: &StatementUploads{
			imports:  imports,
			accounts: d.Accounts,
			files:    d.Files,
			box:      d.Box,
			broker:   d.Broker,
			tx:       d.Tx,
		},
		Extraction: &StatementExtraction{imports: imports, accounts: d.Accounts, recorder: recorder},
		Imports: &StatementImports{
			imports:    imports,
			accounts:   d.Accounts,
			files:      d.Files,
			jobs:       jobs,
			reconciler: reconciler,
			recorder:   recorder,
		},
		Jobs:       jobs,
		Reconciler: reconciler,
		Editor:     &StatementEditor{statementChanges: changes, accounts: d.Accounts},
		Links:      &StatementLinks{changes},
		Booking: &StatementBooking{
			statementChanges: changes,
			ledger:           ledger,
			payees:           d.Payees,
			transactions:     d.Booker,
			tx:               d.Tx,
		},
		Passwords: &StatementPasswords{accounts: d.Accounts, passwords: d.Passwords, box: d.Box},
	}
}
