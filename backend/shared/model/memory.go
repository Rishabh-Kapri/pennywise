package model

import (
	"time"

	"github.com/google/uuid"
)

// The agent's long-term memory (docs/memory.md).

// MemoryFactKind names the table a fact lives in.
type MemoryFactKind string

const (
	MemoryFactTransaction   MemoryFactKind = "transaction"
	MemoryFactDocument      MemoryFactKind = "document"
	MemoryFactReceiptUpload MemoryFactKind = "receipt_upload"
	MemoryFactMessage       MemoryFactKind = "inbound_message"
)

type MemoryFact struct {
	Kind MemoryFactKind `json:"kind"`
	ID   uuid.UUID      `json:"id"`
}

type MemoryEpisodeKind string

const MemoryEpisodePurchase MemoryEpisodeKind = "purchase"

// MemoryDatedBy says where an episode's date comes from.
type MemoryDatedBy string

const (
	MemoryDatedByReceipt MemoryDatedBy = "receipt"
	// MemoryDatedByPayment: the receipt prints no usable date, so it is the
	// payment's, which can be later.
	MemoryDatedByPayment MemoryDatedBy = "payment"
)

// MemoryEpisode is one real event and the facts that belong to it.
type MemoryEpisode struct {
	ID       uuid.UUID
	BudgetID uuid.UUID
	// UserID is whose activity it is. Nobody else may see it.
	UserID uuid.UUID
	Kind   MemoryEpisodeKind
	// Key says what it was made from. Saving the same key updates the episode.
	Key     string
	Summary string
	// HappenedOn is the day of the event, at midnight UTC.
	HappenedOn time.Time
	DatedBy    MemoryDatedBy
	Facts      []MemoryFact
}

// Text is what is embedded: with the date, so "the ink I bought in July" is
// closest to July's. The Postgres adapter builds the same text.
func (e MemoryEpisode) Text() string {
	return e.HappenedOn.Format("2 January 2006") + ". " + e.Summary
}

type MemoryKind string

const (
	// MemoryCategory: a kind of thing belongs in a category.
	MemoryCategory MemoryKind = "category"
	// MemoryMerchant: a merchant, as the bank names it, is this payee and
	// belongs in this category. Its subject key is "CHANNEL | MERCHANT".
	MemoryMerchant MemoryKind = "merchant"
	// MemoryMeaning: how this budget uses a word or a payee.
	MemoryMeaning MemoryKind = "meaning"
	// MemoryPreference: how one person likes to be answered. Only theirs.
	MemoryPreference MemoryKind = "preference"
)

type MemoryVerdict string

const (
	MemoryAccepted  MemoryVerdict = "accepted"
	MemoryCorrected MemoryVerdict = "corrected"
	MemoryStated    MemoryVerdict = "stated"
)

// MemoryApplies is what a person said a merchant answer means for next time.
// Blank: they weren't asked, or didn't say.
type MemoryApplies string

const (
	MemoryAlways  MemoryApplies = "always"
	MemoryOnce    MemoryApplies = "once"
	MemoryDepends MemoryApplies = "depends"
)

// MemorySubject is what some feedback is about. Owner is set for a preference.
type MemorySubject struct {
	Kind  MemoryKind
	Key   string
	Owner *uuid.UUID
}

// MemoryFeedback is what a person did with a suggestion, or told the agent.
type MemoryFeedback struct {
	ID        uuid.UUID
	BudgetID  uuid.UUID
	UserID    uuid.UUID
	EpisodeID *uuid.UUID
	Kind      MemoryKind
	Verdict   MemoryVerdict
	// TransactionID is the payment a merchant answer is about, nil when it was
	// given on its own. PayeeID is set for MemoryMerchant only.
	TransactionID    *uuid.UUID
	Applies          MemoryApplies
	SuggestedPayeeID *uuid.UUID
	PayeeID          *uuid.UUID
	Subject          string
	SubjectKey       string
	// SuggestedCategoryID is nil when nothing was suggested.
	SuggestedCategoryID *uuid.UUID
	CategoryID          *uuid.UUID // set for MemoryCategory and MemoryMerchant only
	// CreatedAt is when it was given. Zero: now.
	CreatedAt time.Time
}

// About is the subject this feedback counts towards.
func (f MemoryFeedback) About() MemorySubject {
	s := MemorySubject{Kind: f.Kind, Key: f.SubjectKey}
	if f.Kind == MemoryPreference {
		s.Owner = &f.UserID
	}
	return s
}

// MemoryNote is one thing learned.
type MemoryNote struct {
	ID         uuid.UUID
	BudgetID   uuid.UUID
	PrivateTo  *uuid.UUID
	Kind       MemoryKind
	Body       string
	SubjectKey string
	PayeeID    *uuid.UUID // set for MemoryMerchant only
	// CategoryID is nil for a merchant whose category depends on the payment.
	CategoryID *uuid.UUID
	// PayeeName and CategoryName are read with the note.
	PayeeName, CategoryName string
	// For and Against are the feedback behind it.
	For, Against []uuid.UUID
	// Disputed: another note says something else about the same subject, because
	// two people disagree or someone just changed their mind. Ask instead of
	// picking a side.
	Disputed  bool
	UpdatedAt time.Time
}

