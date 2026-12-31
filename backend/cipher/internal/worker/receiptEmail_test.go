package worker

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

func shopEmail(body string) model.ReceivedMessage {
	return model.ReceivedMessage{
		Source: model.MessageSourceEmail, Provider: "gmail", ExternalID: "m1", MailAccount: "asha@example.com",
		Sender: "orders@shop.example", Subject: "Your order", Body: body, SenderVerified: new(true),
	}
}

func TestCheckSendsReceiptEmailsToBeRead(t *testing.T) {
	sure := 0.95
	for name, tt := range map[string]struct {
		change func(*model.ReceivedMessage)
		read   bool
	}{
		"an email":          {func(*model.ReceivedMessage) {}, true},
		"a text":            {func(m *model.ReceivedMessage) { m.Source, m.MailAccount = model.MessageSourceSMS, "" }, false},
		"an unknown sender": {func(m *model.ReceivedMessage) { m.SenderVerified = new(false) }, false},
	} {
		msg := shopEmail("Milk ₹50 Total ₹50")
		tt.change(&msg)
		b := &fakeBroker{}
		j, _ := newJob(t, msg)
		checker := &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.ReceiptMessageType, Confidence: &sure}}
		_, err := messageReceived(MessageDeps{Broker: b, ParkLowConfidence: true, Pipeline: fakePipeline{checker: checker}})(context.Background(), j)
		require.NoError(t, err)
		require.Equal(t, tt.read, b.got[0].jobType == model.JobTypeReceiptEmail, name)
	}
}

func TestReceiptEmail(t *testing.T) {
	milk := []model.ReceiptItem{{Name: "Milk", Amount: 50}}
	pdf := []model.MessageAttachment{{ID: "a", FileName: "invoice.pdf", MimeType: "application/pdf"}}
	for name, tt := range map[string]struct {
		read    model.Receipt
		off     bool
		noModel error
		files   []model.MessageAttachment
		matched bool
		reason  string
	}{
		"read":                  {read: model.Receipt{Shop: "Mart", Items: milk, Total: 50}, matched: true, reason: "it goes on the payment"},
		"a made-up total":       {read: model.Receipt{Shop: "Mart", Items: milk, Total: 51}, reason: "how much was paid"},
		"dollars":               {read: model.Receipt{Shop: "Mart", Items: milk, Total: 50, Currency: "USD"}, reason: "another currency"},
		"no items":              {read: model.Receipt{Shop: "Mart", Total: 50}, reason: "what was bought"},
		"items only in its PDF": {read: model.Receipt{Shop: "Mart", Total: 50}, files: pdf, matched: true, reason: "it goes on the payment"},
		"switched off":          {off: true, reason: "turned off"},
		"no model at home":      {noModel: errs.New(errs.CodeAIProviderNotConfigured, "none"), reason: "your own server"},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeReceipts{category: uuid.New(), email: tt.read, off: tt.off, noModel: tt.noModel}
			b, budget := &fakeBroker{}, uuid.New()
			msg := shopEmail("Milk ₹50.00 Total ₹50.00")
			msg.Attachments = tt.files
			payload, err := json.Marshal(model.MessageExtractPayload{Message: msg})
			require.NoError(t, err)
			_, err = receiptEmail(MessageDeps{Broker: b}, ReceiptDeps{Pipeline: f, Reads: f, Categories: f, Pages: fakePages{}, Memory: &fakeReceiptMemory{}},
				BillDeps{File: func(context.Context, model.MailFileRequest) ([]byte, error) { return []byte("photo"), nil }},
			)(context.Background(), &job.Job{ID: uuid.New(), BudgetID: &budget, Payload: payload, Attempt: 1, MaxAttempts: 3})
			require.NoError(t, err)

			last := b.got[len(b.got)-1]
			require.Equal(t, model.JobTypePipelineReport, last.jobType)
			report := decodeReport(t, last.payload)
			require.Contains(t, report.Reason, tt.reason)
			require.Equal(t, tt.matched, report.Outcome == model.MessageOutcomeReceipt)
			require.Equal(t, tt.matched, b.got[0].jobType == model.JobTypeReceiptMatch)
			if tt.matched {
				var p model.ReceiptMatchPayload
				require.NoError(t, json.Unmarshal(b.got[0].payload, &p))
				require.Equal(t, f.category, *p.Receipt.Items[0].CategoryID)
				require.True(t, strings.Contains(p.Text, "Milk"))
			}
		})
	}
}
