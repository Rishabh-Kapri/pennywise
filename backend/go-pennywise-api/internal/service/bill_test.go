package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/stretchr/testify/require"
)

type fakeBillRepo struct {
	repository.BillRepository
	added []model.Date
}

func (f *fakeBillRepo) AddOccurrence(_ context.Context, _ model.RecurringTransaction, on model.Date) error {
	f.added = append(f.added, on)
	return nil
}

func TestBillsExpectOccurrences(t *testing.T) {
	bills, rules := &fakeBillRepo{}, &fakeRecurringRepo{rule: monthlyRule(model.Date(dayFrom(-200)), 0)}
	rules.rule.Frequency, rules.rule.IntervalCount = model.RecurringFrequencyWeekly, 1
	s := Bills{Repo: bills, Rules: rules}
	require.NoError(t, s.expect(t.Context(), rules.rule, dayFrom(0), dayFrom(billHorizonDays)))
	// Four weeks back, today's week and five ahead; the older backlog is skipped.
	require.Equal(t, model.Date(dayFrom(-25)), bills.added[0])
	require.Equal(t, model.Date(dayFrom(31)), bills.added[len(bills.added)-1])
	require.Len(t, bills.added, 9)
	require.Equal(t, model.Date(dayFrom(3)), rules.rule.NextDate, "the rule stops at its next date still ahead")

	end := rules.rule.NextDate
	rules.rule.EndDate = &end
	bills.added = nil
	require.NoError(t, s.expect(t.Context(), rules.rule, dayFrom(0), dayFrom(billHorizonDays)))
	require.Equal(t, []model.Date{end}, bills.added)
}
