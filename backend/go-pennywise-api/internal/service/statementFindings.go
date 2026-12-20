package service

import (
	"math"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// Match only leftovers against payments already accounted for. Two purchases
// each backed by their own statement row are not duplicate candidates.
func statementFindings(rec model.StatementSectionReconciliation, section model.StatementSection) []model.StatementFinding {
	var out []model.StatementFinding
	cutoff := section.PeriodEnd
	if cutoff == nil {
		cutoff = section.StatementDate
	}
	byAmount := map[int64][]model.StatementLedgerTxn{}
	cents := func(n float64) int64 { return int64(math.Round(n * 100)) }
	for _, m := range rec.Matched {
		for _, t := range append([]model.StatementLedgerTxn{m.Transaction}, m.Others...) {
			byAmount[cents(t.Amount)] = append(byAmount[cents(t.Amount)], t)
			if cutoff != nil && t.Date > *cutoff && m.Row.Date <= *cutoff && len(m.OtherRows) == 0 && len(m.Others) == 0 {
				out = append(out, model.StatementFinding{Kind: "late_posting", Entry: t, Row: &m.Row, Delta: -m.Row.SignedAmount()})
			}
		}
		if m.Kind == model.StatementMatchAmountDiffers && len(m.Others) == 0 && len(m.OtherRows) == 0 && cutoff != nil && m.Transaction.Date <= *cutoff && m.Row.Date <= *cutoff {
			out = append(out, model.StatementFinding{Kind: "amount", Entry: m.Transaction, Row: &m.Row, Delta: roundCents(m.Transaction.Amount - m.Row.SignedAmount())})
		}
	}
	for _, t := range rec.LedgerOnly {
		candidates := byAmount[cents(t.Amount)]
		var best *model.StatementLedgerTxn
		bestScore := 0
		for i := range candidates {
			other := &candidates[i]
			days := absDayDiff(t.Date, other.Date)
			if days < 0 || days > statementMatchWindowDays {
				continue
			}
			score := 0
			if len(t.Refs) > 0 && len(other.Refs) > 0 {
				for _, ref := range t.Refs {
					if ref = strings.TrimSpace(ref); len(ref) >= 6 && hasRef(other.Refs, ref) {
						score = 2
						break
					}
				}
			} else if days == 0 && strings.TrimSpace(t.PayeeName) != "" && strings.EqualFold(t.PayeeName, other.PayeeName) {
				score = 1
			}
			if score > bestScore {
				best, bestScore = other, score
			}
		}
		if best != nil {
			kind := "duplicate_payee"
			if bestScore == 2 {
				kind = "duplicate_ref"
			}
			out = append(out, model.StatementFinding{Kind: kind, Entry: t, Related: best, Delta: t.Amount})
		}
		byAmount[cents(t.Amount)] = append(candidates, t)
	}
	return out
}
