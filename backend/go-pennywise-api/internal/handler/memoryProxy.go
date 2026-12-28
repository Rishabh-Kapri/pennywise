package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
)

// MemoryProxy passes /api/memory on to cipher, which owns the agent's memory.
// The route's middleware has already checked who asks and their role; cipher
// takes the user and budget from the internal headers only.
func MemoryProxy(cipherURL, internalToken string) (gin.HandlerFunc, error) {
	cipher, err := url.Parse(cipherURL)
	if err != nil {
		return nil, err
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(cipher)
			// No cookies or tokens, and no internal header a client made up.
			r.Out.Header = http.Header{"Accept": {"application/json"}}
			if kind := r.In.Header.Get("Content-Type"); kind != "" {
				r.Out.Header.Set("Content-Type", kind)
			}
			if internalToken != "" {
				r.Out.Header.Set(utils.HeaderInternalToken, internalToken)
			}
			for name, values := range utils.BuildInternalHeaders(r.In.Context()) {
				r.Out.Header.Set(name, values[0])
			}
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			if errors.Is(err, context.Canceled) {
				return
			}
			logger.Logger(r.Context()).Error("memory request to cipher", "error", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"Pennywise couldn't look at its memory right now. Try again."}`))
		},
	}
	return func(c *gin.Context) { proxy.ServeHTTP(c.Writer, c.Request) }, nil
}
