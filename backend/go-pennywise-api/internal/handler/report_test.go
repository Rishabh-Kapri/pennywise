package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestReportPersonQuery(t *testing.T) {
	id := uuid.NewString()
	for _, person := range []string{"", id, "joint", "unknown", "bad-id", uuid.Nil.String()} {
		t.Run("person="+person, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequestWithContext(utils.WithBudgetID(context.Background(), uuid.New()), http.MethodGet, "/api/reports/cashflow?person="+person, nil)
			params, ok := parseReportParams(c)
			if person == "bad-id" || person == uuid.Nil.String() {
				require.False(t, ok)
				require.Equal(t, http.StatusBadRequest, w.Code)
				return
			}
			require.True(t, ok)
			require.Equal(t, person, string(params.Person))
		})
	}
}
