package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/ingest/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/auth"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

var testBudget = uuid.New()
var testSMSMember = uuid.New()

// serve sends one request through the registered routes, as a caller of
// testBudget. principal, when set, stands in for the auth middleware.
func serve(deps Deps, principal *auth.Principal, method, path, body string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	Register(r.Group("", func(c *gin.Context) {
		ctx := utils.WithBudgetID(c.Request.Context(), testBudget)
		ctx = utils.WithBudgetRole(utils.WithUserID(ctx, testSMSMember), model.BudgetRoleOwner)
		if principal != nil {
			ctx = auth.WithPrincipal(ctx, principal)
		}
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}), deps)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

type fakeIngest struct {
	got []ports.InboundMessage
	err error
}

func (f *fakeIngest) Accept(
	_ context.Context, budgets []uuid.UUID, msg ports.InboundMessage, _ ...job.EnqueueOption,
) (service.Accepted, error) {
	if len(budgets) != 1 || budgets[0] != testBudget {
		return service.Accepted{}, errs.New(errs.CodeInternalError, "wrong budgets %v", budgets)
	}
	f.got = append(f.got, msg)
	if f.err != nil {
		return service.Accepted{}, f.err
	}
	return service.Accepted{ExternalID: msg.ExternalID, Jobs: []service.Queued{{BudgetID: testBudget, JobID: uuid.New()}}}, nil
}

func TestSms(t *testing.T) {
	post := func(f *fakeIngest, body string) *httptest.ResponseRecorder {
		return serve(Deps{Ingest: f}, nil, http.MethodPost, "/sms", body)
	}

	t.Run("queues an sms for the budget", func(t *testing.T) {
		f := &fakeIngest{}
		w := post(f, `{"sender":"AX-HDFCBK","body":"Rs 10 debited","deviceId":"install-1","receivedAt":"2026-11-03T10:00:00Z"}`)
		if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"jobs"`) {
			t.Fatalf("status = %d: %s", w.Code, w.Body)
		}
		m := f.got[0]
		if m.SMSOrigin == nil || m.SMSOrigin.UserID != testSMSMember || m.SMSOrigin.DeviceID != "install-1" {
			t.Fatal("wrong SMS attribution")
		}
		if m.Source != model.MessageSourceSMS || m.Provider != ports.ProviderAndroid || m.ExternalID != "" ||
			m.ReceivedAt.Location() != time.UTC || m.ReceivedAt.IsZero() {
			t.Fatalf("message = %+v", m)
		}
	})

	t.Run("ignores how the app caught it", func(t *testing.T) {
		f := &fakeIngest{}
		post(f, `{"sender":"AX-HDFCBK","body":"Rs 10","receivedAt":"2026-11-03T10:00:00Z","source":"live"}`)
		post(f, `{"sender":"AX-HDFCBK","body":"Rs 10","receivedAt":"2026-11-03T15:30:00+05:30","source":"inbox"}`)
		if !reflect.DeepEqual(f.got[0], f.got[1]) {
			t.Fatalf("messages differ: %+v vs %+v", f.got[0], f.got[1])
		}
	})

	for name, body := range map[string]string{
		"no sender": `{"body":"Rs 10","receivedAt":"2026-11-03T10:00:00Z"}`,
		"no body":   `{"sender":"AX-HDFCBK","receivedAt":"2026-11-03T10:00:00Z"}`,
		"no time":   `{"sender":"AX-HDFCBK","body":"Rs 10"}`,
	} {
		t.Run(name+" is rejected", func(t *testing.T) {
			f := &fakeIngest{}
			if w := post(f, body); w.Code != http.StatusBadRequest || len(f.got) != 0 {
				t.Fatalf("status = %d, calls = %d", w.Code, len(f.got))
			}
		})
	}
}

func TestIngest(t *testing.T) {
	post := func(f *fakeIngest, body string) *httptest.ResponseRecorder {
		return serve(Deps{Ingest: f}, nil, http.MethodPost, "/messages", body)
	}

	t.Run("with external id", func(t *testing.T) {
		f := &fakeIngest{}
		w := post(f, `{"externalId":"x1","sender":"bank","body":"Rs 10 debited"}`)
		if w.Code != http.StatusAccepted {
			t.Fatalf("status = %d: %s", w.Code, w.Body)
		}
		var resp service.Accepted
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.ExternalID != "x1" || len(resp.Jobs) != 1 {
			t.Fatalf("response %s: %v", w.Body, err)
		}
		m := f.got[0]

		if m.Source != model.MessageSourceAPI || m.Provider != ports.ProviderAPI || m.ExternalID != "x1" || m.ReceivedAt.IsZero() {
			t.Fatalf("message = %+v", m)
		}
	})

	for _, tc := range []struct {
		name, body string
		err        error
		want       int
	}{
		{name: "no id and no time", body: `{"sender":"bank","body":"Rs 10 debited"}`, want: http.StatusBadRequest},
		{name: "missing body", body: `{"externalId":"x","sender":"bank"}`, want: http.StatusBadRequest},
		{
			name: "too large",
			body: `{"externalId":"x","sender":"bank","body":"` + strings.Repeat("a", maxRequestBytes) + `"}`,
			want: http.StatusBadRequest,
		},
		{
			name: "no queue", body: `{"externalId":"x","sender":"bank","body":"b"}`,
			err: errs.New(errs.CodeIngestQueueUnavailable, "no queue"), want: http.StatusServiceUnavailable,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeIngest{err: tc.err}
			if w := post(f, tc.body); w.Code != tc.want || (tc.err == nil && len(f.got) != 0) {
				t.Fatalf("status = %d, calls = %d", w.Code, len(f.got))
			}
		})
	}
}

func TestReadOnlyKeysCantWrite(t *testing.T) {
	readOnly := &auth.Principal{Kind: auth.APIKeyKind, APIKey: &model.APIKey{Scopes: []model.Scope{model.ScopeRead}}}
	f := &fakeIngest{}
	deps := Deps{Ingest: f, Connections: &fakeMailbox{}}

	w := serve(deps, readOnly, http.MethodPost, "/messages", `{"externalId":"x","sender":"bank","body":"b"}`)
	if w.Code != http.StatusForbidden || len(f.got) != 0 {
		t.Fatalf("write: status = %d, calls = %d", w.Code, len(f.got))
	}
	if w := serve(deps, readOnly, http.MethodGet, "/connections", ""); w.Code != http.StatusOK {
		t.Fatalf("read: status = %d", w.Code)
	}
}

// fakeMailbox stands in for every mailbox use case.
type fakeMailbox struct {
	budget, connection uuid.UUID
	provider, arg      string // arg: the consent code or the account
	grant              ports.ConsentGrant
	paused             *bool
	disconnected       bool
	err                error
}

func (f *fakeMailbox) Connect(
	_ context.Context, budget uuid.UUID, provider string, grant ports.ConsentGrant,
) (*model.MailConnection, error) {
	f.budget, f.provider, f.arg = budget, provider, grant.Code
	f.grant = grant
	if f.err != nil {
		return nil, f.err
	}
	return &model.MailConnection{Provider: provider, Account: "me@example.com", Credentials: []byte("secret")}, nil
}

func (f *fakeMailbox) ListConnections(context.Context, uuid.UUID) ([]model.MailConnection, error) {
	return nil, f.err
}

func (f *fakeMailbox) BackfillCandidates(
	context.Context, uuid.UUID, uuid.UUID,
) ([]ports.InboundMessage, error) {
	return []ports.InboundMessage{{ExternalID: "m1", Subject: "Debit", Body: "secret body"}}, f.err
}

func (f *fakeMailbox) QueueBackfill(
	context.Context, uuid.UUID, uuid.UUID, []string,
) (job.EnqueueResult, error) {
	return job.EnqueueResult{JobID: uuid.New()}, f.err
}

func (f *fakeMailbox) SyncNow(context.Context, uuid.UUID, uuid.UUID) (job.EnqueueResult, error) {
	return job.EnqueueResult{JobID: uuid.New()}, f.err
}

func (f *fakeMailbox) Test(
	_ context.Context, budget uuid.UUID, provider, account string,
) (job.EnqueueResult, error) {
	f.budget, f.provider, f.arg = budget, provider, account
	return job.EnqueueResult{JobID: uuid.New()}, f.err
}

func (f *fakeMailbox) SetPaused(
	_ context.Context, budget, connection uuid.UUID, paused bool,
) (*model.MailConnection, error) {
	f.budget, f.connection, f.paused = budget, connection, &paused
	return &model.MailConnection{ID: connection, Account: "me@gmail.com"}, nil
}

func (f *fakeMailbox) Disconnect(_ context.Context, budget, connection uuid.UUID) error {
	f.budget, f.connection, f.disconnected = budget, connection, true
	return nil
}

func mailboxRequest(m *fakeMailbox, method, path, body string) *httptest.ResponseRecorder {
	deps := Deps{Ingest: &fakeIngest{}, Connections: m, Syncs: m, Backfills: m}
	return serve(deps, nil, method, path, body)
}

func TestTestMailboxDefaultsToGmail(t *testing.T) {
	m := &fakeMailbox{}
	w := mailboxRequest(m, http.MethodPost, "/test", `{"account":"me@example.com"}`)
	if w.Code != http.StatusAccepted || m.budget != testBudget || m.provider != "gmail" || m.arg != "me@example.com" {
		t.Fatalf("status = %d: %s, %+v", w.Code, w.Body, m)
	}
}

func TestMailboxErrors(t *testing.T) {
	backfill := "/connections/" + uuid.NewString() + "/backfill"
	for _, tc := range []struct {
		name, method, path, body string
		err                      error // the service's; nil: the request never reaches it
		want                     int
	}{
		{"test without an account", http.MethodPost, "/test", `{}`, nil, http.StatusBadRequest},
		{
			"test a mailbox not on the budget", http.MethodPost, "/test", `{"account":"other@example.com"}`,
			errs.New(errs.CodeConnectionNotFound, "no"), http.StatusNotFound,
		},
		{"connect without a code", http.MethodPost, "/connections", `{}`, nil, http.StatusBadRequest},
		{
			"connect with no refresh token", http.MethodPost, "/connections", `{"code":"abc"}`,
			errs.New(errs.CodeMailNoRefreshToken, "none"), http.StatusConflict,
		},
		{"backfill no emails", http.MethodPost, backfill, `{"externalIds":[]}`, nil, http.StatusBadRequest},
		{
			"backfill too many emails", http.MethodPost, backfill, `{"externalIds":["a"]}`,
			errs.New(errs.CodeIngestInvalidMessage, "too many"), http.StatusBadRequest,
		},
		{"bad connection id", http.MethodGet, "/connections/nope/backfill", "", nil, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &fakeMailbox{err: tc.err}
			if w := mailboxRequest(m, tc.method, tc.path, tc.body); w.Code != tc.want || (tc.err == nil && m.arg != "") {
				t.Fatalf("status = %d, arg = %q", w.Code, m.arg)
			}
		})
	}
}

func TestConnect(t *testing.T) {
	t.Run("connects and never returns credentials", func(t *testing.T) {
		m := &fakeMailbox{}
		w := mailboxRequest(m, http.MethodPost, "/connections", `{"code":"abc"}`)
		if w.Code != http.StatusCreated || m.budget != testBudget || m.provider != "gmail" || m.arg != "abc" {
			t.Fatalf("status = %d, %+v", w.Code, m)
		}
		if strings.Contains(w.Body.String(), "secret") || !strings.Contains(w.Body.String(), "me@example.com") {
			t.Fatalf("body = %s", w.Body)
		}
	})

	t.Run("passes the app's redirect and verifier on", func(t *testing.T) {
		m := &fakeMailbox{}
		body := `{"code":"abc","redirectUri":"dev.app:/oauthredirect","codeVerifier":"v"}`
		w := mailboxRequest(m, http.MethodPost, "/connections", body)
		want := ports.ConsentGrant{Code: "abc", RedirectURI: "dev.app:/oauthredirect", CodeVerifier: "v"}
		if w.Code != http.StatusCreated || m.grant != want {
			t.Fatalf("status = %d, grant = %+v", w.Code, m.grant)
		}
	})
}

func TestBackfill(t *testing.T) {
	path := "/connections/" + uuid.NewString() + "/backfill"

	t.Run("candidates leave out the body", func(t *testing.T) {
		w := mailboxRequest(&fakeMailbox{}, http.MethodGet, path, "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"externalId":"m1"`) ||
			strings.Contains(w.Body.String(), "secret body") {
			t.Fatalf("status = %d: %s", w.Code, w.Body)
		}
	})
	t.Run("queues the chosen emails", func(t *testing.T) {
		w := mailboxRequest(&fakeMailbox{}, http.MethodPost, path, `{"externalIds":["a","b"]}`)
		if w.Code != http.StatusAccepted || !strings.Contains(w.Body.String(), `"jobId"`) {
			t.Fatalf("status = %d: %s", w.Code, w.Body)
		}
	})
}

