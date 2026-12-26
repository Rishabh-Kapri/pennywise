package worker

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type fakeBills struct {
	text             string
	bill             model.BillNotice
	fileErr, pageErr error
}

func (f fakeBills) BillPages(context.Context, []byte) ([][]byte, string, error) {
	return [][]byte{{1}}, f.text, f.pageErr
}
func (f fakeBills) ReadBill(context.Context, [][]byte, string) (model.BillNotice, error) {
	return f.bill, nil
}
func (f fakeBills) deps() BillDeps {
	return BillDeps{
		Pages:  f,
		Reader: func(context.Context, uuid.UUID) (ports.BillReader, error) { return f, nil },
		File:   func(context.Context, model.MailFileRequest) ([]byte, error) { return nil, f.fileErr },
	}
}

func billEmail() model.ReceivedMessage {
	m := testMessage
	m.Source, m.SenderVerified, m.MailAccount = model.MessageSourceEmail, new(true), "me@example.com"
	m.Subject, m.Body = "Your bill is here", "See the attached bill."
	m.Attachments = []model.MessageAttachment{{FileName: "logo.png", MimeType: "image/png"}, {FileName: "bill.pdf", MimeType: "application/pdf"}}
	return m
}

func savedBill(t *testing.T, b *fakeBroker) model.BillNotice {
	t.Helper()
	require.Len(t, b.got, 2)
	require.Equal(t, model.JobTypeBillSave, b.got[0].jobType)
	require.Equal(t, model.MessageOutcomeBill, decodeReport(t, b.got[1].payload).Outcome)
	var p model.BillSavePayload
	require.NoError(t, json.Unmarshal(b.got[0].payload, &p))
	return p.Bill
}

func TestBillWithAPDFIsReadFromIt(t *testing.T) {
	broker := &fakeBroker{}
	j, _ := newJob(t, billEmail())
	_, err := messageReceived(WorkerDeps{Broker: broker, Pipeline: fakePipeline{
		checker: &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.BillMessageType}}}})(context.Background(), j)
	require.NoError(t, err)
	require.Len(t, broker.got, 1)
	require.Equal(t, model.JobTypeBillRead, broker.got[0].jobType)
	var p model.MessageExtractPayload
	require.NoError(t, json.Unmarshal(broker.got[0].payload, &p))

	bill := model.BillNotice{Biller: "Zipnet", Amount: 942.82, DueDate: "2027-01-03", Connection: "02244556677"}
	text := "Zipnet ID 02244556677_wifi Amount due 942.82 by 03-Jan-2027"
	run := func(f fakeBills, email model.BillNotice, last bool) (*fakeBroker, error) {
		broker := &fakeBroker{}
		j, _ := newJob(t, p)
		if j.Attempt, j.MaxAttempts = 1, 3; last {
			j.Attempt = 3
		}
		_, err := billRead(WorkerDeps{Broker: broker, Bills: f.deps(), Pipeline: fakePipeline{extractor: fakeExtractor{bill: email}}})(context.Background(), j)
		return broker, err
	}

	b, err := run(fakeBills{text: text, bill: bill}, model.BillNotice{}, false)
	require.NoError(t, err)
	require.Equal(t, bill, savedBill(t, b))
	b, err = run(fakeBills{bill: bill}, model.BillNotice{}, false)
	require.NoError(t, err)
	require.Equal(t, bill, savedBill(t, b), "a scan has no text to check against")

	// Figures the PDF doesn't have are dropped, and the user is asked.
	wrong := bill
	wrong.Amount, wrong.Connection = 1042.82, "02244556678"
	b, err = run(fakeBills{text: text, bill: wrong}, model.BillNotice{Biller: "Zipnet"}, false)
	require.NoError(t, err)
	require.Equal(t, model.BillNotice{Biller: "Zipnet", DueDate: "2027-01-03", Problem: "Couldn't read the amount. Fill it in from the bill."}, savedBill(t, b))

	// A locked PDF isn't retried. A download that failed is, until the last try.
	locked := errs.New(errs.CodeInvalidArgument, "Locked.")
	b, err = run(fakeBills{pageErr: locked}, model.BillNotice{Biller: "Zipnet"}, false)
	require.NoError(t, err)
	require.Equal(t, model.BillNotice{Biller: "Zipnet", Problem: "Locked."}, savedBill(t, b))
	b, err = run(fakeBills{fileErr: errors.New("down")}, model.BillNotice{}, false)
	require.Error(t, err)
	require.Empty(t, b.got)
	b, err = run(fakeBills{fileErr: errors.New("down")}, model.BillNotice{}, true)
	require.NoError(t, err)
	require.Contains(t, savedBill(t, b).Problem, "couldn't be downloaded or read")
}

