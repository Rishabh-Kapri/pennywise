package agenttools

import "time"

// period is a range of days, both ends included.
type period struct {
	Start string `json:"start_date"`
	End   string `json:"end_date"`
}

func (p period) times() (start, end time.Time) {
	start, _ = time.Parse(time.DateOnly, p.Start)
	end, _ = time.Parse(time.DateOnly, p.End)
	return start, end
}

func firstOfMonth(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func lastOfMonth(t time.Time) time.Time { return firstOfMonth(t).AddDate(0, 1, -1) }

func between(start, end time.Time) period {
	return period{start.Format(time.DateOnly), end.Format(time.DateOnly)}
}

// thisMonth is the month up to today.
func (r *request) thisMonth() period { return between(firstOfMonth(r.today), r.today) }

func parseDay(field, value string) (time.Time, error) {
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return day, wrong("%s must be a date like 2026-04-30.", field)
	}
	return day, nil
}

// period reads a range. Without dates it is this month so far.
func (r *request) period(start, end string) (period, error) {
	from, to := firstOfMonth(r.today), r.today
	var err error
	if end != "" {
		if to, err = parseDay("end_date", end); err != nil {
			return period{}, err
		}
		from = firstOfMonth(to)
	}
	if start != "" {
		if from, err = parseDay("start_date", start); err != nil {
			return period{}, err
		}
	}
	if from.After(to) {
		return period{}, wrong("start_date is after end_date.")
	}
	if to.After(from.AddDate(10, 0, 0)) {
		return period{}, wrong("The period can be at most 10 years.")
	}
	return between(from, to), nil
}

func monthsFrom(start, end time.Time) int {
	return (end.Year()-start.Year())*12 + int(end.Month()) - int(start.Month()) + 1
}

// wholeMonths is how many full months the period is made of, 0 if it isn't.
func (p period) wholeMonths() int {
	start, end := p.times()
	if start.Day() != 1 || !end.Equal(lastOfMonth(end)) {
		return 0
	}
	return monthsFrom(start, end)
}

// previous is the period to compare with. One that starts on the 1st is
// compared with the same days of the months before it, any other with as many
// days just before.
func (p period) previous() period {
	start, end := p.times()
	if start.Day() != 1 {
		return between(start.AddDate(0, 0, -int(end.Sub(start).Hours()/24)-1), start.AddDate(0, 0, -1))
	}
	months := monthsFrom(start, end)
	last := lastOfMonth(firstOfMonth(end).AddDate(0, -months, 0))
	if !end.Equal(lastOfMonth(end)) && end.Day() < last.Day() {
		last = last.AddDate(0, 0, end.Day()-last.Day())
	}
	return between(start.AddDate(0, -months, 0), last)
}

// months lists the period's months, YYYY-MM.
func (p period) months() []string {
	start, end := p.times()
	var out []string
	for m := firstOfMonth(start); !m.After(end); m = m.AddDate(0, 1, 0) {
		out = append(out, m.Format("2006-01"))
	}
	return out
}
