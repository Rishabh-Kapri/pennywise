package main

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// alias is one learned "CHANNEL | MERCHANT" -> payee mapping.
type alias struct {
	BudgetID   uuid.UUID
	Channel    string
	Merchant   string
	PayeeID    uuid.UUID
	CategoryID *uuid.UUID
	HitCount   int
	LastSeen   time.Time
}

// conflict is a key whose transactions went to more than one payee. The
// majority payee was learned; the user may want to look at the rest.
type conflict struct {
	Key    string
	Payees map[uuid.UUID]int
}

type aliasKey struct {
	BudgetID          uuid.UUID
	Channel, Merchant string
}

type payeeVotes struct {
	Count      int
	Categories map[uuid.UUID]int
	LastSeen   time.Time
}

// learnAliases picks, for each key, the payee most of its transactions were
// filed under (ties: the most recently seen), and that payee's most common
// category among them.
func learnAliases(parsed []parsedTxn) ([]alias, []conflict) {
	votes := map[aliasKey]map[uuid.UUID]*payeeVotes{}
	for _, p := range parsed {
		if p.LookupKey() == "" || p.PayeeID == nil {
			continue
		}
		k := aliasKey{p.BudgetID, p.Channel, p.Merchant}
		if votes[k] == nil {
			votes[k] = map[uuid.UUID]*payeeVotes{}
		}
		v := votes[k][*p.PayeeID]
		if v == nil {
			v = &payeeVotes{Categories: map[uuid.UUID]int{}}
			votes[k][*p.PayeeID] = v
		}
		v.Count++
		if p.CategoryID != nil {
			v.Categories[*p.CategoryID]++
		}
		if seen := seenAt(p); seen.After(v.LastSeen) {
			v.LastSeen = seen
		}
	}

	keys := slices.SortedFunc(maps.Keys(votes), func(a, b aliasKey) int {
		return cmp.Or(
			strings.Compare(a.BudgetID.String(), b.BudgetID.String()),
			strings.Compare(a.Channel, b.Channel),
			strings.Compare(a.Merchant, b.Merchant),
		)
	})

	var aliases []alias
	var conflicts []conflict
	for _, k := range keys {
		byPayee := votes[k]
		var bestPayee uuid.UUID
		var best *payeeVotes
		for payee, v := range byPayee {
			if best == nil || v.Count > best.Count ||
				(v.Count == best.Count && v.LastSeen.After(best.LastSeen)) ||
				(v.Count == best.Count && v.LastSeen.Equal(best.LastSeen) && payee.String() < bestPayee.String()) {
				bestPayee, best = payee, v
			}
		}
		a := alias{
			BudgetID: k.BudgetID, Channel: k.Channel, Merchant: k.Merchant,
			PayeeID: bestPayee, CategoryID: topCategory(best.Categories),
			HitCount: best.Count, LastSeen: best.LastSeen,
		}
		aliases = append(aliases, a)
		if len(byPayee) > 1 {
			c := conflict{Key: k.Channel + " | " + k.Merchant, Payees: map[uuid.UUID]int{}}
			for payee, v := range byPayee {
				c.Payees[payee] = v.Count
			}
			conflicts = append(conflicts, c)
		}
	}
	return aliases, conflicts
}

func topCategory(counts map[uuid.UUID]int) *uuid.UUID {
	var top *uuid.UUID
	for id, n := range counts {
		if top == nil || n > counts[*top] || (n == counts[*top] && id.String() < top.String()) {
			top = &id
		}
	}
	return top
}

// seenAt is when the source says the payment happened, else the
// transaction's own date.
func seenAt(p parsedTxn) time.Time {
	if p.OccurredAt != nil {
		return *p.OccurredAt
	}
	if p.OccurredOn != nil {
		return *p.OccurredOn
	}
	t, _ := time.Parse(time.DateOnly, p.Date)
	return t
}

func insertAliases(ctx context.Context, tx pgx.Tx, aliases []alias, rep *report) error {
	if len(aliases) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, a := range aliases {
		var lastSeen any
		if !a.LastSeen.IsZero() {
			lastSeen = a.LastSeen
		}
		batch.Queue(insertAliasSQL, a.BudgetID, a.Channel, a.Merchant, a.PayeeID, a.CategoryID, a.HitCount, lastSeen)
	}
	results := tx.SendBatch(ctx, batch)
	for _, a := range aliases {
		tag, err := results.Exec()
		if err != nil {
			results.Close()
			return fmt.Errorf("insert alias %s | %s: %w", a.Channel, a.Merchant, err)
		}
		if tag.RowsAffected() == 1 {
			rep.AliasesInserted++
		} else {
			rep.AliasesExisting++
		}
	}
	return results.Close()
}

// payeeNames names the payees in conflicts, for the report.
func payeeNames(ctx context.Context, tx pgx.Tx, conflicts []conflict) (map[uuid.UUID]string, error) {
	var ids []uuid.UUID
	for _, c := range conflicts {
		for id := range c.Payees {
			ids = append(ids, id)
		}
	}
	names := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return names, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, name FROM payees WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("load payee names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan payee name: %w", err)
		}
		names[id] = name
	}
	return names, rows.Err()
}
