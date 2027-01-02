package service

import (
	"cmp"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/emailtext"
)

// JobSummary is one job in a tree, without its payload. Label is a short
// description for the list: the message's subject or the mailbox address.
type JobSummary struct {
	// Receipt is what became of the bill or receipt a receipt.* job is about.
	Receipt *JobReceipt `json:"receipt,omitempty"`
	// Private: the job is about something the caller can't open, so its
	// error, history and data are left out.
	Private bool `json:"private,omitempty"`

	ID          uuid.UUID     `json:"id"`
	ParentID    *uuid.UUID    `json:"parentId,omitempty"`
	Type        string        `json:"type"`
	Queue       string        `json:"queue"`
	Status      job.JobStatus `json:"status"`
	Attempt     int           `json:"attempt"`
	MaxAttempts int           `json:"maxAttempts"`
	Label       string        `json:"label,omitempty"`
	Source      string        `json:"source,omitempty"` // message.received only: email, sms or api
	// StatementRows is how many rows a finished statement.extract read; 0
	// means it found no transactions. Nil for other jobs.
	StatementRows *int `json:"statementRows,omitempty"`
	// ClearedJobs is how many old jobs a finished jobs.prune cleared. Nil for
	// other jobs.
	ClearedJobs *int `json:"clearedJobs,omitempty"`
	// TransactionIDs are what a finished transaction.create made (or found
	// already there), so the client can open them. Nil for other jobs.
	TransactionIDs []uuid.UUID `json:"transactionIds,omitempty"`
	// AgentRunID and Usage are set for a step that called models: its agent
	// run, and what its calls used (tokens, cost) so far.
	AgentRunID  *uuid.UUID      `json:"agentRunId,omitempty"`
	Usage       *job.ModelUsage `json:"usage,omitempty"`
	Progress    json.RawMessage `json:"progress,omitempty"`
	LastError   string          `json:"lastError,omitempty"`
	RunAt       time.Time       `json:"runAt"`
	StartedAt   *time.Time      `json:"startedAt,omitempty"`
	CompletedAt *time.Time      `json:"completedAt,omitempty"`
	CreatedAt   time.Time       `json:"createdAt"`
}

// JobTreeView is a top-level job and everything under it, oldest first.
type JobTreeView struct {
	RootID uuid.UUID    `json:"rootId"`
	Jobs   []JobSummary `json:"jobs"`
}

type JobCountsView struct {
	Running  int `json:"running"`
	Queued   int `json:"queued"`
	Retrying int `json:"retrying"`
	Failed   int `json:"failed"`
	Done     int `json:"done"` // in the last 24 hours
}

type JobFailureView struct {
	Code     string    `json:"code"`
	Message  string    `json:"message"`
	Count    int       `json:"count"`
	LastSeen time.Time `json:"lastSeen"`
}

// JobList is the Jobs screen. Enabled is false when this service has no job
// store (JOB_DRIVER is unset or memory).
type JobList struct {
	Enabled  bool             `json:"enabled"`
	Counts   JobCountsView    `json:"counts"`
	Failures []JobFailureView `json:"failures"`
	Trees    []JobTreeView    `json:"trees"`
	Total    int              `json:"total"`
}

type JobEventView struct {
	Type       job.JobEventType `json:"type"`
	Status     job.JobStatus    `json:"status"`
	Attempt    int              `json:"attempt"`
	Actor      string           `json:"actor"`
	Error      string           `json:"error,omitempty"`
	Reason     string           `json:"reason,omitempty"`
	DurationMs *int64           `json:"durationMs,omitempty"`
	NextRunAt  *time.Time       `json:"nextRunAt,omitempty"`
	CreatedAt  time.Time        `json:"createdAt"`
}

// JobDetail is one job in full, for the details panel.
type JobDetail struct {
	JobSummary
	CorrelationID string          `json:"correlationId,omitempty"`
	OriginService string          `json:"originService,omitempty"`
	LockedBy      string          `json:"lockedBy,omitempty"`
	Payload       json.RawMessage `json:"payload,omitempty"`
	Result        json.RawMessage `json:"result,omitempty"`
	// Message is the bank message the job is about, as a person reads it.
	Message *JobMessageView `json:"message,omitempty"`
	// Sent is what a message step sent to models, after the privacy filter.
	// Empty for a step that called none, and for one from before it was kept.
	Sent   []model.LLMSentRequest `json:"sent,omitempty"`
	Events []JobEventView         `json:"events"`
}

