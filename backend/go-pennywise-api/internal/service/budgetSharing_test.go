package service

import (
	"context"
	"net/http"
	"testing"
	"time"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	utils "github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func notDemo(context.Context, uuid.UUID) bool { return false }

func newSharing(members *mockBudgetMemberRepo, invites *mockBudgetInviteRepo) *BudgetSharingService {
	svc := NewBudgetSharingService(members, invites, fakeDBTxn{}, nil, notDemo, nil)
	svc.now = func() time.Time { return time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC) }
	return svc
}

// sharingCtx is a request in budgetID by userID with role.
func sharingCtx(budgetID, userID uuid.UUID, role model.BudgetRole) context.Context {
	ctx := utils.WithUserID(utils.WithBudgetID(context.Background(), budgetID), userID)
	return utils.WithBudgetRole(ctx, role)
}

func TestBudgetSharing_Invite(t *testing.T) {
	budgetID, ownerID := uuid.New(), uuid.New()
	owner := sharingCtx(budgetID, ownerID, model.BudgetRoleOwner)
	ownerOnly := []model.BudgetMember{{UserID: ownerID, Role: model.BudgetRoleOwner}}

	t.Run("owner_invites_lowercased_email", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		members.On("List", mock.Anything, budgetID).Return(ownerOnly, nil)
		members.On("EmailsOfUser", mock.Anything, ownerID).Return([]string{"owner@example.com"}, nil)
		invites.On("Create", mock.Anything, mock.MatchedBy(func(inv model.BudgetInvite) bool {
			return inv.Email == "partner@example.com" && inv.Role == model.BudgetRoleEditor &&
				inv.BudgetID == budgetID && inv.InvitedBy == ownerID &&
				inv.ExpiresAt.Equal(time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC))
		})).Return(&model.BudgetInvite{ID: uuid.New()}, nil)

		_, err := newSharing(members, invites).Invite(owner, model.CreateBudgetInviteRequest{
			Email: "  Partner@Example.com ", Role: model.BudgetRoleEditor,
		})
		assert.NoError(t, err)
		invites.AssertExpectations(t)
	})
	t.Run("editor_cannot_invite", func(t *testing.T) {
		editor := sharingCtx(budgetID, uuid.New(), model.BudgetRoleEditor)
		_, err := newSharing(&mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}).Invite(editor, model.CreateBudgetInviteRequest{
			Email: "x@example.com", Role: model.BudgetRoleViewer,
		})
		assert.Equal(t, http.StatusForbidden, errs.StatusOf(err))
	})
	t.Run("owner_role_is_refused", func(t *testing.T) {
		_, err := newSharing(&mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}).Invite(owner, model.CreateBudgetInviteRequest{
			Email: "x@example.com", Role: model.BudgetRoleOwner,
		})
		assert.Equal(t, http.StatusBadRequest, errs.StatusOf(err))
	})
	t.Run("bad_email_is_refused", func(t *testing.T) {
		_, err := newSharing(&mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}).Invite(owner, model.CreateBudgetInviteRequest{
			Email: "Name <x@example.com>", Role: model.BudgetRoleViewer,
		})
		assert.Equal(t, http.StatusBadRequest, errs.StatusOf(err))
	})
	t.Run("existing_member_is_refused", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		members.On("List", mock.Anything, budgetID).Return(ownerOnly, nil)
		members.On("EmailsOfUser", mock.Anything, ownerID).Return([]string{"owner@example.com"}, nil)
		_, err := newSharing(members, invites).Invite(owner, model.CreateBudgetInviteRequest{
			Email: "owner@example.com", Role: model.BudgetRoleViewer,
		})
		assert.True(t, errs.HasCode(err, errs.CodeBudgetAlreadyMember))
		invites.AssertNotCalled(t, "Create", mock.Anything, mock.Anything)
	})
	t.Run("open_invite_is_a_conflict", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		members.On("List", mock.Anything, budgetID).Return(ownerOnly, nil)
		members.On("EmailsOfUser", mock.Anything, ownerID).Return([]string{}, nil)
		invites.On("Create", mock.Anything, mock.Anything).Return(nil, repository.ErrInviteExists)
		_, err := newSharing(members, invites).Invite(owner, model.CreateBudgetInviteRequest{
			Email: "x@example.com", Role: model.BudgetRoleViewer,
		})
		assert.Equal(t, http.StatusConflict, errs.StatusOf(err))
	})
}

