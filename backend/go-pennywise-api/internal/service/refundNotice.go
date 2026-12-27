package service

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// Notices lists refunds shops announced, for the user to expect or dismiss.
func (s ExpectedPayments) Notices(ctx context.Context) ([]model.RefundNotice, error) {
	list, err := s.Repo.RefundNotices(ctx, utils.MustBudgetID(ctx))
	for i := range list {
		list[i].Likely = likelyPurchase(list[i])
	}
	return list, err
}

// likelyPurchase is the only payment it could be, or the only one of exactly
// that price. Between others the user chooses.
func likelyPurchase(n model.RefundNotice) *uuid.UUID {
	var exact []uuid.UUID
	for _, p := range n.Purchases {
		if math.Abs(p.Amount+n.Amount) < 0.005 {
			exact = append(exact, p.ID)
		}
	}
	switch {
	case len(exact) == 1:
		return &exact[0]
	case len(n.Purchases) == 1:
		return &n.Purchases[0].ID
	}
	return nil
}

// SaveNotice keeps what a shop's message said about a refund. One that can't be
// right is dropped rather than shown.
func (s ExpectedPayments) SaveNotice(ctx context.Context, budget uuid.UUID, r model.RefundRead) error {
	r.Party = strings.TrimSpace(r.Party)
	if r.Party == "" || len(r.Party) > 200 || len(r.Reference) > 100 || !validMoney(r.Amount) || r.SourceKey == "" {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, r.ReceivedOn); err != nil {
		r.ReceivedOn = dayFrom(0)
	}
	if _, err := time.Parse(time.DateOnly, r.DueDate); err != nil {
		r.DueDate = ""
	}
	return s.Tx.Do(ctx, func(ctx context.Context) error { return s.Repo.SaveRefundNotice(ctx, budget, r) })
}

// AcceptNotice starts expecting an announced refund, for the purchase the user
// picked or for none.
func (s ExpectedPayments) AcceptNotice(ctx context.Context, id uuid.UUID, purchase *uuid.UUID) (expected uuid.UUID, err error) {
	op := operation(ctx, "EXPECT_PAYMENT")
	err = s.Audit.Do(ctx, op, func(ctx context.Context) error {
		expected, err = s.Repo.AcceptRefundNotice(ctx, op, id, purchase)
		return err
	})
	return expected, err
}

func (s ExpectedPayments) DismissNotice(ctx context.Context, id uuid.UUID) error {
	return s.Repo.DismissRefundNotice(ctx, utils.MustBudgetID(ctx), id)
}
