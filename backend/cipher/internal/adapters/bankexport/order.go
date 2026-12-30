package bankexport

import sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"

// A one-day export has no date change to show its direction. Prefer
// consistent timestamps, then require a unique running-balance sequence.
func newestFirst(rows []sharedModel.StatementRow) bool {
	first, last := rows[0].Date, rows[len(rows)-1].Date
	if first != last {
		return first > last
	}
	var prev string
	var ascending, descending bool
	forward, backward := true, true
	for i, row := range rows {
		if row.Date != first {
			return false
		}
		if row.Time != "" {
			if prev != "" {
				ascending = ascending || row.Time > prev
				descending = descending || row.Time < prev
			}
			prev = row.Time
		}
		if i == 0 {
			continue
		}
		prior := rows[i-1]
		if prior.Balance == nil || row.Balance == nil {
			forward, backward = false, false
			continue
		}
		forward = forward && round(*prior.Balance+row.SignedAmount()) == *row.Balance
		backward = backward && round(*row.Balance+prior.SignedAmount()) == *prior.Balance
	}
	if ascending || descending {
		return descending && !ascending
	}
	return backward && !forward
}
