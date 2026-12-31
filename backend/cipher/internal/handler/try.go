package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/worker"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	tryMaxBody  = 16 << 20 // files are base64
	tryMaxText  = 8000     // what ingest keeps of an email
	tryMaxItems = 60
	tryMaxFiles = 4
	// tryPulse keeps proxies from closing the answer while a model thinks.
	tryPulse = 15 * time.Second
)

// Try shows how Pennywise would handle something, without saving any of it.
type Try struct {
	Deps worker.TryDeps
	// busy has who is trying something: a model at home does one thing at a time.
	busy sync.Map
}

type tryRequest struct {
	Kind   string                        `json:"kind"` // message, receipt or words
	Models map[pipeline.StepID]uuid.UUID `json:"models"`

	Source  string `json:"source"` // of a message: sms or email
	Subject string `json:"subject"`
	Text    string `json:"text"`

	Shop  string              `json:"shop"`
	Items []model.ReceiptItem `json:"items"`
	Files [][]byte            `json:"files"`
}

// problem says what is wrong with the request, blank when nothing is.
func (r *tryRequest) problem() string {
	r.Text = strings.TrimSpace(r.Text)
	switch r.Kind {
	case "message":
		if r.Text == "" {
			return "Paste a bank message first."
		}
		if r.Source != model.MessageSourceEmail && r.Source != model.MessageSourceSMS {
			return "Choose whether it is an SMS or an email."
		}
	case "words":
		if r.Text == "" {
			return "Type a few words first."
		}
	case "receipt":
		if len(r.Files) == 0 && len(r.Items) == 0 {
			return "Add a picture, or type an item and its price."
		}
		if len(r.Files) > tryMaxFiles || len(r.Items) > tryMaxItems {
			return "That is too much for one receipt."
		}
	default:
		return "That request isn't valid."
	}
	if len([]rune(r.Text)) > tryMaxText {
		return "That text is too long."
	}
	return ""
}

// receipt is the typed one. Nothing about it was suggested or chosen yet.
func (r *tryRequest) receipt() model.Receipt {
	out := model.Receipt{Shop: strings.TrimSpace(r.Shop), Currency: model.BudgetCurrency}
	for _, it := range r.Items {
		out.Items = append(out.Items, model.ReceiptItem{Name: it.Name, Amount: it.Amount})
		out.Total += it.Amount
	}
	return out
}

// Run answers with one JSON line for each step as it starts and ends.
func (h *Try) Run(c *gin.Context) {
	ctx := c.Request.Context()
	userID, err := utils.UserIDFromContext(ctx)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "user not authenticated"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, tryMaxBody)
	var req tryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "That request isn't valid, or its files are too large."})
		return
	}
	if problem := req.problem(); problem != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": problem})
		return
	}
	if _, running := h.busy.LoadOrStore(userID, true); running {
		c.JSON(http.StatusConflict, gin.H{"error": "Something is still being tried. Wait for it, or stop it."})
		return
	}
	defer h.busy.Delete(userID)

	c.Header("Content-Type", "application/x-ndjson")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	var writing sync.Mutex
	write := func(line []byte) {
		writing.Lock()
		defer writing.Unlock()
		_, _ = c.Writer.Write(append(line, '\n'))
		c.Writer.Flush()
	}
	pulse, stop := context.WithCancel(ctx)
	var pulsing sync.WaitGroup
	pulsing.Go(func() {
		tick := time.NewTicker(tryPulse)
		defer tick.Stop()
		for {
			select {
			case <-pulse.Done():
				return
			case <-tick.C:
				write(nil)
			}
		}
	})
	defer pulsing.Wait()
	defer stop()

	run := worker.Try{BudgetID: utils.MustBudgetID(ctx), UserID: userID, Models: req.Models, Tell: func(s worker.TryStep) {
		line, err := json.Marshal(s)
		if err != nil {
			logger.Logger(ctx).Error("a tried step can't be shown", "step", s.Step, "error", err)
			return
		}
		write(line)
	}}
	// A step that failed has been told, so the error has nothing to add.
	switch req.Kind {
	case "message":
		err = h.Deps.Message(ctx, run, model.ReceivedMessage{
			Source: req.Source, Provider: "try", ExternalID: uuid.NewString(), Subject: strings.TrimSpace(req.Subject),
			Body: req.Text, ReceivedAt: time.Now(), SenderVerified: new(true),
		})
	case "receipt":
		err = h.Deps.Receipt(ctx, run, req.Files, req.receipt())
	case "words":
		err = h.Deps.Words(ctx, run, req.Text)
	}
	if err != nil {
		logger.Logger(ctx).Info("trying something out ended early", "kind", req.Kind)
	}
}
