package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestHouseholdOwnership(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	r, a := NewHousehold(m.pool), NewAudit(m.pool)
	user := newLoginUser(t, m.pool, "Alex", uuid.NewString()+"@example.com")
	_, err := m.pool.Exec(ctx, "INSERT INTO budget_members(budget_id,user_id,role) VALUES($1,$2,'owner')", m.budgetID, user)
	require.NoError(t, err)
	require.NoError(t, r.AddPerson(ctx, m.budgetID, "Taylor"))
	h, err := r.Get(ctx, m.budgetID, nil)
	require.NoError(t, err)
	require.Len(t, h.People, 2)
	require.Equal(t, "Alex", h.People[0].Name)
	alex, taylor := h.People[0].ID, h.People[1].ID
	add := func(account uuid.UUID) uuid.UUID {
		return m.create(t, m.txn(account, &m.categories[0], "2026-01-02", -600)).ID
	}
	check := func(id uuid.UUID, kind, source string, person *uuid.UUID) int64 {
		t.Helper()
		h, err := r.Get(ctx, m.budgetID, &id)
		require.NoError(t, err)
		require.NotNil(t, h.Attribution)
		require.Equal(t, kind, h.Attribution.Type)
		require.Equal(t, source, h.Attribution.Source)
		require.Equal(t, person, h.Attribution.PersonID)
		return h.Attribution.Version
	}
	before, shared := add(m.checking), add(m.savings)
	check(before, "UNKNOWN", "", nil)
	chosen := add(m.checking)
	require.NoError(t, r.Attribute(ctx, m.budgetID, chosen, model.Attribution{Version: 1, Type: "UNKNOWN"}))
	set := func(accounts ...model.Ownership) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "SET_ACCOUNT_OWNERS", UserID: &user}
		return a.Do(ctx, op, func(ctx context.Context) error {
			for _, o := range accounts {
				if err := r.SetOwners(ctx, op, o); err != nil {
					return err
				}
			}
			return nil
		})
	}
	sole := model.Ownership{AccountID: m.checking, Owners: []uuid.UUID{alex}}
	joint := model.Ownership{AccountID: m.savings, Owners: []uuid.UUID{alex, taylor}}
	foreign := newMoneyBudget(t)
	require.NoError(t, r.AddPerson(ctx, foreign.budgetID, "Other"))
	other, err := r.Get(ctx, foreign.budgetID, nil)
	require.NoError(t, err)
	stranger := other.People[0].ID
	require.ErrorIs(t, set(sole, model.Ownership{AccountID: m.savings, Owners: []uuid.UUID{stranger}}), repository.ErrAuditConflict)
	check(before, "UNKNOWN", "", nil)
	require.NoError(t, set(sole, joint))
	check(chosen, "UNKNOWN", "MANUAL", nil)
	feed, err := a.History(ctx, m.budgetID, nil)
	require.NoError(t, err)
	require.Equal(t, "SET_ACCOUNT_OWNERS", feed[0].Kind)
	require.Len(t, feed[0].Changes, 2)
	require.JSONEq(t, `{"type":"set","from":null,"to":"1"}`, string(feed[0].Changes[0].Fields["past_entries"]))
	h, err = r.Get(ctx, m.budgetID, nil)
	require.NoError(t, err)
	for _, account := range h.Accounts {
		if account.AccountID == m.checking {
			require.Equal(t, []uuid.UUID{alex}, account.Owners)
			require.Equal(t, int64(1), account.Version)
		}
	}
	salary := m.create(t, m.txn(m.checking, &m.inflowID, "2026-01-01", 5000))
	income, err := r.Get(ctx, m.budgetID, &salary.ID)
	require.NoError(t, err)
	require.True(t, income.Attribution.Income)
	require.Equal(t, &alex, income.Attribution.PersonID)
	require.ErrorIs(t, set(sole), repository.ErrAuditConflict)
	version := check(before, "INDIVIDUAL", "ACCOUNT_OWNER", &alex)
	check(shared, "UNKNOWN", "", nil)
	check(add(m.savings), "JOINT", "ACCOUNT_OWNER", nil)
	require.NoError(t, set(model.Ownership{AccountID: m.checking, Version: 1, Owners: []uuid.UUID{taylor}}))
	check(before, "INDIVIDUAL", "ACCOUNT_OWNER", &alex)
	check(add(m.checking), "INDIVIDUAL", "ACCOUNT_OWNER", &taylor)
	op := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "SET_ATTRIBUTION", UserID: &user}
	correct := func(p uuid.UUID) error {
		return a.Do(ctx, op, func(ctx context.Context) error {
			return r.Attribute(ctx, m.budgetID, before, model.Attribution{Version: version, Type: "INDIVIDUAL", PersonID: &p})
		})
	}
	require.ErrorIs(t, correct(stranger), repository.ErrAuditConflict)
	require.NoError(t, correct(taylor))
	check(before, "INDIVIDUAL", "MANUAL", &taylor)
	original := op.ID
	op.ID = uuid.New()
	require.ErrorIs(t, correct(alex), repository.ErrAuditConflict)
	require.NoError(t, NewDBTxn(m.pool).Do(ctx, func(ctx context.Context) error {
		steps, err := a.TransactionInverse(ctx, m.budgetID, original)
		if err != nil {
			return err
		}
		undo := model.AuditOperation{ID: uuid.New(), BudgetID: m.budgetID, Kind: "UNDO", Reverses: &original}
		return a.Do(ctx, undo, func(ctx context.Context) error { return a.RestoreTransactions(ctx, m.budgetID, steps) })
	}))
	check(before, "INDIVIDUAL", "ACCOUNT_OWNER", &alex)
	left, right := m.transferPair(t, m.checking, m.savings, nil, "2026-01-03", -100)
	for _, id := range []*uuid.UUID{&left.ID, &right.ID} {
		h, err := r.Get(ctx, m.budgetID, id)
		require.NoError(t, err)
		require.Nil(t, h.Attribution)
	}
	_, err = m.pool.Exec(ctx, "DELETE FROM budget_members WHERE budget_id=$1 AND user_id=$2", m.budgetID, user)
	require.NoError(t, err)
	check(before, "INDIVIDUAL", "ACCOUNT_OWNER", &alex)
	m.checkIdentities(t, "ownership leaves balances intact")
}
