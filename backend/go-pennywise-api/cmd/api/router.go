package main

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/middleware"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedMiddleware "github.com/Rishabh-Kapri/pennywise/backend/shared/middleware"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// traceRequest leaves out the health check (polled by the platform) and the
// websocket, whose span would last as long as the connection.
func traceRequest(c *gin.Context) bool {
	switch c.FullPath() {
	case "/api", "/ws":
		return false
	}
	return true
}

func healthPage(c *gin.Context) {
	c.String(http.StatusOK, "Health OK!")
}

// allowedOrigins are the web apps that may call the API from a browser.
func allowedOrigins(config config.Config) []string {
	if config.PrivatePreview {
		return []string{"https://" + config.Domain}
	}
	return []string{
		"http://localhost:5000",
		"http://localhost:5173",
		"http://localhost:5100",
		"https://pennywise-fe-production.up.railway.app",
		"https://react-fe-production-8fe5.up.railway.app",
		"https://dev.pennywise.cloud",
		"https://pennywise.cloud",
		"https://www.pennywise.cloud",
		"https://pennywise.nastydomain.space",
		"https://react-fe-dev.up.railway.app",
	}
}

// newRouter serves every endpoint, behind the middleware all of them share.
func (a *app) newRouter(ctx context.Context) *gin.Engine {
	router := gin.New()
	// Client label is a display hint only. Identity comes from authentication.
	router.Use(func(c *gin.Context) {
		if source := c.GetHeader("X-Pennywise-Client"); source == "WEB" || source == "ANDROID" {
			c.Request = c.Request.WithContext(service.WithAuditSource(c.Request.Context(), source))
		}
		c.Next()
	})
	// The request span comes first so its duration covers every middleware
	// (auth, membership check, ETag hashing, gzip), and a recovered panic
	// still shows as a 500 on it. ServerTiming adds the database time.
	router.Use(otelgin.Middleware(a.telemetryName, otelgin.WithGinFilter(traceRequest)))
	router.Use(sharedMiddleware.ServerTiming())
	router.Use(gin.Recovery())
	// What is tried out is shown step by step, and gzip would hold it back.
	router.Use(gzip.Gzip(gzip.DefaultCompression, gzip.WithExcludedPaths([]string{"/api/memory/try"})))
	router.Use(sharedMiddleware.StripInternalHeaders())
	router.Use(sharedMiddleware.RequestMetadata(a.config.ServiceName))
	serviceAuth, err := factory.NewServiceAuthenticator(ctx, factory.ServiceAuthConfig{
		Tokens:   a.config.ServiceTokens,
		OwnToken: a.config.InternalAuthToken,
	})
	if err != nil {
		logger.Fatal("invalid SERVICE_TOKENS", "error", err)
	}
	router.Use(sharedMiddleware.InternalRequestAuth(a.config.InternalAuthToken, serviceAuth))
	router.Use(sharedMiddleware.RequestLogger())
	router.Use(sharedMiddleware.ETagMiddleware())

	if a.config.PrivatePreview {
		router.Use(privatePreviewGate(a.config.PreviewPassword))
	}
	router.Use(cors.New(cors.Config{
		AllowOrigins: allowedOrigins(a.config),
		AllowMethods: []string{"GET", "POST", "PATCH", "PUT", "DELETE"},
		AllowHeaders: []string{
			"X-Pennywise-Client",
			"Origin",
			"Content-Type",
			"Authorization",
			"If-Match",
			utils.HeaderAPIKey,
			utils.HeaderBudgetID,
			utils.HeaderCorrelationID,
			utils.HeaderCallerService,
			utils.HeaderOriginService,
			utils.HeaderInternalToken,
			utils.HeaderInternalService,
		},
		ExposeHeaders:    []string{"Content-Length", "ETag", "Server-Timing"},
		AllowCredentials: true,
		// Every call carries Authorization, so the browser asks permission first.
		// Without this it remembers the answer for 5 seconds; browsers cap it
		// lower than this (Chrome at 2 hours).
		MaxAge: 12 * time.Hour,
	}))

	r := a.newRoutes(ctx, router)
	router.GET("/api", healthPage)
	a.userRoutes(r)
	a.budgetRoutes(r)
	a.aiRoutes(r)
	a.ledgerRoutes(r)
	a.receiptRoutes(r)
	a.statementRoutes(r)
	a.planningRoutes(r)
	a.pipelineRoutes(r)
	return router
}

// routes makes route groups with the checks each kind needs.
type routes struct {
	engine    *gin.Engine
	auth      gin.HandlerFunc
	rateLimit gin.HandlerFunc
	member    gin.HandlerFunc
	access    handler.DocumentAccess

	// ownerOnly refuses the budget's other members.
	ownerOnly gin.HandlerFunc
	// What an API key's scopes must include for a route.
	read, write, del, admin gin.HandlerFunc
}

func (a *app) newRoutes(ctx context.Context, router *gin.Engine) routes {
	return routes{
		engine: router,
		auth: sharedMiddleware.Authenticate(factory.NewAuthenticators(
			ctx,
			factory.AuthConfig{JWTSecret: a.config.JWTSecret},
			a.db.APIKey,
			a.db.Auth,
		)...),
		rateLimit: middleware.RateLimitMiddleware(service.NewRateLimitService(a.redis)),
		member:    sharedMiddleware.BudgetIdMiddleware(a.db.BudgetMember),
		access:    handler.DocumentAccess{Policy: a.access},
		ownerOnly: sharedMiddleware.RequireBudgetRole(sharedModel.BudgetRoleOwner),
		read:      middleware.RouteAuthMiddleware(sharedModel.ScopeRead),
		write:     middleware.RouteAuthMiddleware(sharedModel.ScopeWrite),
		del:       middleware.RouteAuthMiddleware(sharedModel.ScopeDelete),
		admin:     middleware.RouteAuthMiddleware(sharedModel.ScopeAdmin),
	}
}

// user groups routes any signed-in person may call.
func (r routes) user(path string, extra ...gin.HandlerFunc) *gin.RouterGroup {
	return r.engine.Group(path, append([]gin.HandlerFunc{r.auth, r.rateLimit}, extra...)...)
}

// budget groups routes scoped to the request's budget, whose members alone may
// call them.
func (r routes) budget(path string, extra ...gin.HandlerFunc) *gin.RouterGroup {
	return r.user(path, append([]gin.HandlerFunc{r.member}, extra...)...)
}
