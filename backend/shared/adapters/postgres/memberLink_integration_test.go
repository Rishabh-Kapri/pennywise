package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestMemberLink(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	db, b := m.pool, m.budgetID
	people, members, invites, audit := NewHousehold(db), NewBudgetMemberRepository(db), NewBudgetInviteRepository(db), NewAudit(db)
	owner := newLoginUser(t, db, "Owner", uuid.NewString()+"@example.com")
	email := uuid.NewString() + "@example.com"
	user := newLoginUser(t, db, "Member", email)
	_, err := members.Add(ctx, b, owner, model.BudgetRoleOwner, nil)
	require.NoError(t, err)
	require.NoError(t, people.AddPerson(ctx, b, "Partner"))
	h, err := people.Get(ctx, b, nil)
	require.NoError(t, err)
	target := h.People[1].ID
	op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "SET_ACCOUNT_OWNERS", UserID: &owner}
	require.NoError(t, audit.Do(ctx, op, func(ctx context.Context) error {
		return people.SetOwners(ctx, op, model.Ownership{AccountID: m.checking, Owners: []uuid.UUID{target}})
	}))
	txn := m.create(t, m.txn(m.checking, &m.categories[0], "2026-01-02", -600))
	create := func(email string, id *uuid.UUID) (*model.BudgetInvite, error) {
		return invites.Create(ctx, model.BudgetInvite{BudgetID: b, InvitedBy: owner, Email: email, PersonID: id, Role: model.BudgetRoleViewer, ExpiresAt: time.Now().Add(time.Hour)})
	}
	_, err = create(email, &h.People[0].ID)
	require.ErrorIs(t, err, repository.ErrPersonUnavailable)
	other := newMoneyBudget(t)
	require.NoError(t, people.AddPerson(ctx, other.budgetID, "Other"))
	foreign, err := people.Get(ctx, other.budgetID, nil)
	require.NoError(t, err)
	_, err = create(email, &foreign.People[0].ID)
	require.ErrorIs(t, err, repository.ErrPersonUnavailable)
	inv, err := create(email, &target)
	require.NoError(t, err)
	_, err = create("another@example.com", &target)
	require.ErrorIs(t, err, repository.ErrPersonUnavailable)
	pending, err := invites.GetOpen(ctx, inv.ID)
	require.NoError(t, err)
	require.Equal(t, &target, pending.PersonID)
	accept := func(inv *model.BudgetInvite) error {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, Kind: "ACCEPT_INVITE", UserID: &user}
		return audit.Do(ctx, op, func(ctx context.Context) error {
			if err := invites.MarkAccepted(ctx, inv.ID, user); err != nil {
				return err
			}
			if inv.PersonID != nil {
				if err := people.LinkPerson(ctx, b, user, *inv.PersonID, nil); err != nil {
					return err
				}
			}
			_, err := members.Add(ctx, b, user, inv.Role, &owner)
			return err
		})
	}
	require.NoError(t, accept(inv))
	require.NoError(t, members.Remove(ctx, b, user))
	_, err = members.Role(ctx, b, user)
	require.ErrorIs(t, err, repository.ErrNotFound)
	_, err = create("another@example.com", &target)
	require.ErrorIs(t, err, repository.ErrPersonUnavailable)
	require.NoError(t, people.AddPerson(ctx, b, "Different"))
	var different uuid.UUID
	require.NoError(t, db.QueryRow(ctx, "SELECT id FROM budget_people WHERE budget_id=$1 AND name='Different'", b).Scan(&different))
	conflict, err := create(email, &different)
	require.NoError(t, err)
	require.ErrorIs(t, accept(conflict), repository.ErrPersonUnavailable)
	require.NoError(t, invites.Revoke(ctx, b, conflict.ID))
	rejoin, err := create(email, nil)
	require.NoError(t, err)
	require.NoError(t, accept(rejoin))
	var count int
	require.NoError(t, db.QueryRow(ctx, `SELECT count(*) FROM budget_people p JOIN account_owners a ON a.person_id=p.id
 JOIN transactions t ON t.person_id=p.id WHERE p.id=$1 AND p.user_id=$2 AND t.id=$3 AND a.account_id=$4`, target, user, txn.ID, m.checking).Scan(&count))
	require.Equal(t, 1, count)
	require.NoError(t, db.QueryRow(ctx, `SELECT count(*) FROM audit_history h JOIN audit_operations o ON h.operation_id=o.id WHERE h.entity_id=$1 AND o.actor_user_id=$2 AND h.changes ? 'user_id'`, target, user).Scan(&count))
	require.Equal(t, 1, count)
	login := newLoginUser(t, db, "New", uuid.NewString()+"@example.com")
	_, err = members.Add(ctx, b, login, model.BudgetRoleEditor, &owner)
	require.NoError(t, err)
	var auto uuid.UUID
	require.NoError(t, db.QueryRow(ctx, "SELECT id FROM budget_people WHERE budget_id=$1 AND user_id=$2", b, login).Scan(&auto))
	require.ErrorIs(t, people.LinkPerson(ctx, b, user, different, &target), repository.ErrPersonUnavailable)
	reservation, err := create("reserved@example.com", &different)
	require.NoError(t, err)
	require.ErrorIs(t, people.LinkPerson(ctx, b, login, different, &auto), repository.ErrPersonUnavailable)
	require.NoError(t, invites.Revoke(ctx, b, reservation.ID))
	require.NoError(t, people.LinkPerson(ctx, b, login, different, &auto))
	require.NoError(t, db.QueryRow(ctx, "SELECT count(*) FROM budget_people WHERE budget_id=$1", b).Scan(&count))
	require.Equal(t, 3, count)

	// Even after ownership changes, history still refers to the original person.
	used := newLoginUser(t, db, "Past owner", uuid.NewString()+"@example.com")
	_, err = members.Add(ctx, b, used, model.BudgetRoleEditor, &owner)
	require.NoError(t, err)
	var past, free uuid.UUID
	require.NoError(t, db.QueryRow(ctx, "SELECT id FROM budget_people WHERE budget_id=$1 AND user_id=$2", b, used).Scan(&past))
	require.NoError(t, people.AddPerson(ctx, b, "Free"))
	require.NoError(t, db.QueryRow(ctx, "SELECT id FROM budget_people WHERE budget_id=$1 AND name='Free'", b).Scan(&free))
	for i, id := range []uuid.UUID{past, target} {
		op.ID = uuid.New()
		require.NoError(t, audit.Do(ctx, op, func(ctx context.Context) error {
			return people.SetOwners(ctx, op, model.Ownership{AccountID: m.checking, Version: int64(i + 1), Owners: []uuid.UUID{id}})
		}))
		require.ErrorIs(t, people.LinkPerson(ctx, b, used, free, &past), repository.ErrPersonUnavailable)
	}
}
