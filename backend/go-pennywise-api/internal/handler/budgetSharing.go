package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// BudgetSharingHandler serves the budget's members and invites
// (/budget-members, /budget-invites: budget-scoped) and the invitee's side
// (/invites, /budgets/:id/leave: user-scoped, because they aren't a member).
type BudgetSharingHandler struct {
	Service *service.BudgetSharingService
}

func (h BudgetSharingHandler) ListMembers(c *gin.Context) {
	members, err := h.Service.Members(c.Request.Context())
	answerStatus(c, http.StatusOK, members, err)
}

func (h BudgetSharingHandler) UpdateMember(c *gin.Context) {
	var body model.UpdateBudgetMemberRequest
	if userID, ok := pathUUID(c, "userId", "invalid userId"); ok && bindJSON(c, &body) {
		answerStatus(c, http.StatusNoContent, nil, h.Service.ChangeRole(c.Request.Context(), userID, body.Role))
	}
}

func (h BudgetSharingHandler) RemoveMember(c *gin.Context) {
	if userID, ok := pathUUID(c, "userId", "invalid userId"); ok {
		answerStatus(c, http.StatusNoContent, nil, h.Service.RemoveMember(c.Request.Context(), userID))
	}
}

func (h BudgetSharingHandler) ListInvites(c *gin.Context) {
	invites, err := h.Service.Invites(c.Request.Context())
	answerStatus(c, http.StatusOK, invites, err)
}

func (h BudgetSharingHandler) CreateInvite(c *gin.Context) {
	var body model.CreateBudgetInviteRequest
	if bindJSON(c, &body) {
		invite, err := h.Service.Invite(c.Request.Context(), body)
		answerStatus(c, http.StatusCreated, invite, err)
	}
}

func (h BudgetSharingHandler) RevokeInvite(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		answerStatus(c, http.StatusNoContent, nil, h.Service.RevokeInvite(c.Request.Context(), id))
	}
}

func (h BudgetSharingHandler) ListMyInvites(c *gin.Context) {
	if userID, ok := currentUser(c); ok {
		invites, err := h.Service.MyInvites(c.Request.Context(), userID)
		answerStatus(c, http.StatusOK, invites, err)
	}
}

func (h BudgetSharingHandler) AcceptInvite(c *gin.Context) {
	if userID, id, ok := inviteeAndID(c); ok {
		budgetID, err := h.Service.AcceptInvite(c.Request.Context(), userID, id)
		answerStatus(c, http.StatusOK, gin.H{"budgetId": budgetID}, err)
	}
}

func (h BudgetSharingHandler) DeclineInvite(c *gin.Context) {
	if userID, id, ok := inviteeAndID(c); ok {
		answerStatus(c, http.StatusNoContent, nil, h.Service.DeclineInvite(c.Request.Context(), userID, id))
	}
}

func (h BudgetSharingHandler) Leave(c *gin.Context) {
	if userID, budgetID, ok := inviteeAndID(c); ok {
		answerStatus(c, http.StatusNoContent, nil, h.Service.Leave(c.Request.Context(), userID, budgetID))
	}
}

func inviteeAndID(c *gin.Context) (userID, id uuid.UUID, ok bool) {
	if userID, ok = currentUser(c); ok {
		id, ok = pathID(c, "id")
	}
	return userID, id, ok
}
