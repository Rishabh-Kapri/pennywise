package model

import (
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"

	"github.com/google/uuid"
)

type RecurringFrequency string

const (
	RecurringFrequencyDaily   RecurringFrequency = "DAILY"
	RecurringFrequencyWeekly  RecurringFrequency = "WEEKLY"
	RecurringFrequencyMonthly RecurringFrequency = "MONTHLY"
	RecurringFrequencyYearly  RecurringFrequency = "YEARLY"
)

// How a recurring rule works.
const (
	RecurringModeCreate = "create"
	RecurringModeTrack  = "track"
)

func (f RecurringFrequency) Valid() error {
	switch f {
	case RecurringFrequencyDaily, RecurringFrequencyWeekly, RecurringFrequencyMonthly, RecurringFrequencyYearly:
		return nil
	default:
		return errs.New(errs.CodeInvalidArgument, "frequency must be one of DAILY, WEEKLY, MONTHLY, YEARLY")
	}
}

// Next returns the date that follows d by intervalCount periods of this
// frequency. Monthly and yearly steps land on anchorDay (the day the rule is
// meant for), clamped to the target month's length, so a rule on the 31st
// fires on the 28th in February and on the 31st again in March. An anchorDay
// outside 1..31 means d's own day.
func (f RecurringFrequency) Next(d Date, intervalCount int, anchorDay int) (Date, error) {
	parsed, err := time.Parse("2006-01-02", string(d))
	if err != nil {
		return "", errs.Wrap(errs.CodeInvalidArgument, "invalid date format", err)
	}
	if intervalCount < 1 {
		intervalCount = 1
	}
	day := parsed.Day()
	if anchorDay >= 1 && anchorDay <= 31 {
		day = anchorDay
	}

	switch f {
	case RecurringFrequencyDaily:
		return Date(parsed.AddDate(0, 0, intervalCount).Format("2006-01-02")), nil
	case RecurringFrequencyWeekly:
		return Date(parsed.AddDate(0, 0, 7*intervalCount).Format("2006-01-02")), nil
	case RecurringFrequencyMonthly:
		return Date(monthDayClamped(parsed, intervalCount, day).Format("2006-01-02")), nil
	case RecurringFrequencyYearly:
		return Date(monthDayClamped(parsed, 12*intervalCount, day).Format("2006-01-02")), nil
	default:
		return "", errs.New(errs.CodeInvalidArgument, "unsupported frequency")
	}
}

// monthDayClamped is day `day` of the month n months after t's, or that
// month's last day if it is shorter. (time.AddDate would turn Jan 31 + 1
// month into Mar 3.)
func monthDayClamped(t time.Time, n, day int) time.Time {
	target := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location()).AddDate(0, n, 0)
	lastDay := time.Date(target.Year(), target.Month()+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(target.Year(), target.Month(), day, 0, 0, 0, 0, t.Location())
}

type RecurringTransaction struct {
	ID            uuid.UUID          `json:"id"`
	BudgetID      uuid.UUID          `json:"budgetId"`
	Name          string             `json:"name"`
	AccountID     uuid.UUID          `json:"accountId"`
	PayeeID       *uuid.UUID         `json:"payeeId,omitempty"`
	CategoryID    *uuid.UUID         `json:"categoryId,omitempty"`
	Amount        float64            `json:"amount"`
	Note          string             `json:"note"`
	Frequency     RecurringFrequency `json:"frequency"`
	IntervalCount int                `json:"intervalCount"`
	NextDate      Date               `json:"nextDate"`
	EndDate       *Date              `json:"endDate,omitempty"`
	LastRunDate   *Date              `json:"lastRunDate,omitempty"`
	// AnchorDay is the day of the month monthly and yearly dates aim for: the
	// day of NextDate when it was last set by a person.
	AnchorDay int `json:"-"`
	// Mode is create (books a transaction when due) or track (expects the
	// bank's own entry). Empty on an update keeps mode, autopay and subscription.
	Mode         string    `json:"mode"`
	Autopay      bool      `json:"autopay"`
	Subscription bool      `json:"subscription"`
	Paused       bool      `json:"paused"`
	Deleted      bool      `json:"deleted"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`

	// resolved for display; not persisted on this table
	AccountName  *string `json:"accountName,omitempty"`
	PayeeName    *string `json:"payeeName,omitempty"`
	CategoryName *string `json:"categoryName,omitempty"`
}

// ErrEndBeforeNext is Validate's last check, so a rule refused with it is
// otherwise fine.
var ErrEndBeforeNext = errs.New(errs.CodeInvalidArgument, "endDate must not be before nextDate")

// Finished reports whether the last payment has been made: the next date is
// past the end date, which itself still counts.
func (r *RecurringTransaction) Finished() bool {
	return r.EndDate != nil && *r.EndDate != "" && *r.EndDate < r.NextDate
}

func (r *RecurringTransaction) Validate() error {
	if r.Name == "" {
		return errs.New(errs.CodeInvalidArgument, "name is required")
	}
	if r.AccountID == uuid.Nil {
		return errs.New(errs.CodeInvalidArgument, "accountId is required")
	}
	// transactions require a payee, so a rule that materializes into one must have it
	if r.PayeeID == nil || *r.PayeeID == uuid.Nil {
		return errs.New(errs.CodeInvalidArgument, "payeeId is required")
	}
	if r.Amount == 0 {
		return errs.New(errs.CodeInvalidArgument, "amount must be non-zero")
	}
	if err := r.Frequency.Valid(); err != nil {
		return err
	}
	if r.Mode != "" && r.Mode != RecurringModeCreate && r.Mode != RecurringModeTrack {
		return errs.New(errs.CodeInvalidArgument, "mode must be create or track")
	}
	if r.Mode == RecurringModeTrack && r.Amount > 0 {
		return errs.New(errs.CodeInvalidArgument, "only payments can be tracked")
	}
	if r.IntervalCount < 1 {
		return errs.New(errs.CodeInvalidArgument, "intervalCount must be at least 1")
	}
	if err := r.NextDate.Valid(); err != nil {
		return err
	}
	if r.EndDate != nil && *r.EndDate != "" {
		if err := r.EndDate.Valid(); err != nil {
			return err
		}
	}
	if r.Finished() {
		return ErrEndBeforeNext
	}
	return nil
}

// RecurringRunResult reports what a materialization pass created.
type RecurringRunResult struct {
	Created  int                   `json:"created"`
	Skipped  int                   `json:"skipped"`
	Failures []RecurringRunFailure `json:"failures,omitempty"`
}

type RecurringRunFailure struct {
	RuleID uuid.UUID `json:"ruleId"`
	Name   string    `json:"name"`
	Reason string    `json:"reason"`
}
