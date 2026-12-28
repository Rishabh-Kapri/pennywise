package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/service"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Bills struct {
	Service service.Bills
	// Message finds a message by its source key, if the caller may read it.
	Message func(ctx context.Context, sourceKey string) (model.ReceivedMessage, error)
}

// message is what the bill in the path was read from. When there is none, or
// it is another member's private mail, it answers and ok is false.
func (h Bills) message(c *gin.Context) (msg model.ReceivedMessage, ok bool) {
	id, ok := pathID(c, "id")
	if !ok {
		return msg, false
	}
	ctx := c.Request.Context()
	c.Header("Cache-Control", "private, no-store")
	key, err := h.Service.Repo.BillSource(ctx, utils.MustBudgetID(ctx), id)
	if err == nil {
		msg, err = h.Message(ctx, key)
	}
	switch {
	case errors.Is(err, repository.ErrNotFound), errs.HasCode(err, errs.CodeJobNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "The message isn't available. It may be another member's email."})
	case err != nil:
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Could not open the message"})
	}
	return msg, err == nil
}

// SourceMessage shows the message a bill was read from.
func (h Bills) SourceMessage(c *gin.Context) {
	msg, ok := h.message(c)
	if !ok {
		return
	}
	out := model.BillMessage{Sender: msg.Sender, Subject: msg.Subject, Text: msg.Body, ReceivedAt: msg.ReceivedAt, Files: []string{}}
	for _, f := range msg.PDFs() {
		out.Files = append(out.Files, f.FileName)
	}
	c.JSON(http.StatusOK, out)
}

// SavedFile opens one of a bill's saved PDFs.
func (h Bills) SavedFile(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if file, ok := pathID(c, "fileId"); ok && !h.savedFile(c, id, func(f model.BillFile) bool { return f.ID == file }) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That bill's file isn't available"})
	}
}

// savedFile answers with the saved PDF, and is false when there is none.
func (h Bills) savedFile(c *gin.Context, bill uuid.UUID, pick func(model.BillFile) bool) bool {
	body, size, err := h.Service.OpenFile(c.Request.Context(), bill, pick)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			_ = c.Error(err)
		}
		return false
	}
	defer body.Close()
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.DataFromReader(http.StatusOK, size, "application/pdf", body, nil)
	return true
}

// SourceFile opens one of that message's PDFs.
func (h Bills) SourceFile(c *gin.Context) {
	msg, ok := h.message(c)
	if !ok {
		return
	}
	files := msg.PDFs()
	n, err := strconv.Atoi(c.Param("n"))
	if err != nil || n < 0 || n >= len(files) {
		c.JSON(http.StatusNotFound, gin.H{"error": "That file isn't in the message"})
		return
	}
	// The saved copy, or the mailbox for a bill from before they were kept.
	key := msg.Source + ":" + msg.Provider + ":" + msg.ExternalID
	if id, ok := pathID(c, "id"); !ok || h.savedFile(c, id, func(f model.BillFile) bool { return f.SourceKey == key && f.Position == n }) {
		return
	}
	data, err := h.Service.EmailFile(c.Request.Context(), files[n])
	if err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Could not download the bill from your email. Check that the mailbox is still connected."})
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/pdf", data)
}

// File gives cipher a bill's PDF from the email it came with. Nobody else may
// ask: the email is one member's.
func (h Bills) File(c *gin.Context) {
	if !utils.VerifiedInternalFromContext(c.Request.Context()) {
		c.AbortWithStatus(http.StatusForbidden)
		return
	}
	var in model.MailFileRequest
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid file"})
		return
	}
	data, err := h.Service.EmailFile(c.Request.Context(), in)
	if err != nil {
		_ = c.Error(err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Could not download the file"})
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Data(http.StatusOK, "application/octet-stream", data)
}

func (h Bills) List(c *gin.Context) {
	list, err := h.Service.List(c.Request.Context())
	billAnswer(c, list, err)
}

func (h Bills) Create(c *gin.Context) { h.save(c, uuid.New(), true) }

func (h Bills) Update(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		h.save(c, id, false)
	}
}

func (h Bills) save(c *gin.Context, id uuid.UUID, create bool) {
	var in model.BillInput
	if c.ShouldBindJSON(&in) != nil {
		c.JSON(400, gin.H{"error": "Invalid bill"})
		return
	}
	billAnswer(c, gin.H{"id": id}, h.Service.Save(c.Request.Context(), id, in, create))
}

func (h Bills) Candidates(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		list, err := h.Service.Candidates(c.Request.Context(), id)
		billAnswer(c, list, err)
	}
}

func (h Bills) Match(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if transaction, ok := pathID(c, "transactionId"); ok {
		billAnswer(c, gin.H{"id": id}, h.Service.Pay(c.Request.Context(), id, &transaction))
	}
}

func (h Bills) Unmatch(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		billAnswer(c, gin.H{"id": id}, h.Service.Pay(c.Request.Context(), id, nil))
	}
}

func (h Bills) CardDues(c *gin.Context) {
	list, err := h.Service.CardDues(c.Request.Context())
	billAnswer(c, list, err)
}

// ConfirmCardDue marks a card statement settled (PUT) or not (DELETE).
func (h Bills) ConfirmCardDue(c *gin.Context) {
	statement, ok := pathID(c, "id")
	if !ok {
		return
	}
	if account, ok := pathID(c, "accountId"); ok {
		billAnswer(c, gin.H{"saved": true}, h.Service.ConfirmCardDue(c.Request.Context(), statement, account, c.Request.Method == "PUT"))
	}
}

// Suggestions lists payees that are paid monthly and that nothing tracks.
func (h Bills) Suggestions(c *gin.Context) {
	list, err := h.Service.Suggestions(c.Request.Context())
	billAnswer(c, list, err)
}

func (h Bills) DismissSuggestion(c *gin.Context) {
	if payee, ok := pathID(c, "payeeId"); ok {
		billAnswer(c, gin.H{"dismissed": true}, h.Service.DismissSuggestion(c.Request.Context(), payee))
	}
}

func billAnswer(c *gin.Context, body any, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidBill):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, repository.ErrAuditConflict):
		c.JSON(409, gin.H{"error": "This payment already settles another bill"})
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(404, gin.H{"error": "That bill or payment is no longer there"})
	case err != nil:
		_ = c.Error(err)
		c.JSON(500, gin.H{"error": "Could not update bills"})
	default:
		c.JSON(200, body)
	}
}
