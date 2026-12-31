package worker

import (
	"context"
	"os/exec"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/progress"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// tryReader reads one row; right says whether it adds up.
type tryReader struct {
	right     bool
	err       error
	passwords *[]string
}

func (r tryReader) ExtractStatement(ctx context.Context, _ []byte, passwords []string) (model.StatementExtractResponse, error) {
	if r.passwords != nil {
		*r.passwords = passwords
	}
	progress.ReportCount(ctx, "reading pages", 1, 2)
	closing := 500.0
	if r.right {
		closing = 800
	}
	return model.StatementExtractResponse{PasswordIndex: -1, Sections: []model.StatementSection{{
		Kind: model.StatementKindBank, OpeningBalance: new(1000.0), ClosingBalance: &closing,
		Rows: []model.StatementRow{{Date: "2026-12-01", Description: "RENT", Amount: 200, Direction: model.StatementDebit}},
	}}}, r.err
}

type tryStatements struct {
	first, again ports.StatementImport
	kind         ports.FileKind
	sawPage      *bool
	picked       map[pipeline.StepID]factory.Pick
	adapters     *[]string // what the readers were built with
	usual        string    // the budget's reader
}

func (s tryStatements) Reader(context.Context, uuid.UUID, pipeline.StepID) (string, error) {
	return s.usual, nil
}

func (s tryStatements) Extract(ctx context.Context, _ uuid.UUID) (ports.StatementImport, error) {
	choice, _ := pipeline.ChoiceFor(ctx, pipeline.StepStatementExtract)
	*s.adapters = append(*s.adapters, choice.Adapter)
	return s.first, nil
}

func (s tryStatements) Fallback(context.Context, uuid.UUID) (ports.StatementImport, error) {
	if s.again == nil {
		return nil, errs.New(errs.CodeAIProviderNotConfigured, "none")
	}
	return s.again, nil
}

func (tryStatements) Enabled(context.Context, uuid.UUID, pipeline.StepID) (bool, error) {
	return true, nil
}

func (s tryStatements) WithModel(ctx context.Context, _ uuid.UUID, step pipeline.StepID, pick factory.Pick) (context.Context, error) {
	s.picked[step] = pick
	return ctx, nil
}

func (s tryStatements) Identify(context.Context, uuid.UUID) (ports.FileIdentifier, error) {
	return s, nil
}

func (s tryStatements) IdentifyFile(_ context.Context, text string, page []byte) (ports.FileVerdict, error) {
	*s.sawPage = text == "" && len(page) > 0
	return ports.FileVerdict{Kind: s.kind, Why: "it says so"}, nil
}

type tryPages struct{}

func (tryPages) Pages(_ context.Context, files [][]byte) ([][]byte, error) { return files, nil }

func fileDeps(kind ports.FileKind, first, again ports.StatementImport) (TryDeps, tryStatements) {
	deps, _ := tryDeps(fakePipeline{})
	s := tryStatements{first: first, again: again, kind: kind, sawPage: new(bool), picked: map[pipeline.StepID]factory.Pick{}, adapters: &[]string{}}
	deps.Statements.Import = s
	deps.Receipts.Pages = tryPages{}
	return deps, s
}

const (
	tryPDF = "%PDF-1.4 not a real one"
	tryCSV = "Date,Narration,Amount\n01/12/26,RENT,200"
	tryJPG = "\xff\xd8\xff photo"
)

func TestTryingAFile(t *testing.T) {
	good, bad := tryReader{right: true}, tryReader{}
	for name, tt := range map[string]struct {
		file         TryFile
		kind         ports.FileKind
		first, again ports.StatementImport
		want         []string
		kept         string
	}{
		"the person says it is a statement": {
			TryFile{Data: []byte(tryPDF), As: ports.FileStatement}, "", good, nil, []string{"statement.extract done", "end done"}, tryStepStatement,
		},
		"rows that don't add up are read again": {
			TryFile{Data: []byte(tryPDF), As: ports.FileStatement}, "", bad, good,
			[]string{"statement.extract done", "statement.fallback done", "end done"}, tryStepReread,
		},
		"a second reading that is no better isn't kept": {
			TryFile{Data: []byte(tryPDF), As: ports.FileStatement}, "", bad, bad,
			[]string{"statement.extract done", "statement.fallback done", "end done"}, tryStepStatement,
		},
		"no model to read it again": {
			TryFile{Data: []byte(tryPDF), As: ports.FileStatement}, "", bad, nil,
			[]string{"statement.extract done", "statement.fallback failed", "end done"}, tryStepStatement,
		},
		"a csv needs no model to be known": {
			TryFile{Data: []byte(tryCSV)}, ports.FileOther, good, nil, []string{"identify done", "statement.extract done", "end done"}, tryStepStatement,
		},
		"a photo of something else": {
			TryFile{Data: []byte(tryJPG)}, ports.FileOther, good, nil, []string{"identify done", "end done"}, "",
		},
		"a photo of a statement": {
			TryFile{Data: []byte(tryJPG)}, ports.FileStatement, good, nil, []string{"identify done", "statement.extract failed"}, "",
		},
		"a server that is off": {
			TryFile{Data: []byte(tryPDF), As: ports.FileStatement}, "", tryReader{err: errs.New(errs.CodeAIModelUnreachable, "off")}, nil,
			[]string{"statement.extract failed"}, "",
		},
	} {
		t.Run(name, func(t *testing.T) {
			deps, fake := fileDeps(tt.kind, tt.first, tt.again)
			var steps []TryStep
			_ = deps.File(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)}, []TryFile{tt.file})
			require.Equal(t, tt.want, names(steps))
			last := steps[len(steps)-1]
			if end, ok := last.Output.(TryStatementEnd); ok {
				require.Equal(t, tt.kept, end.Kept)
				require.Equal(t, tt.kept == tryStepReread || tt.first == good, end.Statement.AddsUp)
			} else {
				require.Empty(t, tt.kept)
			}
			if string(tt.file.Data) == tryCSV {
				require.Equal(t, []string{"export"}, *fake.adapters, "a CSV has one reader, whatever the budget uses")
			}
			require.Equal(t, string(tt.file.Data) == tryJPG, *fake.sawPage, "only a photo is shown as a picture")
		})
	}
}

