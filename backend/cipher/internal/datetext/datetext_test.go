package datetext

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFind(t *testing.T) {
	christmas := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	for _, text := range []string{
		"on 25/12/26 Ref 1", "on 25-12-2026.", "on 2026-12-25:19:12:02", "25-Dec-2026", "25 Dec, 2026 at 10:00", "25 December 2026",
		"Dec 25, 2026 at 10:00", "25th Dec 2026", "25DEC26", "25-DEC-26", "on 25 Dec 19:12", "Dec 25", "12/25/2026", "25.12.26",
	} {
		require.False(t, Contradicts(text, christmas), text)
		if text != "25DEC26" { // the year runs into the month, so only the day is sure
			require.NotEmpty(t, Find(text), text)
		}
		require.True(t, Contradicts(text, christmas.AddDate(0, 0, 1)) || len(Find(text)) == 0, text)
	}
	require.True(t, Contradicts("on 25/12/25", christmas), "another year")
	for _, text := range []string{"Rs.1250.00 paid", "Ref 743091621322", "call 1800-11-1234", "99/99/99", ""} {
		require.Empty(t, Find(text), text)
	}
}
