package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/handler"
	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// privateStatement answers like the real repository: no readers on the context
// means no privacy filter at all.
type privateStatement struct {
	repository.StatementImportRepository
	imp model.StatementImport
}

func (f privateStatement) GetByID(ctx context.Context, _, _ uuid.UUID) (*model.StatementImport, error) {
	if ids := utils.OriginalReaders(ctx); ids != nil && !slices.Contains(ids, *f.imp.ImportedBy) {
		return nil, repository.ErrNotFound
	}
	return &f.imp, nil
}

type checkpointAudit struct{ repository.AuditRepository }

func (checkpointAudit) Checkpoint(context.Context, uuid.UUID, *model.Checkpoint) error { return nil }

type statementGrants struct {
	repository.DocumentSharing
	grants map[uuid.UUID]map[string]bool
}

func (f statementGrants) Shared(context.Context, uuid.UUID) (uuid.UUID, map[uuid.UUID]map[string]bool, error) {
	return uuid.New(), f.grants, nil
}

func (statementGrants) MailOwners(context.Context, uuid.UUID) (map[string]uuid.UUID, error) {
	return nil, nil
}

func TestCheckpointRoutesRespectStatementPrivacy(t *testing.T) {
	gin.SetMode(gin.TestMode)
	uploader, member, account := uuid.New(), uuid.New(), uuid.New()
	end, closing := "2026-11-30", 1234.5
	statements := privateStatement{imp: model.StatementImport{
		Status: model.StatementImportReady, Version: 1, ImportedBy: &uploader,
		Sections: []model.StatementSection{{AccountID: &account, PeriodEnd: &end, ClosingBalance: &closing}},
	}}
	request := func(method, body string, user uuid.UUID, shared bool) *httptest.ResponseRecorder {
		access := handler.DocumentAccess{Policy: service.NewDocumentAccessPolicy(
			statementGrants{grants: map[uuid.UUID]map[string]bool{uploader: {"": shared}}}, nil, nil)}
		router := gin.New()
		group := router.Group("/api/audit", func(c *gin.Context) {
			ctx := utils.WithBudgetID(c.Request.Context(), uuid.New())
			ctx = utils.WithBudgetRole(utils.WithUserID(ctx, user), model.BudgetRoleEditor)
			c.Request = c.Request.WithContext(ctx)
		})
		next := func(c *gin.Context) { c.Next() }
		r := routes{access: access, read: next, write: next}
		r.checkpoints(group, service.NewCheckpointService(statements, service.NewAuditService(nil, nil, checkpointAudit{}, nil)))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/api/audit/checkpoints/"+uuid.NewString()+"/0", strings.NewReader(body)))
		return w
	}

	private := request(http.MethodGet, "", member, false)
	require.Equal(t, http.StatusNotFound, private.Code)
	require.NotContains(t, private.Body.String(), "1234.5")
	require.Equal(t, http.StatusNotFound, request(http.MethodPost, `{"version":1}`, member, false).Code)

	for _, allowed := range []*httptest.ResponseRecorder{
		request(http.MethodGet, "", uploader, false),
		request(http.MethodGet, "", member, true),
	} {
		require.Equal(t, http.StatusOK, allowed.Code)
		require.Equal(t, "private, no-store", allowed.Header().Get("Cache-Control"))
		require.Contains(t, allowed.Body.String(), "1234.5")
	}
}
