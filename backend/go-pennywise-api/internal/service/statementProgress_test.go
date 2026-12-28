package service

import (
	"testing"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestStatementProgressReconciled(t *testing.T) {
	acc := uuid.New()
	clean := func() model.StatementSectionReconciliation {
		return model.StatementSectionReconciliation{
			StatementSection: model.StatementSection{AccountID: &acc},
			Matched:          []model.StatementMatch{{Kind: model.StatementMatchExact}},
			BalanceCheck:     &model.StatementBalanceCheck{OK: true},
		}
	}
	if !statementProgress([]model.StatementSectionReconciliation{clean()}, 0).Reconciled {
		t.Fatal("a clean statement is reconciled")
	}

	off := clean()
	off.BalanceCheck = &model.StatementBalanceCheck{OK: false, Difference: 110}
	near := clean()
	near.Matched = []model.StatementMatch{{Kind: model.StatementMatchAmountDiffers}}
	cases := map[string]struct {
		sec     model.StatementSectionReconciliation
		dropped int
	}{
		"balance off":       {off, 0},
		"amount differs":    {near, 0},
		"rows were dropped": {clean(), 2},
	}
	for name, c := range cases {
		if statementProgress([]model.StatementSectionReconciliation{c.sec}, c.dropped).Reconciled {
			t.Errorf("%s: shown as reconciled", name)
		}
	}
}
