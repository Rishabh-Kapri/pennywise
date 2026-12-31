package main

import (
	"net/http"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/contrib/instrumentation/github.com/gin-gonic/gin/otelgin"

	sharedMiddleware "github.com/Rishabh-Kapri/pennywise/backend/shared/middleware"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/auth"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// newRouter is cipher's HTTP server: the middleware every request goes through.
// Routes are added by main.
func newRouter(ownToken, serviceName string, services auth.Authenticator) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())
	// What is tried out is shown step by step, and gzip would hold it back.
	router.Use(gzip.Gzip(gzip.DefaultCompression, gzip.WithExcludedPaths([]string{"/api/memory/try"})))
	router.Use(sharedMiddleware.StripInternalHeaders())
	router.Use(sharedMiddleware.RequestMetadata("cipher"))
	router.Use(sharedMiddleware.InternalRequestAuth(ownToken, services))
	router.Use(sharedMiddleware.InternalUserIDMiddleware())
	router.Use(sharedMiddleware.RequestLogger())
	router.Use(otelgin.Middleware(serviceName))

	router.Use(cors.New(cors.Config{
		AllowOrigins: []string{"http://localhost:5173"},
		AllowMethods: []string{"GET", "POST"},
		AllowHeaders: []string{
			"Origin",
			"Content-Type",
			utils.HeaderInternalService,
			utils.HeaderInternalToken,
			utils.HeaderBudgetID,
			utils.HeaderCorrelationID,
			utils.HeaderCallerService,
			utils.HeaderOriginService,
		},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: false,
	}))

	return router
}

func healthPage(c *gin.Context) {
	c.String(http.StatusOK, "cipher Health OK!")
}
