package service

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// monthsApart counts months from one YYYY-MM to another.
func monthsApart(from, to string) int {
	a, errA := time.Parse("2006-01", from)
	b, errB := time.Parse("2006-01", to)
	if errA != nil || errB != nil {
		return 0
	}
	return (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
}

// goalNeed is what a target asks for in a month, given what was carried in. It
// follows getGoalProgress in the web app. due says the money goes out that month.
func goalNeed(g model.CategoryGoal, month string, carried float64) (need float64, due bool) {
	if monthsApart(g.CreationMonth, month) < 0 || g.SnoozedMonth == month {
		return 0, false
	}
	have := math.Max(carried, 0)
	spread := func(until string) float64 {
		left := max(monthsApart(month, until)+1, 1)
		return math.Ceil(math.Round(math.Max(g.Target-have, 0)/float64(left)*1e6)/1e4) / 100
	}
	switch g.Type {
	case model.GoalTypeMonthlyFunding:
		return g.Target, false
	case model.GoalTypeDebt:
		return g.Target, true
	case model.GoalTypeTargetBalance:
		return 0, false // no deadline, so no month asks for it
	case model.GoalTypeTargetBalanceByDate:
		return spread(g.TargetMonth), false
	}
	step := max(g.CadenceFrequency, 1)
	switch {
	case g.Cadence == model.GoalCadenceWeekly:
		first, _ := time.Parse("2006-01", month)
		weekday, days := 0, 0
		if g.Day != nil {
			weekday = *g.Day
		}
		for d := first; d.Month() == first.Month(); d = d.AddDate(0, 0, 1) {
			if int(d.Weekday()) == weekday {
				days++
			}
		}
		need = g.Target * float64(days)
	case (g.Cadence == model.GoalCadenceMonthly || g.Cadence == "") && step == 1:
		need = g.Target
	default:
		on := g.TargetMonth
		if behind := monthsApart(on, month); behind > 0 {
			if g.Cadence == model.GoalCadenceNone {
				return 0, false
			}
			if g.Cadence == model.GoalCadenceYearly {
				step *= 12
			}
			on = addMonthsToKey(on, (behind+step-1)/step*step)
		}
		return spread(on), on == month
	}
	if g.NeedsWholeAmount {
		need = math.Max(need-have, 0)
	}
	return paise(need), true
}

// previewMonths says what each coming month will ask for and what income is
// expected to pay for it. A category asks once: for its target, its known
// payments or its usual spending, whichever is the most.
func previewMonths(in forecastInput, n int) model.MonthPreviews {
	out := model.MonthPreviews{ReadyToAssign: in.Base.ReadyToAssign, Months: []model.MonthPreview{}}
	first := addMonthsToKey(in.Today[:7], 1)
	items, _ := expectedItems(in, monthEnd(addMonthsToKey(in.Today[:7], n)))
	known := map[uuid.UUID]bool{}
	carried := map[uuid.UUID]float64{}
	for _, c := range in.Base.Categories {
		known[c.ID], carried[c.ID] = true, c.Available
	}
	for i := range n {
		month := addMonthsToKey(first, i)
		p := model.MonthPreview{Month: month, Lines: []model.PreviewLine{}}
		committed := map[uuid.UUID]float64{}
		for _, item := range items {
			switch {
			case item.Date[:7] != month || item.ToAccountID != nil:
			case item.Kind == "posted" && (item.Amount > 0 || item.CategoryID == nil || !known[*item.CategoryID]):
				// Ready to Assign has it already, whatever its date.
			case item.Amount > 0:
				p.Income += item.Amount
			case item.CategoryID != nil && known[*item.CategoryID]:
				committed[*item.CategoryID] -= item.Amount
			default:
				p.Lines = append(p.Lines, model.PreviewLine{Name: item.Name, Needed: -item.Amount, Why: "commitment"})
			}
		}
		for _, c := range in.Base.Categories {
			line := model.PreviewLine{Name: c.Name, Assigned: c.Assigned[month], Needed: committed[c.ID], Why: "commitment"}
			id := c.ID
			line.ID = &id
			spends := true
			if c.Goal != nil {
				need, due := goalNeed(*c.Goal, month, carried[c.ID])
				if need >= line.Needed {
					line.Needed, line.Why = need, "target"
				}
				spends = due
			} else if c.Usual > line.Needed {
				line.Needed, line.Why = c.Usual, "usual"
			}
			// What was overspent is made good once, in the first month.
			over := math.Min(carried[c.ID], 0)
			line.Needed, line.Overspent = paise(line.Needed-over), paise(-over)
			carried[c.ID] += math.Max(line.Needed, line.Assigned)
			if spends {
				carried[c.ID] = 0
			} else {
				carried[c.ID] -= committed[c.ID]
			}
			if line.Needed > 0 || line.Assigned != 0 {
				p.Lines = append(p.Lines, line)
			}
		}
		for _, l := range p.Lines {
			p.Needed += l.Needed
			p.Assigned += l.Assigned
			p.ToAssign += math.Max(l.Needed-l.Assigned, 0)
		}
		p.Income, p.Needed, p.Assigned, p.ToAssign = paise(p.Income), paise(p.Needed), paise(p.Assigned), paise(p.ToAssign)
		slices.SortStableFunc(p.Lines, func(a, b model.PreviewLine) int {
			return cmp.Or(cmp.Compare(b.Needed, a.Needed), cmp.Compare(a.Name, b.Name))
		})
		out.Months = append(out.Months, p)
	}
	return out
}
