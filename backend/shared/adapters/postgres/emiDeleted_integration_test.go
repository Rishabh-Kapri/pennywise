package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDeletedPurchaseCannotClaimInstalment(t *testing.T) {
	ctx := context.Background()
	for _, scenario := range []string{"deleted before payment", "deleted after matching"} {
		t.Run(scenario, func(t *testing.T) {
			m := newMoneyBudget(t)
			b, card := m.budgetID, uuid.New()
			addAccount(t, m.pool, b, card, "Card", "creditCard")
			repo := NewEMIPlanRepository(m.pool)
			add := func(amount float64, date string) uuid.UUID {
				id := uuid.New()
				mustExec(t, m.pool, "INSERT INTO transactions(id,budget_id,account_id,date,amount,status) VALUES($1,$2,$3,$4,$5,'APPROVED')", id, b, card, date, amount)
				return id
			}
			save := func(purchase uuid.UUID) {
				op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "TEST"}
				require.NoError(t, NewAudit(m.pool).Do(ctx, op, func(tx context.Context) error {
					return repo.SaveEMIPlan(tx, op, model.EMIPlanInput{PurchaseID: purchase, Months: 6, Instalment: 4603, FirstDate: "2026-12-20"})
				}))
			}
			old := add(-27618, "2026-11-13")
			save(old)
			remove := func() { mustExec(t, m.pool, "UPDATE transactions SET deleted=true WHERE id=$1", old) }
			if scenario == "deleted before payment" {
				remove()
			}
			payment := add(-4603, "2026-12-20")
			require.NoError(t, repo.MatchInstalments(ctx, b))
			var linked bool
			require.NoError(t, m.pool.QueryRow(ctx, "SELECT EXISTS (SELECT FROM emi_instalments WHERE transaction_id=$1)", payment).Scan(&linked))
			require.Equal(t, scenario == "deleted after matching", linked)
			if linked {
				remove()
			}
			corrected := add(-27618, "2026-11-14")
			save(corrected)
			check := func() {
				t.Helper()
				require.NoError(t, repo.MatchInstalments(ctx, b))
				list, err := repo.EMIPlans(ctx, b, &payment, "2026-12-30")
				require.NoError(t, err)
				require.Len(t, list, 1)
				t.Logf("replacement=%t status=%s matched=%d", list[0].Purchase.ID == corrected, list[0].Status, len(list[0].Instalments))
				require.Equal(t, corrected, list[0].Purchase.ID)
				require.Equal(t, "credit_missing", list[0].Status)
				require.Len(t, list[0].Instalments, 1)
				require.Equal(t, payment, list[0].Instalments[0].ID)
			}
			check()
			// Restore the original purchase as undo would. It must not reclaim the payment.
			mustExec(t, m.pool, "UPDATE transactions SET deleted=false WHERE id=$1", old)
			check()
		})
	}
}
