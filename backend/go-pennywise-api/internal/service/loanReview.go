package service

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
)

// loanReviews groups the payments that match no EMI total by amount and
// suggested split, so one answer covers all of them. Newest group first.
func loanReviews(links model.LoanLinks, loans []model.LoanBalanceInput) []model.LoanReview {
	inputs := map[uuid.UUID]model.LoanBalanceInput{}
	for _, l := range loans {
		inputs[l.AccountID] = l
	}
	emiOn := func(account uuid.UUID, day string) float64 {
		// newest first
		for _, t := range links.Terms {
			if t.AccountID == account && t.EffectiveOn <= day {
				return t.Amount
			}
		}
		return 0
	}
	groups := map[string]*model.LoanReview{}
	reviews := []*model.LoanReview{}
	for _, p := range links.Payments { // newest first
		if !p.Review {
			continue
		}
		parts, reason := suggestSplit(p, links.Payments, inputs, emiOn)
		key := fmt.Sprint(p.SourceID, p.Total, reason, parts)
		g := groups[key]
		if g == nil {
			g = &model.LoanReview{SourceID: p.SourceID, Total: p.Total, Reason: reason, Parts: parts}
			groups[key] = g
			reviews = append(reviews, g)
		}
		g.Payments = append(g.Payments, model.LoanPaymentRef{ID: p.ID, Version: p.Version, Date: p.Date})
	}
	result := make([]model.LoanReview, 0, len(reviews))
	for _, g := range reviews {
		slices.Reverse(g.Payments)
		g.CanContinue = g.Reason != "interest" && g.Reason != "single" && canContinue(links, *g)
		result = append(result, *g)
	}
	return result
}

// canContinue says whether a split can become the EMIs from its first payment
// on without changing a payment that already matches or a later change.
func canContinue(links model.LoanLinks, g model.LoanReview) bool {
	from := g.Payments[0].Date
	open := slices.ContainsFunc(links.Plans, func(p model.LoanSplit) bool {
		return p.SourceID == g.SourceID && p.EndedOn == nil && p.EffectiveOn <= from
	})
	if !open {
		return false
	}
	for _, p := range links.Payments {
		if p.SourceID == g.SourceID && p.Date >= from && !p.Manual && !p.Review {
			return false
		}
	}
	for _, t := range links.Terms {
		if slices.ContainsFunc(g.Parts, func(x model.LoanPart) bool { return x.AccountID == t.AccountID }) &&
			(t.EffectiveOn > from || t.Base && t.EffectiveOn == from) {
			return false
		}
	}
	return true
}

func suggestSplit(p model.LoanPayment, all []model.LoanPayment, loans map[uuid.UUID]model.LoanBalanceInput,
	emiOn func(uuid.UUID, string) float64) ([]model.LoanPart, string) {
	emis := make([]float64, len(p.Parts))
	sum, largest := 0.0, 0
	for i, x := range p.Parts {
		emis[i] = emiOn(x.AccountID, p.Date)
		sum += emis[i]
		if emis[i] > emis[largest] {
			largest = i
		}
	}
	if parts := interestSplit(p, loans, emis); parts != nil {
		return parts, "interest"
	}
	// base plus what is left, shared by weight. Every paisa lands somewhere.
	if math.Abs(p.Total-sum) <= 2 {
		return withRest(p, emis, largest), "rounding"
	}
	for i, emi := range emis {
		if emi > 0 && math.Abs(p.Total-emi) <= 2 {
			return withRest(p, make([]float64, len(emis)), i), "single"
		}
	}
	for _, q := range all {
		if q.Manual && !q.Review && q.SourceID == p.SourceID && q.Total == p.Total && len(q.Parts) == len(p.Parts) {
			return slices.Clone(q.Parts), "earlier"
		}
	}
	if p.Total >= sum-emis[largest] {
		return withRest(p, emis, largest), ""
	}
	return shared(p, make([]float64, len(emis)), emis), ""
}

// interestSplit recognises what a lender charges from the disbursal to the start
// of the first EMI's month: on its own, beside another loan's EMI, or added to
// the first EMI.
func interestSplit(p model.LoanPayment, loans map[uuid.UUID]model.LoanBalanceInput, emis []float64) []model.LoanPart {
	for _, withFirst := range []bool{false, true} {
		base, interest := make([]float64, len(emis)), make([]float64, len(emis))
		expected, charged, slack := 0.0, 0.0, 0.0
		for i, x := range p.Parts {
			base[i] = emis[i]
			loan, ok := loans[x.AccountID]
			if !ok {
				return nil
			}
			start, err := time.Parse(time.DateOnly, loan.StartDate)
			if err == nil && loan.FirstPayment != nil {
				if first, err := time.Parse(time.DateOnly, *loan.FirstPayment); err == nil {
					month, firstMonth := p.Date[:7], first.Format("2006-01")
					from, to := interestPeriod(loan, first, month)
					if month == firstMonth && withFirst {
						from, to = start, from
					} else if month <= firstMonth {
						base[i] = 0
						if from.Before(start) {
							from = start
						}
					} else {
						to = from
					}
					if days := to.Sub(from).Hours() / 24; days > 0 {
						interest[i] = loan.OriginalBalance * loan.InterestRate / 100 / 365 * days
						slack += interestSlack(loan.OriginalBalance, loan.InterestRate)
					}
				}
			}
			expected += base[i] + interest[i]
			charged += interest[i]
		}
		if charged > 0 && math.Abs(p.Total-expected) <= slack {
			if parts := shared(p, base, interest); !slices.ContainsFunc(parts, func(x model.LoanPart) bool { return x.Amount < 0 }) {
				return parts
			}
		}
	}
	return nil
}

