package gmail

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/oauth2"
	gmailv1 "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type tokenTransport func(*http.Request) (*http.Response, error)

func (f tokenTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRefreshFailureDuringSyncAndWatch(t *testing.T) {
	box := newBox(t)
	sealed, err := SealCredentials(box, Credentials{RefreshToken: "r", OAuthClientType: model.GoogleOAuthClientTypeWeb})
	if err != nil {
		t.Fatal(err)
	}
	p, err := New(Config{WebClientID: "id", WebClientSecret: "s", ProjectID: "p", PubsubTopic: "t", Box: box})
	if err != nil {
		t.Fatal(err)
	}
	conn := model.MailConnection{Account: "me@example.com", Cursor: "10", Credentials: sealed}
	for _, tc := range []struct {
		status int
		body   string
		want   errs.Code
	}{
		{503, "backend error", errs.CodeMailRequestFailed},
		{429, `{"error":"temporarily_unavailable"}`, errs.CodeMailRequestFailed},
		{500, `{"error":"invalid_grant"}`, errs.CodeMailRequestFailed},
		{400, `{"error":"invalid_client"}`, errs.CodeMailRequestFailed},
		{400, `{"error":"invalid_grant"}`, errs.CodeMailAuthFailed},
		{403, `{"error":"access_denied"}`, errs.CodeMailAuthFailed},
	} {
		ctx := context.WithValue(t.Context(), oauth2.HTTPClient, &http.Client{Transport: tokenTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(tc.body)), Request: r}, nil
		})})
		_, cursor, syncErr := p.FetchSince(ctx, conn)
		_, _, watchErr := p.Watch(ctx, conn)
		for _, err := range []error{syncErr, watchErr} {
			if !errs.HasCode(err, tc.want) || errs.StatusOf(err) != tc.status || cursor != "" {
				t.Errorf("token response %d %s: cursor %q, got %v, want %s", tc.status, tc.body, cursor, err, tc.want)
			}
		}
	}
}

func TestHistoryOnlyFetchesReceivedMail(t *testing.T) {
	labels := map[string]string{"in1": "INBOX", "sent1": "SENT", "draft1": "DRAFT", "spam": "SPAM", "trash": "TRASH", "archived": "CATEGORY_UPDATES"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/history") {
			res := &gmailv1.ListHistoryResponse{HistoryId: 20}
			for _, id := range []string{"in1", "sent1", "draft1", "spam", "trash", "archived"} {
				if want := r.URL.Query().Get("labelId"); want != "" && want != labels[id] {
					continue
				}
				res.History = append(res.History, &gmailv1.History{Id: 11, MessagesAdded: []*gmailv1.HistoryMessageAdded{
					{Message: &gmailv1.Message{Id: id, LabelIds: []string{labels[id]}}},
				}})
			}
			_ = json.NewEncoder(w).Encode(res)
			return
		}
		id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if id != "in1" && id != "archived" {
			t.Errorf("unexpected request for %q", id)
		}
		_ = json.NewEncoder(w).Encode(&gmailv1.Message{Id: id, LabelIds: []string{labels[id]}, Payload: &gmailv1.MessagePart{MimeType: "text/plain"}})
	}))
	defer srv.Close()

	box := newBox(t)
	sealed, err := SealCredentials(box, Credentials{RefreshToken: "r", OAuthClientType: model.GoogleOAuthClientTypeWeb})
	if err != nil {
		t.Fatal(err)
	}
	a := &adapter{cfg: Config{WebClientID: "id", WebClientSecret: "s", Box: box},
		open: func(ctx context.Context, account string, _ oauth2.TokenSource) (mailbox, error) {
			svc, err := gmailv1.NewService(ctx, option.WithEndpoint(srv.URL), option.WithoutAuthentication())
			return &sdkMailbox{svc: svc, account: account}, err
		}}
	msgs, cursor, err := a.FetchSince(context.Background(), model.MailConnection{Account: "me@example.com", Cursor: "10", Credentials: sealed})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range msgs {
		got = append(got, m.ExternalID)
	}
	if strings.Join(got, ",") != "in1,archived" || cursor != "20" {
		t.Fatalf("synced %v at %q, want only received messages at 20", got, cursor)
	}
}
