package handler

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// refuse answers with a message, or with the status alone when it's empty.
func refuse(c *gin.Context, status int, message string) {
	if message == "" {
		c.Status(status)
		return
	}
	c.JSON(status, gin.H{"error": message})
}

func fail(c *gin.Context, status int, err error) {
	refuse(c, status, err.Error())
}

// answer sends body with status, or err with errStatus.
func answer(c *gin.Context, status int, body any, err error, errStatus int) {
	if err != nil {
		fail(c, errStatus, err)
		return
	}
	send(c, status, body)
}

func send(c *gin.Context, status int, body any) {
	if status == http.StatusNoContent {
		c.Status(status)
		return
	}
	c.JSON(status, body)
}

// errorCase is how one known error is answered. An empty message sends the
// error's own.
type errorCase struct {
	err     error
	status  int
	message string
}

// errorMap turns a service's errors into responses.
type errorMap struct {
	cases []errorCase
	// fallback is sent with 500 for any other error; empty sends the error's own message.
	fallback string
	// logOther records an error the fallback hides on the request's log line.
	logOther bool
}

func (m errorMap) write(c *gin.Context, err error) {
	for _, known := range m.cases {
		if errors.Is(err, known.err) {
			refuse(c, known.status, messageOr(known.message, err))
			return
		}
	}
	if m.logOther {
		_ = c.Error(err)
	}
	refuse(c, http.StatusInternalServerError, messageOr(m.fallback, err))
}

// answer sends body with status, or the response err maps to.
func (m errorMap) answer(c *gin.Context, status int, body any, err error) {
	if err != nil {
		m.write(c, err)
		return
	}
	send(c, status, body)
}

func messageOr(message string, err error) string {
	if message == "" {
		return err.Error()
	}
	return message
}

// The readers below answer the request and return false when it can't be read.

// pathUUID reads a UUID path parameter, answering 400 with message.
func pathUUID(c *gin.Context, name, message string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		refuse(c, http.StatusBadRequest, message)
		return uuid.Nil, false
	}
	return id, true
}

// pathIDOr500 reads :id for the oldest routes, which answer a malformed ID with 500.
func pathIDOr500(c *gin.Context) (uuid.UUID, bool) {
	if c.Param("id") == "" {
		refuse(c, http.StatusBadRequest, "ID is needed")
		return uuid.Nil, false
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		refuse(c, http.StatusInternalServerError, "Error while parsing id")
		return uuid.Nil, false
	}
	return id, true
}

func pathID(c *gin.Context, name string) (uuid.UUID, bool) {
	return pathUUID(c, name, "invalid id")
}

// queryUUID reads an optional UUID query parameter: nil when it's missing.
func queryUUID(c *gin.Context, name, message string) (*uuid.UUID, bool) {
	raw := c.Query(name)
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		refuse(c, http.StatusBadRequest, message)
		return nil, false
	}
	return &id, true
}

// bindJSON reads the body, answering 400 with the reason.
func bindJSON(c *gin.Context, body any) bool {
	return bindJSONOr(c, body, http.StatusBadRequest)
}

func bindJSONOr(c *gin.Context, body any, status int) bool {
	if err := c.ShouldBindJSON(body); err != nil {
		fail(c, status, err)
		return false
	}
	return true
}

// bindJSONAs reads the body, answering 400 with message.
func bindJSONAs(c *gin.Context, body any, message string) bool {
	if c.ShouldBindJSON(body) != nil {
		refuse(c, http.StatusBadRequest, message)
		return false
	}
	return true
}

// currentUser reads the authenticated user, answering 401 without one.
func currentUser(c *gin.Context) (uuid.UUID, bool) {
	userID, err := utils.UserIDFromContext(c.Request.Context())
	if err != nil {
		refuse(c, http.StatusUnauthorized, "user not authenticated")
		return uuid.Nil, false
	}
	return userID, true
}

// fileHeaders offers a private file inline, or as a download with ?download=true.
func fileHeaders(c *gin.Context, name, contentType string) {
	disposition := "inline"
	if c.Query("download") == "true" {
		disposition = "attachment"
	}
	c.Header("Content-Type", contentType)
	c.Header("Content-Disposition", fmt.Sprintf("%s; filename=%q", disposition, name))
	c.Header("Cache-Control", "private, no-store")
}