func TestATriedStatementTakesThePickedReaderAndPassword(t *testing.T) {
	var passwords []string
	deps, fake := fileDeps("", tryReader{right: true, passwords: &passwords}, nil)
	pick := factory.Pick{ModelID: uuid.New(), Adapter: "llm"}
	var doing []string
	require.NoError(t, deps.File(context.Background(), Try{
		BudgetID: uuid.New(), Models: map[string]factory.Pick{tryStepStatement: pick},
		Tell: func(s TryStep) {
			if s.Doing != "" {
				doing = append(doing, s.Doing)
			}
		},
	}, []TryFile{{Data: []byte(tryPDF), As: ports.FileStatement, Password: "typed"}}))
	require.Equal(t, map[pipeline.StepID]factory.Pick{pipeline.StepStatementExtract: pick}, fake.picked)
	require.Equal(t, []string{"typed"}, passwords)
	require.Equal(t, []string{"reading pages, 1 of 2 done"}, doing)
}

func TestTryingAStatementEmail(t *testing.T) {
	statement := &fakeChecker{verdict: ports.TxnVerdict{MessageType: ports.StatementMessageType}}
	email := model.ReceivedMessage{
		Source: "email", MailAccount: "try", ExternalID: "1", Body: "Your statement is attached", SenderVerified: new(true),
		Attachments: []model.MessageAttachment{{ID: "try", FileName: "a.pdf", MimeType: "application/pdf"}},
	}
	deps, _ := fileDeps("", tryReader{right: true}, nil)
	deps.Messages.Pipeline = fakePipeline{checker: statement}
	// Turned off for the budget, as while its models weren't good enough.
	deps.Messages.StatementSteps = offSwitch{}
	broker := &fakeBroker{}
	deps.Messages.Broker = broker
	var steps []TryStep
	require.NoError(t, deps.Message(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)}, email, &TryFile{Data: []byte(tryPDF)}, nil))
	require.Equal(t, []string{"check done", "statement.extract done", "end done"}, names(steps))
	require.Empty(t, broker.got)

	// Any other email's PDF is left alone.
	deps.Messages.Pipeline = fakePipeline{checker: &fakeChecker{}}
	steps = nil
	require.NoError(t, deps.Message(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)}, email, &TryFile{Data: []byte(tryPDF)}, nil))
	require.Equal(t, []string{"check done", "end done"}, names(steps))
}