type memberLinkStub struct {
	repository.HouseholdRepository
	mock.Mock
}

func (m *memberLinkStub) LinkPerson(_ context.Context, budget, user, person uuid.UUID, previous *uuid.UUID) error {
	return m.Called(budget, user, person, previous).Error(0)
}

func TestBudgetSharing_AcceptInvite(t *testing.T) {
	inviteID, budgetID, inviterID, userID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	invite := &model.BudgetInvite{
		ID: inviteID, BudgetID: budgetID, Email: "me@example.com", Role: model.BudgetRoleViewer, InvitedBy: inviterID,
	}

	t.Run("links_only_the_selected_person_before_adding_member", func(t *testing.T) {
		members, invites, people := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}, &memberLinkStub{}
		s := newSharing(members, invites)
		s.household = people
		person := uuid.New()
		targeted := *invite
		targeted.PersonID = &person
		invites.On("GetOpen", mock.Anything, inviteID).Return(&targeted, nil)
		members.On("EmailsOfUser", mock.Anything, userID).Return([]string{invite.Email}, nil)
		closeInvite := invites.On("MarkAccepted", mock.Anything, inviteID, userID).Return(nil).Once()
		link := people.On("LinkPerson", budgetID, userID, person, (*uuid.UUID)(nil)).Return(nil).Once().NotBefore(closeInvite)
		members.On("Add", mock.Anything, budgetID, userID, invite.Role, &inviterID).Return(true, nil).Once().NotBefore(link)
		got, err := s.AcceptInvite(context.Background(), userID, inviteID)
		assert.NoError(t, err)
		assert.Equal(t, budgetID, got)
		members.AssertExpectations(t)
		people.AssertExpectations(t)
	})
	t.Run("adds_member_with_invite_role", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		invites.On("GetOpen", mock.Anything, inviteID).Return(invite, nil)
		members.On("EmailsOfUser", mock.Anything, userID).Return([]string{"me@example.com"}, nil)
		invites.On("MarkAccepted", mock.Anything, inviteID, userID).Return(nil)
		members.On("Add", mock.Anything, budgetID, userID, model.BudgetRoleViewer, &inviterID).Return(true, nil)

		got, err := newSharing(members, invites).AcceptInvite(context.Background(), userID, inviteID)
		assert.NoError(t, err)
		assert.Equal(t, budgetID, got)
		members.AssertExpectations(t)
	})
	t.Run("invite_to_another_email_reads_as_not_found", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		invites.On("GetOpen", mock.Anything, inviteID).Return(invite, nil)
		members.On("EmailsOfUser", mock.Anything, userID).Return([]string{"someone-else@example.com"}, nil)

		_, err := newSharing(members, invites).AcceptInvite(context.Background(), userID, inviteID)
		assert.Equal(t, http.StatusNotFound, errs.StatusOf(err))
		invites.AssertNotCalled(t, "MarkAccepted", mock.Anything, mock.Anything, mock.Anything)
	})
	t.Run("closed_invite_is_not_found", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		invites.On("GetOpen", mock.Anything, inviteID).Return(nil, repository.ErrNotFound)
		_, err := newSharing(members, invites).AcceptInvite(context.Background(), userID, inviteID)
		assert.True(t, errs.HasCode(err, errs.CodeBudgetInviteNotFound))
	})
	t.Run("accepted_twice_at_once_fails_the_second", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		invites.On("GetOpen", mock.Anything, inviteID).Return(invite, nil)
		members.On("EmailsOfUser", mock.Anything, userID).Return([]string{"me@example.com"}, nil)
		invites.On("MarkAccepted", mock.Anything, inviteID, userID).Return(repository.ErrNotFound)

		_, err := newSharing(members, invites).AcceptInvite(context.Background(), userID, inviteID)
		assert.True(t, errs.HasCode(err, errs.CodeBudgetInviteNotFound))
		members.AssertNotCalled(t, "Add", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})
}

