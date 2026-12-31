package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/worker"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	tryMaxBody  = 16 << 20 // files are base64
	tryMaxText  = 8000     // what ingest keeps of an email
	tryMaxItems = 60
	tryMaxFiles = 4
	// tryMaxEvents and tryMaxLife keep the decide step's prompt short.
	tryMaxEvents = 10
	tryMaxLife   = 1500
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
	Kind   string                  `json:"kind"` // message, file, receipt (typed), words or cases
	Models map[string]factory.Pick `json:"models"`

	Source  string `json:"source"` // of a message: sms or email
	Subject string `json:"subject"`
	Text    string `json:"text"`

	Shop  string              `json:"shop"`
	Items []model.ReceiptItem `json:"items"`

	// Files are what a file is read from, or one PDF of an email.
	Files    [][]byte       `json:"files"`
	As       ports.FileKind `json:"as"` // blank: let a model say
	Password string         `json:"password"`
	// BankCSV is the bank's own export of the statement, to check the reading.
	BankCSV []byte `json:"bankCsv"`

	// Agent has a model weigh Events and Place, instead of choosing the
	// category the way it is done today.
	Agent  bool     `json:"agent"`
	Events []string `json:"events"`
	Place  string   `json:"place"`
	// Full shows the made-up cases to a cloud model without blanks. For anything
	// else it shows the picked cloud models what one at home would see, and only
	// the budget's owner may ask for it.
	Full bool `json:"full"`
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
		if len(r.Files) > 1 {
			return "Attach one PDF."
		}
	case "file":
		if len(r.Files) == 0 {
			return "Choose a file first."
		}
		if len(r.Files) > tryMaxFiles {
			return "That is too much for one receipt."
		}
		if len(r.BankCSV) > 0 && len(r.Files) > 1 {
			return "Compare one statement at a time."
		}
		switch r.As {
		case ports.FileStatement:
			if len(r.Files) > 1 {
				return "Try one statement at a time."
			}
		case "", ports.FileReceipt:
		default:
			return "That request isn't valid."
		}
	case "cases":
	case "words":
		if r.Text == "" {
			return "Type a few words first."
		}
	case "receipt":
		if len(r.Items) == 0 {
			return "Type an item and its price first."
		}
		if len(r.Items) > tryMaxItems {
			return "That is too much for one receipt."
		}
	default:
		return "That request isn't valid."
	}
	if len(r.Events) > tryMaxEvents || len([]rune(strings.Join(r.Events, r.Place))) > tryMaxLife {
		return "That is too much going on. Keep each to a line."
	}
	if len([]rune(r.Text)) > tryMaxText {
		return "That text is too long."
	}
	return ""
}

func (r *tryRequest) files() []worker.TryFile {
	out := make([]worker.TryFile, len(r.Files))
	for i, data := range r.Files {
		out[i] = worker.TryFile{Data: data, As: r.As, Password: r.Password, BankCSV: r.BankCSV}
	}
	return out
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

// showAll lets the picked models see everything. They run on the budget owner's
// keys and see the owner's payees, so nobody else may say so.
func (h *Try) showAll(ctx context.Context, userID uuid.UUID, picks map[string]factory.Pick) (allowed bool, err error) {
	models, err := h.Deps.Models.ListUsableForBudget(ctx, utils.MustBudgetID(ctx))
	if err != nil {
		return false, err
	}
	for _, m := range models {
		if m.UserID != userID {
			return false, nil
		}
	}
	for step, pick := range picks {
		pick.ShowAll = true
		picks[step] = pick
	}
	return true, nil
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
	if req.Full && req.Kind != "cases" {
		allowed, err := h.showAll(ctx, userID, req.Models)
		if err != nil {
			logger.Logger(ctx).Error("the models to try can't be listed", "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Your models couldn't be loaded. Try again."})
			return
		}
		if !allowed {
			c.JSON(http.StatusForbidden, gin.H{"error": "Only the budget's owner can let a cloud model see everything."})
			return
		}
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
		msg := model.ReceivedMessage{
			Source: req.Source, Provider: "try", ExternalID: uuid.NewString(), Subject: strings.TrimSpace(req.Subject),
			Body: req.Text, ReceivedAt: time.Now(), SenderVerified: new(true),
		}
		var pdf *worker.TryFile
		if files := req.files(); len(files) > 0 && req.Source == model.MessageSourceEmail {
			pdf = &files[0]
			msg.MailAccount = "try"
			msg.Attachments = []model.MessageAttachment{{ID: "try", FileName: "attached.pdf", MimeType: "application/pdf", Size: int64(len(pdf.Data))}}
		}
		var life *worker.TryLife
		if req.Agent {
			life = &worker.TryLife{Events: req.Events, Place: req.Place}
		}
		err = h.Deps.Message(ctx, run, msg, pdf, life)
	case "cases":
		err = h.Deps.Cases(ctx, run, req.Full)
	case "file":
		err = h.Deps.File(ctx, run, req.files())
	case "receipt":
		err = h.Deps.Receipt(ctx, run, nil, req.receipt())
	case "words":
		err = h.Deps.Words(ctx, run, req.Text)
	}
	if err != nil {
		logger.Logger(ctx).Info("trying something out ended early", "kind", req.Kind)
	}
}
