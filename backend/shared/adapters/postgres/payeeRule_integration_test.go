package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func TestPayeeRuleRename(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s, other := newSeed(t, pool), newSeed(t, pool)
	rules := NewPayeeRuleRepository(pool)
	rule := func(match string) model.PayeeRule {
		return model.PayeeRule{BudgetID: s.budgetID, PayeeID: s.payeeID, CategoryID: &s.categoryID, MatchString: match}
	}
	live := func() map[string]uuid.UUID {
		all, err := rules.GetAll(ctx, s.budgetID)
		require.NoError(t, err)
		ids := map[string]uuid.UUID{}
		for _, r := range all {
			ids[r.MatchString] = r.ID
		}
		return ids
	}
	for _, match := range []string{"STORE A", "STORE B", "STORE C"} {
		require.NoError(t, rules.CreatePayeeRule(ctx, rule(match)))
	}
	// Another budget's deleted rule with the same string is not ours to touch.
	require.NoError(t, rules.CreatePayeeRule(ctx, model.PayeeRule{BudgetID: other.budgetID, PayeeID: other.payeeID, MatchString: "STORE B"}))
	mustExec(t, pool, `UPDATE payee_rules SET deleted = TRUE WHERE budget_id = $1`, other.budgetID)

	ids := live()
	a, c := ids["STORE A"], ids["STORE C"]
	require.NoError(t, rules.DeleteByID(ctx, s.budgetID, ids["STORE B"]))

	require.NoError(t, rules.Update(ctx, s.budgetID, a, rule("STORE B")), "only a deleted rule holds the string")
	require.Equal(t, map[string]uuid.UUID{"STORE B": a, "STORE C": c}, live(), "the renamed rule keeps its id")
	found, err := rules.FindByMatchString(ctx, s.budgetID, "STORE B")
	require.NoError(t, err)
	require.Equal(t, a, found.ID)

	require.ErrorIs(t, rules.Update(ctx, s.budgetID, a, rule("STORE C")), repository.ErrDuplicate)
	require.Equal(t, map[string]uuid.UUID{"STORE B": a, "STORE C": c}, live(), "a refused rename changes nothing")

	require.NoError(t, rules.Update(ctx, s.budgetID, a, rule("STORE B")), "saving without renaming still works")
	require.NoError(t, rules.CreatePayeeRule(ctx, rule("STORE A")), "the old string is free again")
	require.Len(t, live(), 3)

	var kept int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM payee_rules WHERE budget_id = $1`, other.budgetID).Scan(&kept))
	require.Equal(t, 1, kept)
}