func TestTextBill(t *testing.T) {
	m := billEmail()
	m.Body, m.ReceivedAt = "Rs 512.40 for Streamly", time.Date(2026, 12, 27, 0, 0, 0, 0, time.UTC)
	full := model.BillNotice{Biller: "Streamly", Amount: 512.4, DueDate: "2026-12-28"}
	part := model.BillNotice{Biller: "Streamly", Amount: 512.4}

	got, ok := textBill(model.MandateMessageType, m, full)
	require.True(t, ok)
	require.Equal(t, full, got)
	_, ok = textBill(model.MandateMessageType, m, part)
	require.False(t, ok, "a new mandate without a date has nothing to add")
	got, ok = textBill(model.BillMessageType, m, part)
	require.True(t, ok)
	require.Equal(t, "Couldn't read the due date. Fill it in from the bill.", got.Problem)
	got, ok = textBill(model.PaymentFailedMessageType, m, part)
	require.True(t, ok)
	require.Equal(t, failedPayment, got.Problem)
	require.Equal(t, "2026-12-27", got.DueDate)
	m.Source = model.MessageSourceSMS
	_, ok = textBill(model.BillMessageType, m, part)
	require.False(t, ok)
}

// A bill's PDF is read by rules while no model may see it, and waits for the
// owner's server when they can't.
func TestBillWithoutAModel(t *testing.T) {
	off := errs.New(errs.CodeAIModelUnreachable, "off")
	clear := "Zipnet\nCustomer ID 02244556677\nTotal amount due Rs. 942.82\nDue date 03-Jan-2027"
	run := func(text string, readErr error, age time.Duration) (*fakeBroker, error) {
		broker, f := &fakeBroker{}, fakeBills{text: text}
		deps := f.deps()
		deps.Reader = func(context.Context, uuid.UUID) (ports.BillReader, error) { return nil, readErr }
		j, _ := newJob(t, model.MessageExtractPayload{Message: billEmail()})
		j.Attempt, j.MaxAttempts, j.CreatedAt = 3, 3, time.Now().Add(-age)
		_, err := billRead(WorkerDeps{Broker: broker, Bills: deps, Pipeline: fakePipeline{extractor: fakeExtractor{bill: model.BillNotice{Biller: "Zipnet"}}}})(context.Background(), j)
		return broker, err
	}
	for _, readErr := range []error{off, errs.New(errs.CodeAIModelNotAllowed, "cloud only")} {
		b, err := run(clear, readErr, time.Minute)
		require.NoError(t, err)
		require.Equal(t, model.BillNotice{Biller: "Zipnet", Amount: 942.82, DueDate: "2027-01-03", Connection: "02244556677"}, savedBill(t, b))
	}

	b, err := run("Pay 942.82 or 992.82", off, time.Hour)
	require.True(t, errs.HasCode(err, errs.CodeAIModelUnreachable), err)
	require.Empty(t, b.got)

	b, err = run("Pay 942.82 or 992.82", off, 49*time.Hour)
	require.NoError(t, err)
	require.NotEmpty(t, savedBill(t, b).Problem, "after two days the user fills it in")
}
