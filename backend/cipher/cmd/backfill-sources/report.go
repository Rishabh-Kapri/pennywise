package main

import (
	"cmp"
	"fmt"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils/narration"
)

type report struct {
	DryRun       bool
	Transactions int
	ByKind       map[string]int
	ByChannel    map[string]int
	NoKey        []uuid.UUID // transactions whose text gave no lookup key
	NoPayee      int         // keyed, but the transaction has no payee to learn
	// EmailsSkipped: transactions whose text is an alert email, not a statement line.
	EmailsSkipped int
	// StatementMatched: statement lines whose import row filled in amount,
	// direction, date, currency and account.
	StatementMatched int
	SourcesInserted  int
	SourcesExisting  int
	SourcesReparsed  int // parsed again with a different result, updated
	AliasesInserted  int
	AliasesExisting  int
	Conflicts        []conflict
	PayeeNames       map[uuid.UUID]string
}

func newReport(dryRun bool) *report {
	return &report{DryRun: dryRun, ByKind: map[string]int{}, ByChannel: map[string]int{}}
}

func (r *report) countParsed(row txnRow, p narration.Parsed) {
	r.ByKind[p.Kind]++
	if p.LookupKey() == "" {
		r.NoKey = append(r.NoKey, row.ID)
		return
	}
	r.ByChannel[p.Channel]++
	if row.PayeeID == nil {
		r.NoPayee++
	}
}

func (r *report) print() {
	if r.DryRun {
		fmt.Println("DRY RUN: everything below was rolled back")
	}
	fmt.Printf("transactions with bank text: %d\n", r.Transactions)
	fmt.Printf("  by kind:    %v\n", r.ByKind)
	fmt.Printf("  by channel: %v\n", r.ByChannel)
	fmt.Printf("  no lookup key: %d\n", len(r.NoKey))
	for i, id := range r.NoKey {
		if i == 10 {
			fmt.Printf("    ... and %d more\n", len(r.NoKey)-10)
			break
		}
		fmt.Printf("    %s\n", id)
	}
	fmt.Printf("  keyed but no payee: %d\n", r.NoPayee)
	fmt.Printf("  statement lines matched to their import row: %d of %d\n", r.StatementMatched, r.ByKind[narration.KindStatementLine])
	fmt.Printf("  alert emails skipped: %d\n", r.EmailsSkipped)
	fmt.Printf("sources: %d inserted, %d updated by re-parsing, %d unchanged\n",
		r.SourcesInserted, r.SourcesReparsed, r.SourcesExisting)
	fmt.Printf("aliases: %d inserted, %d already present\n", r.AliasesInserted, r.AliasesExisting)
	if len(r.Conflicts) > 0 {
		fmt.Printf("keys filed under several payees (majority learned): %d\n", len(r.Conflicts))
		for _, c := range r.Conflicts {
			fmt.Printf("  %s ->", c.Key)
			for id, n := range c.Payees {
				fmt.Printf(" %q×%d", cmp.Or(r.PayeeNames[id], id.String()), n)
			}
			fmt.Println()
		}
	}
}
