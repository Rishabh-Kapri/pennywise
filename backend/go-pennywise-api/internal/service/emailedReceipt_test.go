package service

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestClearPayment(t *testing.T) {
	payment := func(amount float64, named bool, days int) model.EmailedReceiptPayment {
		return model.EmailedReceiptPayment{ReceiptPayment: model.ReceiptPayment{ID: uuid.New(), Amount: amount}, Named: named, Days: days}
	}
	list := func(p ...model.EmailedReceiptPayment) []model.EmailedReceiptPayment { return p }
	for name, tt := range map[string]struct {
		amount   float64
		payments []model.EmailedReceiptPayment
		want     int // -1: a person decides
	}{
		"none yet":                      {342, nil, -1},
		"to the shop, weeks ago":        {342, list(payment(342, true, 20)), 0},
		"to the shop, among others":     {342, list(payment(342, false, 0), payment(342, true, 2)), 1},
		"twice to the shop":             {342, list(payment(342, true, 0), payment(342, true, 1)), -1},
		"a name we don't know, close":   {342, list(payment(342, false, 1)), 0},
		"a name we don't know, far off": {342, list(payment(342, false, 9)), -1},
		"a round amount, another name":  {500, list(payment(500, false, 0)), -1},
		"a round amount to the shop":    {500, list(payment(500, true, 0)), 0},
		"nearly the amount":             {342, list(payment(342.5, true, 0)), -1},
	} {
		got := clearPayment(tt.amount, tt.payments)
		if tt.want < 0 {
			require.Nil(t, got, name)
			continue
		}
		require.NotNil(t, got, name)
		require.Equal(t, tt.payments[tt.want].ID, *got, name)
	}
}

func TestBoughtOn(t *testing.T) {
	received := time.Date(2026, 12, 31, 11, 0, 0, 0, time.Local)
	for date, want := range map[string]string{
		"2026-12-29": "2026-12-29", "": "2026-12-31", "2027-01-04": "2026-12-31", "2020-12-29": "2026-12-31",
	} {
		require.Equal(t, want, boughtOn(date, received), date)
	}
}
