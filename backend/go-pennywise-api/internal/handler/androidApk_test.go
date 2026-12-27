package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestAndroidApk(t *testing.T) {
	const link = `{"version":"0.3.0","url":"https://expo.dev/artifacts/eas/a.apk","expiresAt":"2027-01-19T16:34:21.948Z"}`
	demo, member := uuid.New(), uuid.New()
	isDemo := func(_ context.Context, id uuid.UUID) bool { return id == demo }
	for _, tt := range []struct {
		name, value string
		user        uuid.UUID
		want        string
	}{
		{"a member gets the link", link, member, link},
		{"the demo account doesn't", link, demo, "null"},
		{"no APK yet", "", member, "null"},
		{"a broken value", "{", member, "null"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w, c := makeReq(http.MethodGet, "/api/app/android", nil)
			asUser(tt.user)(c)
			AndroidApk(tt.value, isDemo)(c)
			require.Equal(t, http.StatusOK, w.Code)
			require.JSONEq(t, tt.want, w.Body.String())
		})
	}
	w, c := makeReq(http.MethodGet, "/api/app/android", nil)
	AndroidApk(link, isDemo)(c)
	require.JSONEq(t, "null", w.Body.String(), "no user, no link")
}