func TestUpdateConnection(t *testing.T) {
	id := uuid.New()
	path := "/connections/" + id.String()

	for _, paused := range []bool{true, false} {
		m := &fakeMailbox{}
		w := mailboxRequest(m, http.MethodPatch, path, fmt.Sprintf(`{"paused":%t}`, paused))
		if w.Code != http.StatusOK || m.paused == nil || *m.paused != paused || m.budget != testBudget || m.connection != id {
			t.Fatalf("paused %v: status = %d, mailbox = %+v", paused, w.Code, m)
		}
	}

	t.Run("an empty body changes nothing", func(t *testing.T) {
		m := &fakeMailbox{}
		if w := mailboxRequest(m, http.MethodPatch, path, `{}`); w.Code != http.StatusBadRequest || m.paused != nil {
			t.Fatalf("status = %d, mailbox = %+v", w.Code, m)
		}
	})
}

func TestDisconnect(t *testing.T) {
	id := uuid.New()
	m := &fakeMailbox{}
	w := mailboxRequest(m, http.MethodDelete, "/connections/"+id.String(), "")
	if w.Code != http.StatusNoContent || !m.disconnected || m.budget != testBudget || m.connection != id {
		t.Fatalf("status = %d, mailbox = %+v", w.Code, m)
	}
}

func TestMailboxRoutesDenyViewers(t *testing.T) {
	r := gin.New()
	Register(r.Group("", func(c *gin.Context) {
		c.Request = c.Request.WithContext(utils.WithBudgetRole(c.Request.Context(), model.BudgetRoleViewer))
	}), Deps{})
	for _, route := range r.Routes() {
		if route.Path == "/sms" || route.Path == "/messages" {
			continue
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(route.Method, strings.ReplaceAll(route.Path, ":id", uuid.NewString()), nil))
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s: %d", route.Method, route.Path, w.Code)
		}
	}
}