// About is the subject this note is a conclusion about.
func (n MemoryNote) About() MemorySubject {
	return MemorySubject{Kind: n.Kind, Key: n.SubjectKey, Owner: n.PrivateTo}
}

// MemoryVector is a text's embedding and the model that made it. Vectors from
// different models can't be compared.
type MemoryVector struct {
	Model  string
	Values []float64
}

// MemorySearch asks what is known that is like Text. Without a Vector it goes
// by the words alone.
type MemorySearch struct {
	BudgetID uuid.UUID
	UserID   uuid.UUID
	Text     string
	Vector   *MemoryVector
	Limit    int // of each layer
}

type MemoryOrder string

const (
	MemoryOrderAlike  MemoryOrder = "" // the most alike first
	MemoryOrderNewest MemoryOrder = "newest"
	MemoryOrderOldest MemoryOrder = "oldest"
)

// MemoryEpisodeSearch asks for one person's episodes.
type MemoryEpisodeSearch struct {
	BudgetID uuid.UUID
	UserID   uuid.UUID
	// Text blank: whatever happened, newest first unless Order says otherwise.
	Text   string
	Vector *MemoryVector
	// From and To bound the days it happened on, both included. Nil: no bound.
	From, To *time.Time
	// Order sorts the Limit most alike.
	Order MemoryOrder
	Limit int
}

// MemoryRecall is what a search found, the most alike first.
type MemoryRecall struct {
	// Answers are people's own choices about similar things: the best guide.
	Answers []MemoryFeedback
	Notes   []MemoryNote
	// Episodes are only the asking person's.
	Episodes []MemoryEpisode
	// Preferences are all of the asking person's, whatever was asked.
	Preferences []MemoryNote
}

type MemoryLayer string

const (
	MemoryLayerEpisodes MemoryLayer = "episodes"
	MemoryLayerFeedback MemoryLayer = "feedback"
	MemoryLayerNotes    MemoryLayer = "notes"
)

// MemoryText is a row that has no vector from the current model yet.
type MemoryText struct {
	Layer MemoryLayer
	ID    uuid.UUID
	Text  string
}

// MemoryPayment is a payment somebody confirmed, as its merchant's memory sees
// it. Splits, transfers, Ready to Assign and Uncategorized say nothing about
// where a merchant belongs, so those payments are never one.
type MemoryPayment struct {
	TransactionID uuid.UUID
	Key           string // "CHANNEL | MERCHANT"
	Merchant      string
	PayeeID       uuid.UUID
	CategoryID    uuid.UUID
	// The guess it was filed by. Nil when a person entered it.
	SuggestedPayeeID, SuggestedCategoryID *uuid.UUID
	Date                                  time.Time
	Amount                                float64
	// By is who last chose its payee, category or approval, as far as its
	// history tells, else the budget's owner.
	By uuid.UUID
}

// Verdict says what confirming the payment did with its guess.
func (p MemoryPayment) Verdict() MemoryVerdict {
	switch {
	case p.SuggestedCategoryID == nil:
		return MemoryStated
	case *p.SuggestedCategoryID == p.CategoryID && (p.SuggestedPayeeID == nil || *p.SuggestedPayeeID == p.PayeeID):
		return MemoryAccepted
	}
	return MemoryCorrected
}

// MemoryPlace is a payee and category by name.
type MemoryPlace struct {
	PayeeName    string
	CategoryName string
	// Usable: both still exist and a payment can be filed there.
	Usable bool
}

// MemoryPast is an earlier choice for a merchant, as predict shows it.
type MemoryPast struct {
	PayeeName    string
	CategoryName string
	Date         time.Time
	Amount       float64 // signed; 0 when it wasn't given for a payment
	Applies      MemoryApplies
}

// PaymentRememberPayload is the payment.remember payload.
type PaymentRememberPayload struct {
	TransactionIDs []uuid.UUID `json:"transactionIds"`
}

// MemoryAlike is something remembered, and how alike it is to what was asked.
type MemoryAlike struct {
	Layer MemoryLayer `json:"layer"`
	Text  string      `json:"text"`
	// Embedded is the text its vector is made from, which can have a date.
	Embedded     string        `json:"-"`
	CategoryName string        `json:"category,omitempty"`
	Verdict      MemoryVerdict `json:"verdict,omitempty"`
	// Score is from 0 to 1 for text, and can be a little below 0 for meaning.
	Score float64 `json:"score"`
	// ByMeaning: the score compares vectors from one model. Otherwise it only
	// compares spelling.
	ByMeaning bool `json:"byMeaning"`
}
