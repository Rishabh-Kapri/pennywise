package handler

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
)

const agentCallsPerMinute = 120

// AgentProxy is the public door to cipher's /api/mcp, which isn't on the
// internet itself. It limits each key and passes the request on; cipher checks
// the key and answers.
type AgentProxy struct {
	Cipher string // CIPHER_SERVICE_URL
	Limit  service.RateLimitService
}

func (p AgentProxy) Handler() (gin.HandlerFunc, error) {
	cipher, err := url.Parse(p.Cipher)
	if err != nil {
		return nil, err
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(cipher)
			// Only what MCP needs: no cookies, and no internal header an agent made up.
			r.Out.Header = http.Header{}
			for name, values := range r.In.Header {
				switch {
				case name == "Authorization", name == "Accept", name == "Content-Type", name == "Last-Event-Id", strings.HasPrefix(name, "Mcp-"):
					r.Out.Header[name] = values
				}
			}
			for name, values := range utils.BuildInternalHeaders(r.In.Context()) {
				r.Out.Header.Set(name, values[0])
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return // the agent hung up
			}
			logger.Logger(r.Context()).Error("agent request to cipher", "error", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"Pennywise couldn't answer; try again"}`))
		},
	}
	return func(c *gin.Context) {
		key, _ := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if key = strings.TrimSpace(key); !model.ValidAgentKey(key) {
			c.Header("WWW-Authenticate", "Bearer")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "this agent key isn't valid or was revoked"})
			return
		}
		limit, err := p.Limit.Check(c.Request.Context(), utils.Hash(key), agentCallsPerMinute)
		if err != nil {
			logger.Logger(c.Request.Context()).Error("agent rate limit", "error", err)
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "Pennywise couldn't answer; try again"})
			return
		}
		if !limit.Allowed {
			c.Header("Retry-After", strconv.Itoa(int(math.Ceil(limit.RetryAfter.Seconds()))))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many calls; wait a moment"})
			return
		}
		proxy.ServeHTTP(c.Writer, c.Request)
	}, nil
}