// JobMessageView is an email or text without its markup.
type JobMessageView struct {
	Source  string `json:"source"`
	Sender  string `json:"sender,omitempty"`
	Subject string `json:"subject,omitempty"`
	Text    string `json:"text"`
}

// messageView is the message in a job's payload: on its own, or under "message".
func messageView(j *job.Job) *JobMessageView {
	m := decoded[struct {
		Message model.ReceivedMessage `json:"message"`
	}](j.Payload).Message
	if j.Type == model.JobTypeMessageReceived {
		m = decoded[model.ReceivedMessage](j.Payload)
	}
	if m.Body == "" {
		return nil
	}
	view := &JobMessageView{Source: m.Source, Sender: m.Sender, Subject: m.Subject, Text: m.Body}
	if m.Source == model.MessageSourceEmail {
		if text, err := emailtext.Display(m.Body); err == nil && text != "" {
			view.Text = text
		}
	}
	return view
}

func summarizeJob(j *job.Job) JobSummary {
	return JobSummary{
		ID:             j.ID,
		ParentID:       j.ParentID,
		Type:           j.Type,
		Queue:          j.Queue,
		Status:         j.Status,
		Attempt:        j.Attempt,
		MaxAttempts:    j.MaxAttempts,
		Label:          jobLabel(j),
		Source:         messageSource(j),
		StatementRows:  statementRows(j),
		ClearedJobs:    clearedJobs(j),
		TransactionIDs: createdTransactions(j),
		AgentRunID:     j.AgentRunID,
		Usage:          j.Usage,
		Progress:       j.Progress,
		LastError:      j.LastError,
		RunAt:          j.RunAt,
		StartedAt:      j.StartedAt,
		CompletedAt:    j.CompletedAt,
		CreatedAt:      j.CreatedAt,
	}
}

// statementRows reads how many rows a finished statement.extract found, from
// its result.
func statementRows(j *job.Job) *int {
	if j.Type != model.JobTypeStatementExtract || j.Status != job.SucceededJobStatus {
		return nil
	}
	return decoded[struct {
		Rows *int `json:"rows"`
	}](j.Result).Rows
}

// clearedJobs reads how many jobs a finished jobs.prune cleared, from its result.
func clearedJobs(j *job.Job) *int {
	if j.Type != model.JobTypeJobsPrune || j.Status != job.SucceededJobStatus {
		return nil
	}
	return decoded[struct {
		Cleared *int `json:"cleared"`
	}](j.Result).Cleared
}

// createdTransactions reads the transactions a finished transaction.create
// made or found, from its result.
func createdTransactions(j *job.Job) []uuid.UUID {
	if j.Type != model.JobTypeTransactionCreate || j.Status != job.SucceededJobStatus {
		return nil
	}
	return decoded[model.TransactionCreateResult](j.Result).TransactionIDs
}

// messageSource says where a message.received job came from, or "".
func messageSource(j *job.Job) string {
	if j.Type != model.JobTypeMessageReceived {
		return ""
	}
	return decoded[model.ReceivedMessage](j.Payload).Source
}

// jobLabel names a job in the list: what a message, mailbox or statement job is
// about, and how a message ended. The other steps sit under their message's label.
func jobLabel(j *job.Job) string {
	switch j.Type {
	case model.JobTypeMailboxChanged:
		return decoded[model.MailboxChanged](j.Payload).Account
	case model.JobTypeMailboxBackfill:
		return decoded[model.MailboxBackfill](j.Payload).Account
	case model.JobTypeMessageReceived:
		msg := decoded[model.ReceivedMessage](j.Payload)
		return cmp.Or(msg.Subject, msg.Sender)
	case model.JobTypeStatementExtract:
		return decoded[model.StatementJobRef](j.Payload).FileName
	case model.JobTypePipelineReport:
		return string(decoded[model.PipelineReportPayload](j.Payload).Outcome)
	}
	return ""
}

// decoded reads a payload that only describes a job; an unreadable one is the
// zero value.
func decoded[T any](raw json.RawMessage) T {
	var v, zero T
	if json.Unmarshal(raw, &v) != nil {
		return zero
	}
	return v
}

func hideJobSummary(summary *JobSummary) {
	summary.Label = ""
	summary.LastError = ""
	summary.Progress = nil
	summary.Private = true
}
