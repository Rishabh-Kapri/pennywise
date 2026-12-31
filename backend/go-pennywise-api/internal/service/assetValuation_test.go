package service

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type savedValuations struct {
	repository.AssetValuationRepository
	days []string
}

func (f *savedValuations) SaveValuation(_ context.Context, _ model.AuditOperation, _ uuid.UUID, asOf string, _ *float64) error {
	f.days = append(f.days, asOf)
	return nil
}

// Today is the server's calendar day, at any time of that day.
func TestValuationDayIsNotAfterToday(t *testing.T) {
	local := time.Local
	t.Cleanup(func() { time.Local = local })
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	require.NoError(t, err)

	for _, tc := range []struct {
		now             string // a UTC instant
		zone            *time.Location
		today, tomorrow string
	}{
		{"2026-12-30T18:29:59Z", kolkata, "2026-12-30", "2026-12-31"}, // 23:59:59 in Kolkata
		{"2026-12-30T18:30:00Z", kolkata, "2026-12-31", "2027-01-01"}, // midnight in Kolkata, still the 30th in UTC
		{"2026-12-30T23:59:59Z", kolkata, "2026-12-31", "2027-01-01"},
		{"2026-12-31T00:00:00Z", kolkata, "2026-12-31", "2027-01-01"}, // midnight in UTC
		{"2026-12-30T18:30:00Z", time.UTC, "2026-12-30", "2026-12-31"},
		{"2026-12-30T23:59:59Z", time.UTC, "2026-12-30", "2026-12-31"},
		{"2026-12-31T00:00:00Z", time.UTC, "2026-12-31", "2027-01-01"},
	} {
		t.Run(tc.zone.String()+" "+tc.now, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.now)
			require.NoError(t, err)
			time.Local = tc.zone
			synctest.Test(t, func(t *testing.T) {
				time.Sleep(time.Until(now)) // the bubble's clock is fake
				repo, audit := &savedValuations{}, &auditFixture{}
				s := AssetValuations{Repo: repo, Audit: audit}
				ctx := budgetCtxWith(uuid.New())
				value := 4200.0

				require.ErrorIs(t, s.Save(ctx, uuid.New(), tc.tomorrow, &value), ErrInvalidValuation)
				require.Empty(t, audit.ops, "a refused value starts no operation")
				require.Empty(t, repo.days, "a refused value is not written")

				require.NoError(t, s.Save(ctx, uuid.New(), tc.today, &value))
				require.Equal(t, []string{tc.today}, repo.days)
				require.Len(t, audit.ops, 1)
			})
		})
	}
}
