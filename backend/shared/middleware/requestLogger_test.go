package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLoggableBodyRedactsSecrets(t *testing.T) {
	got := loggableBody([]byte(`{"password":"hunter2","name":"HDFC","nested":{"apiKey":"sk-1","refreshToken":"r"},"list":[{"secret":"s"}]}`))
	for _, leaked := range []string{"hunter2", "sk-1", `"r"`, `"s"`} {
		if strings.Contains(got, leaked) {
			t.Fatalf("logged %s: %s", leaked, got)
		}
	}
	if !strings.Contains(got, "HDFC") {
		t.Fatalf("dropped a plain field: %s", got)
	}
}

func TestLoggableBodySkipsWhatItCantRedact(t *testing.T) {
	if got := loggableBody([]byte("password=hunter2")); strings.Contains(got, "hunter2") {
		t.Fatalf("logged a non-JSON body: %s", got)
	}
	big := `{"password":"hunter2","pad":"` + strings.Repeat("x", maxLoggedBodyBytes) + `"}`
	if got := loggableBody([]byte(big)); strings.Contains(got, "hunter2") {
		t.Fatal("logged a cut-off body")
	}
}

func TestCaptureRequestBodyLeavesTheBodyWhole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := strings.Repeat("a", 3*maxLoggedBodyBytes)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	captureRequestBody(c)
	rest, err := io.ReadAll(c.Request.Body)
	if err != nil || string(rest) != body {
		t.Fatalf("handler saw %d bytes, want %d (err %v)", len(rest), len(body), err)
	}
}
