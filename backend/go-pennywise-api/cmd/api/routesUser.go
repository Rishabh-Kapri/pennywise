package main

import (
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
)

// userRoutes serve signing in, and what belongs to a person rather than a budget.
func (a *app) userRoutes(r routes) {
	authHandler := handler.AuthHandler{
		Logins:   a.logins,
		Sessions: a.sessions,
		Domain:   a.config.Domain,
	}
	deviceHandler := handler.DeviceHandler{Service: a.push}
	geocodeHandler := handler.GeocodeHandler{Service: a.geocode}
	apiKeyHandler := handler.APIKeyHandler{Service: service.NewApiKeyService(a.db.APIKey)}
	userHandler := handler.UserHandler{Service: service.NewUserService(a.db.User)}

	// Public auth routes (no auth required)
	authGroup := r.engine.Group("/api/auth")
	authGroup.POST("/google", authHandler.LoginWithGoogle)
	authGroup.POST("/refresh", authHandler.RefreshToken)
	if a.config.DemoMode {
		demoHandler := handler.DemoHandler{Service: a.newDemoService(), Enabled: true}
		authGroup.POST("/demo", demoHandler.LoginAsDemo)
	}
	// the refresh token in the body is the credential
	authGroup.POST("/logout", authHandler.Logout)

	r.user("/api/auth/logout-all").POST("", r.admin, authHandler.LogoutAll)
	users := r.user("/api/auth/users")
	users.GET("/me", r.read, authHandler.GetCurrentUser)
	users.DELETE("/me", r.admin, handler.DeleteCurrentUser(a.userRemoval))

	// push tokens are user-scoped, not budget-scoped
	deviceGroup := r.user("/api/devices")
	deviceGroup.POST("/push-token", r.write, deviceHandler.RegisterPushToken)
	deviceGroup.DELETE("/push-token", r.write, deviceHandler.UnregisterPushToken)

	r.user("/api/app").GET("/android", r.read, handler.AndroidApk(a.config.AndroidApk, a.isDemoUser))

	// No budget middleware: place lookup is not budget-scoped data.
	r.user("/api/geocode").GET("/search", r.read, geocodeHandler.Search)

	apiKeyGroup := r.user("/api/keys")
	apiKeyGroup.GET("", r.read, apiKeyHandler.GetAll)
	apiKeyGroup.GET("/:keyID", r.read, apiKeyHandler.GetByKeyID)
	apiKeyGroup.POST("", r.admin, apiKeyHandler.Create)
	apiKeyGroup.DELETE("/:keyID", r.admin, apiKeyHandler.Revoke)

	userGroup := r.budget("/api/users")
	userGroup.GET("/search", r.read, userHandler.Search)
	userGroup.PATCH("", r.write, userHandler.Update)
}
