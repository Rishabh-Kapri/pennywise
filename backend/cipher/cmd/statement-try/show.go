package main

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/statementcheck"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// show prints what a read found: each account's header, then its rows.
func show(r *read, rows bool) {
	if len(r.Result.Sections) == 0 {
		fmt.Println("  Found nothing.")
		return
	}
	for i, s := range r.Result.Sections {
		fmt.Printf("\n  Account %d: %s %s", i+1, cmp.Or(s.AccountLabel, "-"), s.AccountNumber)
		if s.Kind != "" {
			fmt.Printf(" (%s)", s.Kind)
		}
		fmt.Println()
		field("period", str(s.PeriodStart)+" to "+str(s.PeriodEnd))
		field("statement date", str(s.StatementDate))
		field("opening balance", num(s.OpeningBalance))
		field("closing balance", num(s.ClosingBalance))
		if s.Kind != model.StatementKindBank {
			field("due date", str(s.DueDate))
			field("total due", num(s.TotalDue))
			field("minimum due", num(s.MinimumDue))
			field("credit limit", num(s.CreditLimit))
			field("reward points", rewards(s.Rewards))
		}
		if len(s.EMIPlans) > 0 {
			field("EMI plans", fmt.Sprint(len(s.EMIPlans)))
		}
		field("rows", fmt.Sprint(len(s.Rows)))
		if !rows {
			continue
		}
		for _, row := range s.Rows {
			sign := "-"
			if row.Direction == model.StatementCredit {
				sign = "+"
			}
			extra := ""
			if row.Balance != nil {
				extra += fmt.Sprintf("  bal %.2f", *row.Balance)
			}
			if row.RewardPoints != nil {
				extra += fmt.Sprintf("  pts %d", *row.RewardPoints)
			}
			if row.Page > 0 {
				extra += fmt.Sprintf("  p.%d", row.Page)
			}
			fmt.Printf("    %-10s %s%10.2f  %-40.40s%s\n", row.Date, sign, row.Amount, row.Description, extra)
		}
	}
}

// explainCheck says, per the check's own reasons, why a read did or didn't pass.
func explainCheck(c statementcheck.Result) {
	fmt.Printf(
		"  %d rows; %d of %d accounts could be checked against printed numbers.\n",
		c.Rows,
		c.Verified,
		c.Sections,
	)
	fmt.Println("  An account checks out when opening balance + rows = closing balance (or total due on a card),")
	fmt.Println("  or when every row's printed balance follows from the row before it.")
	if c.OK() {
		fmt.Println("  ✓ Everything checks out.")
		return
	}
	for _, reason := range c.Reasons {
		fmt.Println("  ✗", reason)
	}
}

func compare(a, b statementcheck.Result) string {
	switch {
	case a.OK() != b.OK():
		return "Only one of them checks out; that one wins."
	case (a.Rows > 0) != (b.Rows > 0):
		return "Only one of them found any rows; that one wins."
	case a.GoodRows != b.GoodRows:
		return fmt.Sprintf("Rows in accounts that check out: second %d, first %d. More wins.", a.GoodRows, b.GoodRows)
	case len(a.Reasons) != len(b.Reasons):
		return fmt.Sprintf("Problems: second %d, first %d. Fewer wins.", len(a.Reasons), len(b.Reasons))
	default:
		return fmt.Sprintf("Rows: second %d, first %d. More wins; a tie keeps the first.", a.Rows, b.Rows)
	}
}

func rewards(r *model.StatementRewards) string {
	if r == nil {
		return ""
	}
	var parts []string
	for _, p := range []struct {
		name string
		v    *int
	}{{"opening", r.Opening}, {"earned", r.Earned}, {"redeemed", r.Redeemed}, {"expired", r.Expired}, {"closing", r.Closing}} {
		if p.v != nil {
			parts = append(parts, fmt.Sprintf("%s %d", p.name, *p.v))
		}
	}
	return strings.Join(parts, ", ")
}

func title(s string) { fmt.Printf("\n== %s ==\n", s) }

func field(name, value string) {
	if strings.Trim(value, " to") == "" {
		value = "(not found)"
	}
	fmt.Printf("    %-16s %s\n", name+":", value)
}

func str(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func num(f *float64) string {
	if f == nil {
		return ""
	}
	return fmt.Sprintf("%.2f", *f)
}
