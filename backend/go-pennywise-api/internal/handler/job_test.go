package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type fakeJobService struct {
	input service.JobListInput
	err   error
}

func (f *fakeJobService) List(_ context.Context, input service.JobListInput) (service.JobList, error) {
	f.input = input
	return service.JobList{Enabled: true}, f.err
}

func (f *fakeJobService) Get(context.Context, uuid.UUID) (service.JobDetail, error) {
	return service.JobDetail{}, f.err
}

func (f *fakeJobService) Retry(context.Context, uuid.UUID) error           { return f.err }
func (f *fakeJobService) Cancel(context.Context, uuid.UUID) error          { return f.err }
func (f *fakeJobService) RunAgain(context.Context, uuid.UUID) error        { return f.err }
func (f *fakeJobService) Continue(context.Context, uuid.UUID) error        { return f.err }
func (f *fakeJobService) Dismiss(context.Context, uuid.UUID) error         { return f.err }
func (f *fakeJobService) RetryFailed(context.Context, string) (int, error) { return 2, f.err }
func (f *fakeJobService) CreateFromReview(context.Context, uuid.UUID, service.ReviewChoice) error {
	return f.err
}
func (f *fakeJobService) ContinueMessage(context.Context, uuid.UUID) error { return f.err }
func (f *fakeJobService) SamePayment(context.Context, uuid.UUID) error     { return f.err }
func (f *fakeJobService) DismissMessage(context.Context, uuid.UUID) error  { return f.err }
func (f *fakeJobService) Rerun(context.Context, service.RerunInput) (service.RerunResult, error) {
	return service.RerunResult{Queued: 1, Skipped: []service.RerunSkip{}}, f.err
}

func jobRouter(svc *fakeJobService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := JobHandler{Queries: svc, Actions: svc}
	review := ReviewHandler{Review: svc, Reruns: svc}
	r := gin.New()
	r.GET("/jobs", h.List)
	r.GET("/jobs/:id", h.Get)
	r.POST("/jobs/:id/retry", h.Retry)
	r.POST("/jobs/:id/cancel", h.Cancel)
	r.POST("/jobs/retry-failed", h.RetryFailed)
	r.POST("/jobs/:id/run-again", h.RunAgain)
	r.POST("/jobs/:id/dismiss", h.Dismiss)
	r.POST("/messages/rerun", review.Rerun)
	r.POST("/messages/:id/create", review.CreateFromReview)
	r.POST("/messages/:id/continue", review.ContinueMessage)
	r.POST("/messages/:id/dismiss", review.DismissMessage)
	return r
}

func TestJobRoutes(t *testing.T) {
	id := uuid.New().String()
	tests := []struct {
		name   string
		method string
		path   string
		err    error
		want   int
	}{
		{"list", http.MethodGet, "/jobs?status=retrying", nil, http.StatusOK},
		{"bad status", http.MethodGet, "/jobs?status=nope", nil, http.StatusBadRequest},
		{"bad job id filter", http.MethodGet, "/jobs?jobId=nope", nil, http.StatusBadRequest},
		{"bad since", http.MethodGet, "/jobs?since=yesterday", nil, http.StatusBadRequest},
		{"bad id", http.MethodGet, "/jobs/nope", nil, http.StatusBadRequest},
		{"hidden job", http.MethodGet, "/jobs/" + id, errs.New(errs.CodeJobNotFound, "no"), http.StatusNotFound},
		{"retry", http.MethodPost, "/jobs/" + id + "/retry", nil, http.StatusOK},
		{"retry a live job", http.MethodPost, "/jobs/" + id + "/retry", errs.New(errs.CodeJobInvalidState, "no"), http.StatusConflict},
		{"cancel", http.MethodPost, "/jobs/" + id + "/cancel", nil, http.StatusOK},
		{"store down", http.MethodPost, "/jobs/" + id + "/cancel", errs.New(errs.CodeJobUpdateFailed, "no"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, tt.path, nil)
			jobRouter(&fakeJobService{err: tt.err}).ServeHTTP(w, req)
			if w.Code != tt.want {
				t.Fatalf("got %d: %s", w.Code, w.Body)
			}
		})
	}
}

func TestRunAgainExplainsPaymentConflict(t *testing.T) {
	const reason = "Delete that payment first, then run it again."
	w := httptest.NewRecorder()
	svc := &fakeJobService{err: errs.New(errs.CodeJobInvalidState, reason)}
	jobRouter(svc).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/jobs/"+uuid.NewString()+"/run-again", nil))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), reason) {
		t.Fatalf("got %d: %s", w.Code, w.Body)
	}
}

func TestJobListPassesFilters(t *testing.T) {
	jobID := uuid.New()
	svc := &fakeJobService{}
	w := httptest.NewRecorder()
	path := "/jobs?status=dead&type=message.extract&queue=cipher&errorCode=X&limit=5&offset=10" +
		"&since=2026-11-01T00:00:00Z&jobId=" + jobID.String()
	jobRouter(svc).ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))

	got := svc.input
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"enabled":true`) {
		t.Fatalf("got %d: %s", w.Code, w.Body)
	}
	if got.Status != "dead" || got.Type != "message.extract" || got.Queue != "cipher" || got.ErrorCode != "X" ||
		got.Limit != 5 || got.Offset != 10 || got.Since == nil || got.JobID == nil || *got.JobID != jobID {
		t.Fatalf("%+v", got)
	}
}

// Review's errors reach the person in words, without the code in front.
func TestReviewRoutes(t *testing.T) {
	id := uuid.New().String()
	tests := []struct {
		name     string
		path     string
		body     string
		err      error
		want     int
		wantBody string
	}{
		{"create", "/messages/" + id + "/create", `{"payeeName":"Cab"}`, nil, http.StatusOK, "queued"},
		{"create, bad id", "/messages/nope/create", `{}`, nil, http.StatusBadRequest, "invalid message id"},
		{"create, bad body", "/messages/" + id + "/create", `{`, nil, http.StatusBadRequest, "invalid body"},
		{"create, bad choice", "/messages/" + id + "/create", `{}`,
			errs.New(errs.CodeInvalidArgument, "choose a payee"), http.StatusBadRequest, `"choose a payee"`},
		{"create, not parked", "/messages/" + id + "/create", `{}`,
			errs.New(errs.CodeJobInvalidState, "add it by hand"), http.StatusConflict, `"add it by hand"`},
		{"continue", "/messages/" + id + "/continue", ``, nil, http.StatusOK, "queued"},
		{"dismiss, gone", "/messages/" + id + "/dismiss", ``,
			errs.New(errs.CodeJobNotFound, "message not found"), http.StatusNotFound, "message not found"},
		{"rerun", "/messages/rerun", `{"messageIds":["` + id + `"],"from":"predict"}`, nil, http.StatusOK, `"queued":1`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(tt.body))
			jobRouter(&fakeJobService{err: tt.err}).ServeHTTP(w, req)
			if w.Code != tt.want || !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Fatalf("got %d: %s", w.Code, w.Body)
			}
		})
	}
}
