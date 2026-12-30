package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func TestPayeeRuleUpdateNeedsALiveRule(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	rules := NewPayeeRuleRepository(pool)
	require.NoError(t, rules.CreatePayeeRule(ctx, model.PayeeRule{BudgetID: s.budgetID, PayeeID: s.payeeID, MatchString: "STORE A"}))
	all, err := rules.GetAll(ctx, s.budgetID)
	require.NoError(t, err)
	require.Len(t, all, 1)
	id := all[0].ID
	edit := model.PayeeRule{PayeeID: s.payeeID, MatchString: "STORE B"}

	require.ErrorIs(t, rules.Update(ctx, s.budgetID, uuid.New(), edit), repository.ErrNotFound)
	require.ErrorIs(t, rules.Update(ctx, s.budgetID, id, model.PayeeRule{PayeeID: s.payee2ID, MatchString: "STORE B"}), repository.ErrNotFound, "another payee's rule")
	require.NoError(t, rules.Update(ctx, s.budgetID, id, edit))

	require.NoError(t, rules.DeleteByID(ctx, s.budgetID, id))
	require.ErrorIs(t, rules.Update(ctx, s.budgetID, id, edit), repository.ErrNotFound)
	all, err = rules.GetAll(ctx, s.budgetID)
	require.NoError(t, err)
	require.Empty(t, all, "the rule stays deleted")
	require.NoError(t, rules.DeleteByID(ctx, s.budgetID, id), "deleting it again is already done")
}
