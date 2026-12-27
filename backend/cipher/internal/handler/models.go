package handler

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// bind reads the JSON body into req, or answers 400.
func bind(c *gin.Context, req any) bool {
	if err := c.ShouldBindJSON(req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return false
	}
	return true
}

// serve answers a JSON request with what run returns. A failure is logged and
// answered with failed alone.
func serve[Req, Res any](failed string, run func(context.Context, Req) (Res, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req Req
		if !bind(c, &req) {
			return
		}
		ctx := c.Request.Context()
		result, err := run(ctx, req)
		if err != nil {
			logger.Logger(ctx).Error(failed, "status", errs.StatusOf(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": failed})
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

func GenerateTransactionEmbedding(embedder *service.TransactionEmbedder) gin.HandlerFunc {
	return serve("failed to generate transaction embedding", embedder.GenerateTransactionEmbedding)
}

func SuggestCategoryDescription(describer service.CategoryDescriber) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()

		var req sharedModel.CategoryDescriptionContext
		if !bind(c, &req) {
			return
		}
		if strings.TrimSpace(req.CategoryName) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "categoryName is required"})
			return
		}

		description, err := describer.SuggestCategoryDescription(ctx, req)
		if err != nil {
			logger.Logger(ctx).Error("category description suggestion failed", "status", errs.StatusOf(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to suggest a category description"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"description": description})
	}
}

// ExtractStatement turns one chunk of statement text into transaction rows.
// The text is a full account history: log failures, never the body.
func ExtractStatement(statements service.StatementExtractor) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := c.Request.Context()

		var req sharedModel.StatementExtractRequest
		if !bind(c, &req) {
			return
		}
		if strings.TrimSpace(req.Text) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "text is required"})
			return
		}

		res, err := statements.ExtractStatement(ctx, req)
		if err != nil {
			logger.Logger(ctx).Error("statement extraction failed",
				"firstPage", req.FirstPage, "lastPage", req.LastPage, "status", errs.StatusOf(err))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "statement extraction failed: " + err.Error()})
			return
		}

		c.JSON(http.StatusOK, res)
	}
}
