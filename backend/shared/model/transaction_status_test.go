package model

import (
	"slices"
	"testing"
)

func TestTransactionStatus(t *testing.T) {
	const manual, unapproved = TransactionStatusManual, TransactionStatusUnapproved
	const approved, rejected = TransactionStatusApproved, TransactionStatusRejected
	moves := [][2]TransactionStatus{{unapproved, approved}, {unapproved, rejected}, {rejected, unapproved}}
	all := []TransactionStatus{manual, unapproved, approved, rejected}
	for _, from := range append(all, "", "approved", "MAYBE") {
		if got, want := from.Valid(), slices.Contains(all, from); got != want {
			t.Errorf("%q: Valid = %v, want %v", from, got, want)
		}
		for _, to := range all {
			want := slices.Contains(moves, [2]TransactionStatus{from, to})
			if got := from.CanMoveTo(to); got != want {
				t.Errorf("%s -> %s: CanMoveTo = %v, want %v", from, to, got, want)
			}
		}
	}
}
