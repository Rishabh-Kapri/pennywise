package model

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

// Job types and queues are in jobs.go.

// MailboxChanged is the JSON payload of a JobTypeMailboxChanged job.
// MailboxWatch is the payload of JobTypeMailboxStartWatch: renew this
// connection's provider watch.
type MailboxWatch struct {
	ConnectionID uuid.UUID `json:"connectionId"`
}

// MailboxWatchScheduleName is the job_schedules name of the connection's daily
// watch renewal.
func MailboxWatchScheduleName(connectionID uuid.UUID) string {
	return "mailbox.watch:" + connectionID.String()
}

type MailboxChanged struct {
	Provider string `json:"provider"` // gmail
	Account  string `json:"account"`  // the email address
	// Cursor is the provider's position in the notification (Gmail history
	// ID). Informational: fetching starts from the connection's own cursor,
	// so out-of-order pushes don't matter.
	Cursor string `json:"cursor"`
}

// MailboxBackfill is the JSON payload of a JobTypeMailboxBackfill job.
type MailboxBackfill struct {
	ConnectionID uuid.UUID `json:"connectionId"`
	Account      string    `json:"account"` // the email address
	ExternalIDs  []string  `json:"externalIds"`
}

// Where a ReceivedMessage came from.
const (
	MessageSourceEmail = "email"
	MessageSourceSMS   = "sms"
	MessageSourceAPI   = "api"
)

// ReceivedMessage is the JSON payload of a JobTypeMessageReceived job: one
// message that might be a bank transaction, in the same shape whatever it
// came from.
type ReceivedMessage struct {
	Source     string    `json:"source"`   // MessageSourceEmail, MessageSourceSMS or MessageSourceAPI
	Provider   string    `json:"provider"` // gmail, android, api, ...
	ExternalID string    `json:"externalId"`
	Sender     string    `json:"sender"`
	Subject    string    `json:"subject,omitempty"`
	Body       string    `json:"body"`
	ReceivedAt time.Time `json:"receivedAt"`
	// RunID is set when a person sends a finished message through the pipeline
	// again. It makes that run's jobs new ones instead of duplicates.
	RunID string `json:"runId,omitempty"`
	// MailAccount is the mailbox an email came from, so its attachments can
	// be fetched later. Empty for SMS and API messages.
	SMSOrigin   *SMSOrigin `json:"smsOrigin,omitempty"`
	MailAccount string     `json:"mailAccount,omitempty"`
	// Attachments lists an email's files without their bytes.
	Attachments []MessageAttachment `json:"attachments,omitempty"`
	// Choice is a person's pick of adapter or model for one step, made when
	// sending the message through again from Review. It applies to that run
	// only; the budget's settings stay as they are.
	Choice *MessageStepChoice `json:"choice,omitempty"`
	// SenderVerified is whether the mail provider authenticated the From
	// address's domain (DMARC, or DKIM/SPF for that domain). Nil for SMS, API
	// messages and emails queued before it was checked. A missing or false email verdict isn't
	// booked or learned from until a person looks at it: anyone can send an
	// email that reads like a bank alert.
	SenderVerified *bool `json:"senderVerified,omitempty"`
}

// MessageStepChoice picks what one step of the message pipeline runs.
type MessageStepChoice struct {
	Step    string     `json:"step"`
	Adapter string     `json:"adapter,omitempty"` // empty keeps the budget's
	ModelID *uuid.UUID `json:"modelId,omitempty"` // that model alone, no fallback
}

// MessageAttachment is one file attached to an email. ID is the provider's
// handle for downloading it.
type MessageAttachment struct {
	ID       string `json:"id"`
	FileName string `json:"fileName"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
}

// MailFileRequest asks for one file of an email. Occurrence counts the files
// before it with the same name.
type MailFileRequest struct {
	Account    string `json:"account" binding:"required,max=320"`
	ExternalID string `json:"externalId" binding:"required,max=200"`
	FileName   string `json:"fileName" binding:"required,max=500"`
	Occurrence int    `json:"occurrence" binding:"min=0,max=100"`
}

// IsPDF reports whether the attachment is a PDF, by type or file name.
func (a MessageAttachment) IsPDF() bool {
	return strings.EqualFold(a.MimeType, "application/pdf") || strings.HasSuffix(strings.ToLower(a.FileName), ".pdf")
}

// UnverifiedEmail also covers messages queued before authentication was recorded.
func (m ReceivedMessage) UnverifiedEmail() bool {
	return m.Source == MessageSourceEmail && (m.SenderVerified == nil || !*m.SenderVerified)
}

// SMSOrigin binds a client installation label to the authenticated member.
type SMSOrigin struct {
	UserID   uuid.UUID `json:"userId"`
	DeviceID string    `json:"deviceId,omitempty"`
}

// PDFs are the email's PDF files, as the mailbox is asked for them.
func (m ReceivedMessage) PDFs() []MailFileRequest {
	if m.Source != MessageSourceEmail || m.MailAccount == "" {
		return nil
	}
	var out []MailFileRequest
	seen := map[string]int{}
	for _, a := range m.Attachments {
		occurrence := seen[a.FileName]
		seen[a.FileName]++
		if a.IsPDF() {
			out = append(out, MailFileRequest{Account: m.MailAccount, ExternalID: m.ExternalID, FileName: a.FileName, Occurrence: occurrence})
		}
	}
	return out
}
