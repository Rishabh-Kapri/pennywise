package model

import (
	"time"

	"github.com/google/uuid"
)

type LoanMetadata struct {
	ID              uuid.UUID `json:"id"`
	AccountID       uuid.UUID `json:"accountId"`
	InterestRate    float64   `json:"interestRate"`
	OriginalBalance float64   `json:"originalBalance"`
	MonthlyPayment  float64   `json:"monthlyPayment"`
	LoanStartDate   string    `json:"loanStartDate"`
	// FirstPaymentDate is the first EMI's date. Interest runs from LoanStartDate.
	FirstPaymentDate *string `json:"firstPaymentDate,omitempty"`
	// PaymentsFrom is when recorded EMIs begin. Earlier months assume the EMI and
	// add anything recorded to it, such as an old prepayment.
	PaymentsFrom *string `json:"paymentsFrom,omitempty"`
	// InterestByMonth means each EMI pays for the calendar month before it, not
	// for the days since the last EMI.
	InterestByMonth bool `json:"interestByMonth"`
	// AccountNumber is the lender's number for the loan. Never send it to a model.
	AccountNumber string     `json:"accountNumber,omitempty"`
	CategoryID    *uuid.UUID `json:"categoryId,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
}
