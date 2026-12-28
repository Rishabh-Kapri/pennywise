package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type billSources struct {
	repository.BillRepository
	keys map[uuid.UUID]string
}

func (f billSources) BillSource(_ context.Context, _, id uuid.UUID) (string, error) {
	if key, ok := f.keys[id]; ok {
		return key, nil
	}
	return "", repository.ErrNotFound
}

func (f billSources) BillFiles(context.Context, uuid.UUID, uuid.UUID) ([]model.BillFile, error) {
	return nil, nil
}

func TestBillSourceMessage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	mine, private := uuid.New(), uuid.New()
	var asked []model.MailFileRequest
	h := Bills{
		Service: service.Bills{Repo: billSources{keys: map[uuid.UUID]string{mine: "mine", private: "private"}}},
		Message: func(_ context.Context, key string) (model.ReceivedMessage, error) {
			if key != "mine" {
				return model.ReceivedMessage{}, errs.New(errs.CodeJobNotFound, "message not found")
			}
			return model.ReceivedMessage{Source: "email", ExternalID: "m1", MailAccount: "me@example.com", Sender: "Skynet", Body: "Your bill", Attachments: []model.MessageAttachment{
				{FileName: "logo.png"}, {FileName: "bill.pdf"}, {FileName: "bill.pdf"},
			}}, nil
		},
	}
	h.Service.EmailFile = func(_ context.Context, in model.MailFileRequest) ([]byte, error) {
		asked = append(asked, in)
		return []byte("%PDF"), nil
	}
	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(utils.WithBudgetID(c.Request.Context(), uuid.New()))
	})
	router.GET("/bills/:id/message", h.SourceMessage)
	router.GET("/bills/:id/message/files/:n", h.SourceFile)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	w := get("/bills/" + mine.String() + "/message")
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"sender":"Skynet","text":"Your bill","receivedAt":"0001-01-01T00:00:00Z","files":["bill.pdf","bill.pdf"]}`, w.Body.String())
	w = get("/bills/" + mine.String() + "/message/files/1")
	require.Equal(t, "application/pdf", w.Header().Get("Content-Type"))
	require.Equal(t, []model.MailFileRequest{{Account: "me@example.com", ExternalID: "m1", FileName: "bill.pdf", Occurrence: 1}}, asked)
	for _, path := range []string{
		mine.String() + "/message/files/2", mine.String() + "/message/files/-1", mine.String() + "/message/files/x",
		private.String() + "/message", private.String() + "/message/files/0", uuid.NewString() + "/message",
	} {
		require.Equal(t, http.StatusNotFound, get("/bills/"+path).Code, path)
	}
	require.Len(t, asked, 1, "nothing was downloaded for those")
}
