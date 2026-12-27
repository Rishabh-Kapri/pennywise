package ports

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// Provider names. A mail provider's name is also Connection.Provider and the
// key it is built under (MAIL_PROVIDERS).
const (
	ProviderGmail   = "gmail"
	ProviderAPI     = "api"     // posted to POST /api/ingest/messages
	ProviderAndroid = "android" // SMS forwarded by the Android app
)

// InboundMessage is a message from any source, before it is queued. Which
// budgets it goes to is up to the caller of Accept.
type InboundMessage struct {
	SMSOrigin  *model.SMSOrigin
	Source     string // model.MessageSourceEmail, MessageSourceSMS or MessageSourceAPI
	Provider   string
	ExternalID string // Gmail message ID; derived from the content when empty
	Sender     string
	Subject    string
	Body       string
	// PlainText is an email's plain-text copy, read when its HTML shows nothing.
	PlainText  string
	ReceivedAt time.Time
	// MailAccount and Attachments are set for email: the mailbox it came
	// from and its files (names only), so a statement's PDF can be fetched.
	MailAccount string
	Attachments []model.MessageAttachment
	// SenderVerified is set for email: whether the mail provider
	// authenticated the From address's domain. Nil when the source can't say.
	SenderVerified *bool
}

// Query narrows a mailbox search.
type Query struct {
	Days       int   // only mail newer than this many days
	MaxResults int64 // at most this many messages
}

// ConnectedMailbox is a mailbox a user has just granted access to.
type ConnectedMailbox struct {
	Account     string // the address the user actually granted
	Credentials []byte // sealed by the adapter; store it as is
}

// ConsentGrant is what a provider's consent screen hands back. The web
// popup sends only Code; a mobile app (PKCE) also sends the redirect URI it
// used and its code verifier.
type ConsentGrant struct {
	Code         string
	RedirectURI  string
	CodeVerifier string
}

// Mobile reports whether the grant came from a mobile app's PKCE flow.
func (g ConsentGrant) Mobile() bool {
	return g.RedirectURI != "" || g.CodeVerifier != ""
}

type MailProvider interface {
	// Connect turns the grant from the provider's consent screen into
	// credentials for the mailbox the user picked, which may not be the one
	// they log in with.
	Connect(ctx context.Context, grant ConsentGrant) (ConnectedMailbox, error)
	// Watch starts (or renews) push notifications for the mailbox. It returns
	// the cursor to fetch from next and when the watch runs out; the caller
	// saves both on the connection.
	Watch(ctx context.Context, conn model.MailConnection) (cursor string, expiresAt time.Time, err error)
	// StopWatch ends push notifications, e.g. when the last budget is detached.
	StopWatch(ctx context.Context, conn model.MailConnection) error
	FetchSince(ctx context.Context, conn model.MailConnection) (messages []InboundMessage, cursor string, err error)
	// RecoveryIDs lists received messages, including archived ones, since the last successful sync.
	RecoveryIDs(context.Context, model.MailConnection, time.Time) ([]string, error)

	// Search lists recent mail without bodies, for the user to choose from.
	Search(ctx context.Context, conn model.MailConnection, q Query) ([]InboundMessage, error)
	// SearchIDs rechecks the same window without loading message headers.
	SearchIDs(ctx context.Context, conn model.MailConnection, q Query) ([]string, error)
	// Fetch loads messages in full. A message that's gone is left out.
	Fetch(ctx context.Context, conn model.MailConnection, ids []string) ([]InboundMessage, error)
	// Attachment downloads one file of a message. Look the message up again
	// first: a provider's attachment handle can change between fetches.
	Attachment(ctx context.Context, conn model.MailConnection, messageID, fileName string, occurrence int) ([]byte, error)
}
