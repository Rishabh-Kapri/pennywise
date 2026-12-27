package handler

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// serviceCall is what a handler should ask of its service, and the answer.
type serviceCall struct {
	method  string
	args    []any
	returns []any
}

// calls expects method with these arguments after the context.
func calls(method string, args ...any) serviceCall {
	return serviceCall{method: method, args: append([]any{mock.Anything}, args...)}
}

func (c serviceCall) returning(values ...any) serviceCall {
	c.returns = values
	return c
}

type handlerCase struct {
	name   string
	call   serviceCall // left out: the handler must answer without its service
	params gin.Params
	query  string
	body   any
	as     func(*gin.Context) // who is asking
	want   int
	has    string // part of the response body
	json   any    // the whole response body; nil: not checked
}

// mockedService is a pointer to a struct that embeds mock.Mock.
type mockedService[S any] interface {
	*S
	On(method string, args ...any) *mock.Call
	AssertExpectations(t mock.TestingT) bool
}

// runHandlerCases gives every case its own service and request. A call the
// case doesn't expect panics in the mock.
func runHandlerCases[H, S any, P mockedService[S]](
	t *testing.T, newHandler func(P) H, handle func(H, *gin.Context), cases []handlerCase,
) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := P(new(S))
			if tc.call.method != "" {
				svc.On(tc.call.method, tc.call.args...).Return(tc.call.returns...)
			}
			w, c := makeReq("POST", "/?"+tc.query, tc.body)
			c.Params = tc.params
			if tc.as != nil {
				tc.as(c)
			}
			handle(newHandler(svc), c)
			assert.Equal(t, tc.want, w.Code)
			assert.Contains(t, w.Body.String(), tc.has)
			if tc.json != nil {
				wantJSON, err := json.Marshal(tc.json)
				assert.NoError(t, err)
				assert.JSONEq(t, string(wantJSON), w.Body.String())
			}
			svc.AssertExpectations(t)
		})
	}
}

func makeReq(method, path string, body any) (*httptest.ResponseRecorder, *gin.Context) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, path, nil)
	if body != nil {
		b, _ := json.Marshal(body)
		c.Request = httptest.NewRequest(method, path, bytes.NewBuffer(b))
		c.Request.Header.Set("Content-Type", "application/json")
	}
	return w, c
}

// routeID is the ":id" of a route.
func routeID(id uuid.UUID) gin.Params {
	return gin.Params{{Key: "id", Value: id.String()}}
}

func asUser(userID uuid.UUID) func(*gin.Context) {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(utils.WithUserID(c.Request.Context(), userID))
	}
}

// asInternal marks the request as coming from a verified internal service.
func asInternal(c *gin.Context) {
	c.Request = c.Request.WithContext(utils.WithVerifiedInternal(c.Request.Context(), true))
}

// result returns a mocked (value, error) pair. A stub may give nil for the value.
func result[T any](args mock.Arguments) (value T, err error) {
	if v := args.Get(0); v != nil {
		value = v.(T)
	}
	return value, args.Error(1)
}
