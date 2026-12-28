package main

import (
	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

// budgetRoutes serve budgets, their people, onboarding and history.
func (a *app) budgetRoutes(r routes) {
	auditHandler := handler.AuditHandler{Service: a.audit}
	budgetHandler := handler.BudgetHandler{Service: service.NewBudgetService(
		a.db.Budget,
		a.db.BudgetMember,
		a.db.Payee,
		a.db.Category,
		a.db.CategoryGroup,
		a.db.DBTxn,
	)}
	budgetSharingHandler := handler.BudgetSharingHandler{Service: service.NewBudgetSharingService(
		a.db.BudgetMember,
		a.db.BudgetInvite,
		a.audit,
		a.db.Household,
		a.isDemoUser,
		a.hub.DisconnectUser,
	)}
	onboardingHandler := handler.OnboardingHandler{Service: service.NewOnboardingService(a.db.Budget, a.db.UserLLMModel)}

	preferences := r.budget("/api/document-sharing", r.access.Load)
	preferences.GET("", r.read, r.access.Preference)
	preferences.PUT("", r.write, r.access.Preference)

	budgetGroup := r.user("/api/budgets")
	budgetGroup.GET("", r.read, budgetHandler.List)
	budgetGroup.POST("", r.write, budgetHandler.Create)
	budgetGroup.PATCH("/:id", r.write, budgetHandler.UpdateById)
	// Not budget-scoped: a viewer may leave, and BudgetIdMiddleware
	// refuses a viewer's writes.
	budgetGroup.POST("/:id/leave", r.write, budgetSharingHandler.Leave)

	// The request's budget's people. Anyone in it can see who else is;
	// only the owner changes it.
	memberGroup := r.budget("/api/budget-members")
	memberGroup.GET("", r.read, budgetSharingHandler.ListMembers)
	memberGroup.PUT("/:userId", r.write, r.ownerOnly, budgetSharingHandler.UpdateMember)
	memberGroup.DELETE("/:userId", r.del, r.ownerOnly, budgetSharingHandler.RemoveMember)

	budgetInviteGroup := r.budget("/api/budget-invites", r.ownerOnly)
	budgetInviteGroup.GET("", r.read, budgetSharingHandler.ListInvites)
	budgetInviteGroup.POST("", r.write, budgetSharingHandler.CreateInvite)
	budgetInviteGroup.DELETE("/:id", r.del, budgetSharingHandler.RevokeInvite)

	// Invites to the signed-in user, by their login emails. Not
	// budget-scoped: the invitee isn't a member yet.
	myInviteGroup := r.user("/api/invites")
	myInviteGroup.GET("", r.read, budgetSharingHandler.ListMyInvites)
	myInviteGroup.POST("/:id/accept", r.write, budgetSharingHandler.AcceptInvite)
	myInviteGroup.POST("/:id/decline", r.write, budgetSharingHandler.DeclineInvite)

	onboardingGroup := r.budget("/api/onboarding")
	onboardingGroup.GET("", r.read, onboardingHandler.Get)
	onboardingGroup.PATCH("", r.write, onboardingHandler.Update)
	onboardingGroup.POST("/email-backfill", r.write, onboardingHandler.BackfillEmails)

	household := handler.HouseholdHandler{Service: service.NewHouseholdService(a.db.Household, a.db.AuditedTxn)}
	people := r.budget("/api/household")
	people.GET("", r.read, household.Get)
	people.POST("/people", r.write, household.Add)
	people.POST("/link", r.write, household.Link)
	people.POST("/owners", r.write, household.Owners)
	people.GET("/transactions/:id", r.read, household.Get)
	people.POST("/transactions/:id", r.write, household.Attribute)

	auditGroup := r.budget("/api/audit")
	auditGroup.GET("", r.read, auditHandler.History)
	r.checkpoints(auditGroup, service.NewCheckpointService(a.db.StatementImport, a.audit))
	auditGroup.GET("/transfer-candidates", r.read, auditHandler.TransferCandidates)
	auditGroup.POST("/transfer-candidates", r.write, auditHandler.TransferCandidates)
	auditGroup.GET("/transfers/:id", r.read, auditHandler.Transfer)
	auditGroup.POST("/transfers/:id", r.write, auditHandler.Transfer)
	auditGroup.GET("/plans/:month", r.read, auditHandler.Plan)
	auditGroup.POST("/plans/:month", r.write, auditHandler.Plan)
	auditGroup.GET("/:id/preview", r.write, auditHandler.Preview)
	auditGroup.POST("/:id/undo", r.write, auditHandler.Undo)
}

// Checkpoints reveal the statement balance and need the same access as the original.
func (r routes) checkpoints(group *gin.RouterGroup, s *service.CheckpointService) {
	checkpoint := handler.Checkpoint(s)
	const path = "/checkpoints/:statement/:section"
	group.GET(path, r.read, r.access.Load, checkpoint)
	group.POST(path, r.write, r.access.Load, checkpoint)
}
