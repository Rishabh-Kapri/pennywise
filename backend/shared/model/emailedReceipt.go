package model

import "github.com/google/uuid"

// EmailedReceiptWaitDays is how long an emailed receipt waits for its payment.
const EmailedReceiptWaitDays = 60

// ReceiptMatchPayload is the payload of JobTypeReceiptMatch.
type ReceiptMatchPayload struct {
	Message ReceivedMessage `json:"message"`
	Receipt Receipt         `json:"receipt"`
	// Text is the email as plain text, kept with the payment.
	Text string `json:"text"`
}

// EmailedReceipt is a receipt that came by email and waits for its payment.
type EmailedReceipt struct {
	ID       uuid.UUID
	Mailbox  string
	Owner    uuid.UUID
	Receipt  Receipt
	Party    string
	Amount   float64
	BoughtOn string // YYYY-MM-DD

	SizeBytes   int64
	StoragePath string
	SourceKey   string
	Settled     bool
}

// EmailedReceiptPayment is a payment an emailed receipt may belong to.
type EmailedReceiptPayment struct {
	ReceiptPayment
	// Named: the payment is to someone of the shop's name.
	Named bool `json:"named"`
	// Days is how far apart the two are dated.
	Days int `json:"-"`
}

// EmailedReceiptView is a waiting receipt as GET /api/emailed-receipts lists it.
type EmailedReceiptView struct {
	ID     uuid.UUID `json:"id"`
	Shop   string    `json:"shop"`
	Date   string    `json:"date"`
	Amount float64   `json:"amount"`
	Items  []string  `json:"items"`
	// Payments are the ones it may belong to, the likeliest first.
	Payments []EmailedReceiptPayment `json:"payments"`
}