func cents(v float64) int64 { return int64(math.Round(v * 100)) }

// withRest gives each loan its base, and loan i whatever remains.
func withRest(p model.LoanPayment, base []float64, i int) []model.LoanPart {
	weights := make([]float64, len(base))
	weights[i] = 1
	return shared(p, base, weights)
}

// shared gives each loan its base plus a share of the rest by weight, and always
// adds up to the payment.
func shared(p model.LoanPayment, base, weights []float64) []model.LoanPart {
	rest, total, last := cents(p.Total), 0.0, 0
	for i := range base {
		rest -= cents(base[i])
		total += weights[i]
		if weights[i] > 0 {
			last = i
		}
	}
	parts, left := make([]model.LoanPart, len(base)), rest
	for i, x := range p.Parts {
		share := int64(0)
		if total > 0 {
			share = int64(math.Round(float64(rest) * weights[i] / total))
		}
		left -= share
		parts[i] = model.LoanPart{AccountID: x.AccountID, Amount: float64(cents(base[i])+share) / 100}
	}
	parts[last].Amount = float64(cents(parts[last].Amount)+left) / 100
	return parts
}

// Review saves confirmed splits together: all of them, or none.
func (s LoanLinks) Review(ctx context.Context, revision int64, decisions []model.LoanDecision) error {
	count := 0
	for _, d := range decisions {
		seen, positive, ok := checkParts(d.Parts)
		if !ok || !positive || len(d.Parts) < 2 || len(d.Parts) > 20 || !seen[d.SourceID] || len(d.Payments) == 0 {
			return ErrInvalidSplit
		}
		for _, p := range d.Payments {
			if _, err := time.Parse(time.DateOnly, p.Date); err != nil || p.Version == 0 || p.ID == uuid.Nil {
				return ErrInvalidSplit
			}
		}
		count += len(d.Payments)
	}
	if count == 0 || count > 1000 {
		return ErrInvalidSplit
	}
	b := utils.MustBudgetID(ctx)
	op := operation(ctx, "ALLOCATE_LOAN_PAYMENT")
	return s.Audit.Do(ctx, op, func(ctx context.Context) error {
		// The first save checks this revision, so the rates read here are the ones the client saw.
		links, err := s.Repo.Links(ctx, b)
		if err != nil {
			return err
		}
		save := func(split model.LoanSplit) error {
			split.Kind, split.Revision = "terms", revision
			revision, err = s.Repo.SaveSplit(ctx, op, split)
			return err
		}
		for _, d := range decisions {
			if d.Continue {
				if err := continueSplit(links, d, save); err != nil {
					return err
				}
				continue
			}
			for _, p := range d.Payments {
				parts := slices.Clone(d.Parts)
				for i := range parts {
					parts[i].Rate = 0
				}
				if err := save(model.LoanSplit{SourceID: d.SourceID, EffectiveOn: p.Date,
					PaymentID: &p.ID, PaymentVersion: p.Version, Parts: parts}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// continueSplit records each share as that loan's EMI from the first payment.
// The rate stays as it was.
func continueSplit(links model.LoanLinks, d model.LoanDecision, save func(model.LoanSplit) error) error {
	slices.SortFunc(d.Payments, func(a, b model.LoanPaymentRef) int { return cmp.Compare(a.Date, b.Date) })
	total := 0.0
	for _, x := range d.Parts {
		total += x.Amount
	}
	for _, p := range d.Payments {
		i := slices.IndexFunc(links.Payments, func(q model.LoanPayment) bool {
			return q.ID == p.ID && q.Version == p.Version && q.Date == p.Date && q.SourceID == d.SourceID
		})
		if i < 0 || !links.Payments[i].Review {
			return repository.ErrAuditConflict
		}
		if cents(links.Payments[i].Total) != cents(total) {
			return ErrInvalidSplit
		}
	}
	if !canContinue(links, model.LoanReview{SourceID: d.SourceID, Parts: d.Parts, Payments: d.Payments}) {
		return repository.ErrAuditConflict
	}
	from := d.Payments[0].Date
	for _, x := range d.Parts {
		i := slices.IndexFunc(links.Terms, func(t model.LoanTermRow) bool { return t.AccountID == x.AccountID && t.EffectiveOn <= from })
		if i < 0 {
			return repository.ErrAuditConflict
		}
		if links.Terms[i].Amount == x.Amount {
			continue
		}
		if err := save(model.LoanSplit{SourceID: x.AccountID, EffectiveOn: from,
			Parts: []model.LoanPart{{AccountID: x.AccountID, Amount: x.Amount, Rate: links.Terms[i].Rate}}}); err != nil {
			return err
		}
	}
	return nil
}
