package handler

import (
	"net/http"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/middleware"
	sharedMiddleware "github.com/Rishabh-Kapri/pennywise/backend/shared/middleware"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	"github.com/gin-gonic/gin"
)

// Handlers is every handler the API serves. Each registers its own routes.
type Handlers struct {
	Account              *AccountHandler
	Agent                *AgentHandler
	AIModel              *AIModelHandler
	AIProvider           *AIProviderHandler
	AIUsage              *AIUsageHandler
	APIKey               *APIKeyHandler
	Auth                 *AuthHandler
	Budget               *BudgetHandler
	BudgetSharing        *BudgetSharingHandler
	Category             *CategoryHandler
	CategoryGoal         *CategoryGoalHandler
	CategoryGroup        *CategoryGroupHandler
	Demo                 *DemoHandler // nil unless DEMO_MODE is on
	Device               *DeviceHandler
	Document             *DocumentHandler
	Geocode              *GeocodeHandler
	InboundMessage       *InboundMessageHandler
	Job                  *JobHandler
	JobSchedule          *JobScheduleHandler
	LoanMetadata         *LoanMetadataHandler
	MailConnection       *MailConnectionHandler
	Onboarding           *OnboardingHandler
	Payee                *PayeeHandler
	PipelineStep         *PipelineStepHandler
	Prediction           *PredictionHandler
	PredictionReview     *PredictionReviewHandler
	RecurringTransaction *RecurringTransactionHandler
	Report               *ReportHandler
	Sms                  *SmsHandler
	Statement            *StatementHandler
	Tag                  *TagHandler
	Transaction          *TransactionHandler
	TransactionSource    *TransactionSourceHandler
	User                 *UserHandler
	Websocket            *WebsocketHandler
}

// Middleware is what the route groups run before a handler.
type Middleware struct {
	Authenticate gin.HandlerFunc
	RateLimit    gin.HandlerFunc
	// Budget reads X-Budget-ID and checks the caller is a member; a viewer
	// may only read.
	Budget gin.HandlerFunc
}

// Register mounts every route. There are four kinds: public (login), user
// (signed in, not tied to a budget), budget (signed in, X-Budget-ID) and
// owner (budget, and only its owner). An API key's scope follows the request
// method; see middleware.ScopeByMethod.
func Register(router gin.IRouter, h Handlers, mw Middleware) {
	scope := middleware.ScopeByMethod()

	h.Websocket.Routes(router.Group("/ws", mw.Authenticate, mw.RateLimit, mw.Budget, scope))

	api := router.Group("/api")
	api.GET("", func(c *gin.Context) { c.String(http.StatusOK, "Health OK!") })
	user := api.Group("", mw.Authenticate, mw.RateLimit, scope)
	budget := api.Group("", mw.Authenticate, mw.RateLimit, mw.Budget, scope)
	// A shared budget runs on its owner's AI keys, and only the owner changes
	// who's in it.
	owner := budget.Group("", sharedMiddleware.RequireBudgetRole(model.BudgetRoleOwner))

	h.Auth.Routes(api, user)
	if h.Demo != nil {
		h.Demo.Routes(api)
	}

	h.APIKey.Routes(user)
	h.Budget.Routes(user)
	h.BudgetSharing.Routes(user, budget, owner)
	h.Device.Routes(user)
	h.Geocode.Routes(user)

	h.Account.Routes(budget)
	h.Agent.Routes(budget)
	h.AIModel.Routes(owner)
	h.AIProvider.Routes(owner)
	h.AIUsage.Routes(owner)
	h.Category.Routes(budget)
	h.CategoryGoal.Routes(budget)
	h.CategoryGroup.Routes(budget)
	h.Document.Routes(budget)
	h.InboundMessage.Routes(budget)
	h.Job.Routes(budget)
	h.JobSchedule.Routes(budget)
	h.LoanMetadata.Routes(budget)
	h.MailConnection.Routes(budget)
	h.Onboarding.Routes(budget)
	h.Payee.Routes(budget)
	h.PipelineStep.Routes(budget)
	h.Prediction.Routes(budget)
	h.PredictionReview.Routes(budget)
	h.RecurringTransaction.Routes(budget)
	h.Report.Routes(budget)
	h.Sms.Routes(budget)
	h.Statement.Routes(budget)
	h.Tag.Routes(budget)
	h.Transaction.Routes(budget)
	h.TransactionSource.Routes(budget)
	h.User.Routes(budget)
}
