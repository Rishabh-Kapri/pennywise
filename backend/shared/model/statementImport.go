package model

import (
	"time"

	"github.com/google/uuid"
)

// StatementInput is the statement.extract payload. ImportID is the
// statement_imports row the rows are saved onto. SealedPassword is the one
// typed at upload, sealed with the LLM_CREDENTIALS_KEY SecretBox (cipher holds
// the same key), so no plain password sits in the jobs table. The accounts'
// saved passwords are not in it: cipher loads them when the job runs, so a
// password saved after the upload counts on a retry.
type StatementInput struct {
	ImportID uuid.UUID `json:"importId"`
	// FileName is the PDF's name, for the job list.
	FileName       string `json:"fileName,omitempty"`
	Data           []byte `json:"data"`
	SealedPassword []byte `json:"sealedPassword,omitempty"`
	// Password is the typed password in plain text, from jobs queued before
	// it was sealed. Read only; nothing writes it.
	Password string `json:"password,omitempty"`
}

// StatementJobRef is the part of a statement.extract payload the job list
// reads. Decoding into it skips the PDF bytes instead of copying them.
type StatementJobRef struct {
	FileName string `json:"fileName"`
}

// StatementSavePayload is the statement.save payload: what statement.extract
// read, for the import it was queued for. OpenedWith is the account whose
// saved password opened the PDF, a strong hint whose statement it is.
type StatementSavePayload struct {
	ImportID   uuid.UUID          `json:"importId"`
	Sections   []StatementSection `json:"sections"`
	OpenedWith *uuid.UUID         `json:"openedWith,omitempty"`
}

// StatementFetchPayload is the statement.fetch payload: the email whose PDFs
// to download, from which mailbox.
type StatementFetchPayload struct {
	Provider    string              `json:"provider"`
	MailAccount string              `json:"mailAccount"`
	MessageID   string              `json:"messageId"`
	Subject     string              `json:"subject,omitempty"`
	Attachments []MessageAttachment `json:"attachments"`
}

// StatementImportPayload is the statement.import payload: one fetched PDF.
// Key identifies the email attachment, so the same file isn't imported twice.
type StatementImportPayload struct {
	ImportedBy *uuid.UUID `json:"importedBy,omitempty"`
	Key        string     `json:"key"`
	FileName   string     `json:"fileName"`
	Data       []byte     `json:"data"`
}

// StatementExtractRequest is the API → cipher call for one chunk of pages.
type StatementExtractRequest struct {
	Text      string `json:"text"`
	FirstPage int    `json:"firstPage"`
	LastPage  int    `json:"lastPage"`
	// PreviousSection names the account the previous chunk ended in, so rows
	// on a continuation page without a header are attributed to it.
	PreviousSection string `json:"previousSection,omitempty"`
}

type StatementExtractResponse struct {
	Sections []StatementSection `json:"sections"`
	// PasswordIndex is the index of the password that opened the PDF, -1
	// when it needed none.
	PasswordIndex int `json:"-"`
}

type StatementImportStatus string

const (
	StatementImportProcessing StatementImportStatus = "processing"
	StatementImportReady      StatementImportStatus = "ready"
	StatementImportFailed     StatementImportStatus = "failed"
)

// StatementImport is one uploaded statement and what was extracted from it.
// Extraction is the statement.extract job (JobID); retrying the import retries
// that job. The PDF itself is kept in the API's document store (FilePath) so
// the user can open it. Older imports have no job and no file: their text is
// kept instead (SourceText).
type StatementImport struct {
	ImportedBy      *uuid.UUID            `json:"-"`
	OriginalPrivate bool                  `json:"originalPrivate,omitempty"`
	ID              uuid.UUID             `json:"id"`
	BudgetID        uuid.UUID             `json:"budgetId"`
	FileName        string                `json:"fileName"`
	FileHash        string                `json:"-"`
	Status          StatementImportStatus `json:"status"`
	Error           *string               `json:"error,omitempty"`
	JobID           *uuid.UUID            `json:"jobId,omitempty"`
	// Stage is what the job is doing now ("reading pages"), filled from the
	// job while the import is processing. Not stored.
	Stage            string             `json:"stage,omitempty"`
	PageCount        int                `json:"pageCount"`
	PagesProcessed   int                `json:"pagesProcessed"`
	DefaultAccountID *uuid.UUID         `json:"defaultAccountId,omitempty"`
	Sections         []StatementSection `json:"sections"`
	// DroppedRows counts rows the model returned that failed validation
	// (unparseable date, non-positive amount), so an incomplete extraction is
	// visible instead of silently short.
	DroppedRows int    `json:"droppedRows"`
	RowCount    int    `json:"rowCount"`
	SourceText  string `json:"-"`
	// FilePath is the PDF's key in the document store; empty for imports
	// uploaded before PDFs were kept. HasFile says whether there is one.
	FilePath string `json:"-"`
	HasFile  bool   `json:"hasFile"`
	// Version goes up on every sections write; edits write back only over
	// the version they loaded.
	Version int64 `json:"-"`
	// AccountIDs are the accounts its sections are mapped to (List only), so
	// a card's screen can show the statements read for it.
	AccountIDs []uuid.UUID `json:"accountIds,omitempty"`
	// Summary is each section without its rows (List only), so a list can say
	// whose statement it is, for when, and what's due.
	Summary []StatementSectionSummary `json:"summary,omitempty"`
	// Progress is how far reconciling it has got (List only, ready imports).
	Progress  *StatementProgress `json:"progress,omitempty"`
	CreatedAt time.Time          `json:"createdAt"`
	UpdatedAt time.Time          `json:"updatedAt"`
}

// StatementProgress counts a statement's rows and transactions by where they
// stand. Reconciled: every section has an account, nothing is missing or only
// in the ledger, no match is off in amount, every printed balance adds up,
// and no row was dropped while reading the statement.
type StatementProgress struct {
	Missing    int  `json:"missing"`
	Matched    int  `json:"matched"`
	LedgerOnly int  `json:"ledgerOnly"`
	Covered    int  `json:"covered"`
	Unmapped   int  `json:"unmapped"`
	Reconciled bool `json:"reconciled"`
}
