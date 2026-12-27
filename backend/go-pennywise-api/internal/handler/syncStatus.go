package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

type SyncStatus struct {
	Repo repository.SyncStatusRepository
}

func (h SyncStatus) Get(c *gin.Context) {
	ctx := c.Request.Context()
	status, err := h.Repo.SyncStatus(ctx, utils.MustBudgetID(ctx), utils.MustUserID(ctx))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load sync status"})
		return
	}
	c.JSON(http.StatusOK, status)
}
