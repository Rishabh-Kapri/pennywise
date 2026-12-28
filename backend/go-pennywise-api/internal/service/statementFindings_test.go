package service

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestStatementFindings(t *testing.T) {
	end := "2026-12-31"
	section := model.StatementSection{PeriodEnd: &end}
	txn := model.StatementLedgerTxn{ID: uuid.New(), Date: "2027-01-01", Amount: -450, PayeeName: "Grocer", Refs: []string{"REF123"}}
	row := model.StatementRow{Date: end, Amount: 450, Direction: model.StatementDebit}
	match := model.StatementMatch{Row: row, Transaction: txn, Kind: model.StatementMatchExact}
	extra := txn
	extra.ID = uuid.New()
	extra.Date = end
	rec := model.StatementSectionReconciliation{Matched: []model.StatementMatch{match}, LedgerOnly: []model.StatementLedgerTxn{extra}}
	got := statementFindings(rec, section)
	require.Len(t, got, 2)
	require.Equal(t, "late_posting", got[0].Kind)
	require.Equal(t, 450., got[0].Delta)
	require.Equal(t, "duplicate_ref", got[1].Kind)
	require.Equal(t, txn.ID, got[1].Related.ID)
	rec.Matched[0].Transaction.Date = end
	rec.LedgerOnly[0].Refs = []string{"OTHER123"}
	require.Empty(t, statementFindings(rec, section))
	rec.LedgerOnly[0].Refs = nil
	require.Equal(t, "duplicate_payee", statementFindings(rec, section)[0].Kind)
	rec.LedgerOnly[0].Amount = 450
	require.Empty(t, statementFindings(rec, section))
	rec.Matched[0].Kind = model.StatementMatchAmountDiffers
	rec.Matched[0].Transaction.Amount = -460
	require.Equal(t, -10., statementFindings(rec, section)[0].Delta)
}