type offSwitch struct{}

func (offSwitch) Enabled(context.Context, uuid.UUID, pipeline.StepID) (bool, error) {
	return false, nil
}

func TestAPDFIsReadThoughTheBudgetReadsCSVs(t *testing.T) {
	for _, usual := range []string{"export", "llm"} {
		deps, fake := fileDeps("", tryReader{right: true}, nil)
		fake.usual = usual
		deps.Statements.Import = fake
		var steps []TryStep
		require.NoError(t, deps.File(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)}, []TryFile{{Data: []byte(tryPDF), As: ports.FileStatement}}))
		require.Equal(t, usual == "export", steps[0].Output.(TryStatement).Instead)
		require.Equal(t, map[string][]string{"export": {"llm"}, "llm": {""}}[usual], *fake.adapters)
	}
}

func TestAFileThatCantBeOpenedSaysWhy(t *testing.T) {
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("poppler-utils isn't installed")
	}
	deps, _ := fileDeps(ports.FileStatement, tryReader{}, nil)
	var steps []TryStep
	require.Error(t, deps.File(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)}, []TryFile{{Data: []byte(tryPDF)}}))
	require.Equal(t, []string{"identify failed"}, names(steps))
	require.Regexp(t, "^Could not read this PDF: ", steps[0].Error)
	require.Empty(t, steps[0].Calls)

	// Nothing points at a model's answer when there is none.
	require.Equal(t, "", tryProblem(errs.New(errs.CodeInternalError, "secret detail")))
	require.Equal(t, "Could not read page 2.", tryProblem(errs.Wrap(errs.CodeStatementExtractFailed, "could not read page 2", errs.New(errs.CodeInternalError, "x"))))
}

// tryBank answers a CSV with the bank's rows, and a PDF with a reading.
type tryBank struct{ tryReader }

func (r tryBank) ExtractStatement(ctx context.Context, data []byte, passwords []string) (model.StatementExtractResponse, error) {
	if isPDF(data) {
		return r.tryReader.ExtractStatement(ctx, data, passwords)
	}
	return model.StatementExtractResponse{Sections: []model.StatementSection{{Rows: []model.StatementRow{
		{Date: "2026-12-01", Description: "RENT", Amount: 200, Direction: model.StatementDebit},
		{Date: "2026-12-04", Description: "BOOKS", Amount: 50, Direction: model.StatementDebit},
	}}}}, nil
}

func TestAReadingIsHeldAgainstTheBanksCSV(t *testing.T) {
	deps, fake := fileDeps("", tryBank{}, tryReader{right: true})
	run := func(csv string) (steps []TryStep) {
		require.NoError(t, deps.File(context.Background(), Try{BudgetID: uuid.New(), Tell: told(&steps)},
			[]TryFile{{Data: []byte(tryPDF), As: ports.FileStatement, BankCSV: []byte(csv)}}))
		return steps
	}
	steps := run(tryCSV)
	require.Equal(t, []string{"statement.extract done", "statement.fallback done", "compare done", "end done"}, names(steps))
	compared := steps[2].Output.(TryCompared)
	require.Equal(t, 1, compared.First.Right)
	require.Equal(t, "BOOKS", compared.Again.Missing[0].Description)
	require.Equal(t, compared.Again, steps[3].Output.(TryStatementEnd).Compared, "the kept reading is the one that counts")
	require.Equal(t, "export", (*fake.adapters)[1])

	// Another PDF is no answer to check against, but the reading still stands.
	steps = run(tryPDF)
	require.Equal(t, "compare failed", names(steps)[2])
	require.Contains(t, steps[2].Error, "bank's CSV")
	require.Nil(t, steps[3].Output.(TryStatementEnd).Compared)
}