func TestBudgetSharing_RemoveAndLeave(t *testing.T) {
	budgetID, ownerID, memberID := uuid.New(), uuid.New(), uuid.New()

	t.Run("owner_removes_member_and_their_invites", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		members.On("EmailsOfUser", mock.Anything, memberID).Return([]string{"m@example.com"}, nil)
		members.On("Remove", mock.Anything, budgetID, memberID).Return(nil)
		invites.On("RevokeForEmails", mock.Anything, budgetID, []string{"m@example.com"}).Return(nil)

		svc := newSharing(members, invites)
		var closed []uuid.UUID
		svc.onRemoved = func(b, u uuid.UUID) { closed = append(closed, b, u) }
		ctx := sharingCtx(budgetID, ownerID, model.BudgetRoleOwner)
		assert.NoError(t, svc.RemoveMember(ctx, memberID))
		invites.AssertExpectations(t)
		assert.Equal(t, []uuid.UUID{budgetID, memberID}, closed, "the removed member's sockets are closed")
	})
	t.Run("removing_the_owner_is_not_found", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		members.On("EmailsOfUser", mock.Anything, ownerID).Return([]string{}, nil)
		members.On("Remove", mock.Anything, budgetID, ownerID).Return(repository.ErrNotFound)

		svc := newSharing(members, invites)
		svc.onRemoved = func(uuid.UUID, uuid.UUID) { t.Fatal("nothing was removed") }
		ctx := sharingCtx(budgetID, ownerID, model.BudgetRoleOwner)
		err := svc.RemoveMember(ctx, ownerID)
		assert.Equal(t, http.StatusNotFound, errs.StatusOf(err))
	})
	t.Run("owner_cannot_leave", func(t *testing.T) {
		members := &mockBudgetMemberRepo{}
		members.On("Role", mock.Anything, budgetID, ownerID).Return(model.BudgetRoleOwner, nil)
		err := newSharing(members, &mockBudgetInviteRepo{}).Leave(context.Background(), ownerID, budgetID)
		assert.True(t, errs.HasCode(err, errs.CodeBudgetOwnerCannotLeave))
	})
	t.Run("viewer_leaves", func(t *testing.T) {
		members, invites := &mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}
		members.On("Role", mock.Anything, budgetID, memberID).Return(model.BudgetRoleViewer, nil)
		members.On("EmailsOfUser", mock.Anything, memberID).Return([]string{}, nil)
		members.On("Remove", mock.Anything, budgetID, memberID).Return(nil)
		invites.On("RevokeForEmails", mock.Anything, budgetID, []string{}).Return(nil)
		assert.NoError(t, newSharing(members, invites).Leave(context.Background(), memberID, budgetID))
		members.AssertExpectations(t)
	})
}

func TestBudgetSharing_ChangeRole(t *testing.T) {
	budgetID, memberID := uuid.New(), uuid.New()
	owner := sharingCtx(budgetID, uuid.New(), model.BudgetRoleOwner)

	t.Run("cannot_make_someone_owner", func(t *testing.T) {
		err := newSharing(&mockBudgetMemberRepo{}, &mockBudgetInviteRepo{}).ChangeRole(owner, memberID, model.BudgetRoleOwner)
		assert.Equal(t, http.StatusBadRequest, errs.StatusOf(err))
	})
	t.Run("owner_changes_role", func(t *testing.T) {
		members := &mockBudgetMemberRepo{}
		members.On("UpdateRole", mock.Anything, budgetID, memberID, model.BudgetRoleEditor).Return(nil)
		assert.NoError(t, newSharing(members, &mockBudgetInviteRepo{}).ChangeRole(owner, memberID, model.BudgetRoleEditor))
	})
}
