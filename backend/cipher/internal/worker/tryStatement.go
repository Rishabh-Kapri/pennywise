package worker

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"strings"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/llmusage"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/statementcheck"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/statementpdf"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// maxFirstPage is more than telling a statement from a receipt needs.
const maxFirstPage = 6000

// csvReader is the adapter that reads a bank's CSV, and nothing else.
const csvReader = "export"

// TryFileEnd ends a file that is neither a statement nor a receipt.
type TryFileEnd struct {
	File ports.FileKind `json:"file"`
}

// TryStatement is one reading of a statement, and whether its rows add up to
// what the statement prints.
type TryStatement struct {
	Sections []model.StatementSection `json:"sections"`
	AddsUp   bool                     `json:"addsUp"`
	Reasons  []string                 `json:"reasons,omitempty"`
	// Instead: the budget's own reader can't read PDFs, so a model did.
	Instead bool `json:"instead,omitempty"`
}

// TryStatementEnd is the reading that would be kept.
type TryStatementEnd struct {
	Statement TryStatement `json:"statement"`
	// Kept is the step it came from.
	Kept string `json:"kept"`
	// Compared is the kept reading beside the bank's CSV, when there is one.
	Compared *statementcheck.Comparison `json:"compared,omitempty"`
}

// TryCompared is each reading beside the bank's CSV.
type TryCompared struct {
	First *statementcheck.Comparison `json:"first"`
	Again *statementcheck.Comparison `json:"again,omitempty"`
}

func shownStatement(res model.StatementExtractResponse) TryStatement {
	check := statementcheck.Check(res)
	return TryStatement{Sections: emptyNotNull(res.Sections), AddsUp: check.OK(), Reasons: check.Reasons}
}

func reportsStatement(j *job.Job) bool {
	var p model.PipelineReportPayload
	return j.Type == model.JobTypePipelineReport && json.Unmarshal(j.Payload, &p) == nil && p.Outcome == model.MessageOutcomeStatement
}

// File finds out what files are, unless the person said, and reads them as that.
// Several are the pages of one receipt.
func (d TryDeps) File(ctx context.Context, t Try, files []TryFile) error {
	first := files[0]
	kind := first.As
	if kind == "" {
		if err := d.step(ctx, t, tryStepIdentify, func(ctx context.Context) (any, error) {
			got, err := d.identify(ctx, t, first)
			kind = got.Kind
			return got, err
		}); err != nil {
			return err
		}
	}
	switch kind {
	case ports.FileStatement:
		return d.statement(ctx, t, first)
	case ports.FileReceipt:
		pages := make([][]byte, len(files))
		for i, f := range files {
			pages[i] = f.Data
		}
		return d.Receipt(ctx, t, pages, model.Receipt{})
	}
	t.Tell(TryStep{Step: tryStepEnd, State: TryDone, Output: TryFileEnd{File: ports.FileOther}})
	return nil
}

func isPDF(data []byte) bool {
	return bytes.HasPrefix(bytes.TrimLeft(data, "\x00\t\r\n "), []byte("%PDF-"))
}

// isPicture knows the photos a receipt may be: JPEG, PNG and WebP.
func isPicture(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0xff, 0xd8, 0xff}) || bytes.HasPrefix(data, []byte("\x89PNG")) ||
		len(data) > 12 && bytes.HasPrefix(data, []byte("RIFF")) && string(data[8:12]) == "WEBP"
}

func (d TryDeps) identify(ctx context.Context, t Try, f TryFile) (ports.FileVerdict, error) {
	if !isPDF(f.Data) && !isPicture(f.Data) {
		return ports.FileVerdict{Kind: ports.FileStatement, Why: "a CSV can only be a bank's export"}, nil
	}
	if pick, ok := t.Models[tryStepIdentify]; ok {
		pick.Adapter = "llm"
		var err error
		if ctx, err = d.Statements.Import.WithModel(ctx, t.BudgetID, pipeline.StepStatementFallback, pick); err != nil {
			return ports.FileVerdict{}, err
		}
	}
	identifier, err := d.Statements.Import.Identify(ctx, t.BudgetID)
	if err != nil {
		return ports.FileVerdict{}, err
	}
	text, page, err := d.firstPage(ctx, t, f)
	if err != nil {
		return ports.FileVerdict{}, err
	}
	return identifier.IdentifyFile(llmusage.WithPurpose(ctx, model.LLMPurposeStatementIdentify), text, page)
}

// firstPage is a PDF's own text when it has some, else a picture of it.
func (d TryDeps) firstPage(ctx context.Context, t Try, f TryFile) (string, []byte, error) {
	if !isPDF(f.Data) {
		pages, err := d.Receipts.Pages.Pages(ctx, [][]byte{f.Data})
		if err != nil {
			return "", nil, err
		}
		return "", pages[0], nil
	}
	passwords := d.passwords(ctx, t, f)
	pages, _, err := statementpdf.Text(ctx, f.Data, passwords)
	if errs.HasCode(err, errs.CodeStatementPasswordRequired) {
		return "", nil, err
	}
	if err == nil {
		if text := []rune(strings.TrimSpace(pages[0])); len(text) > 0 {
			return string(text[:min(len(text), maxFirstPage)]), nil, nil
		}
	}
	dir, err := os.MkdirTemp("", "try-page-*")
	if err != nil {
		return "", nil, errs.Wrap(errs.CodeInternalError, "could not stage the page", err)
	}
	defer os.RemoveAll(dir)
	paths, _, err := statementpdf.RenderFirst(ctx, dir, f.Data, passwords, 1)
	if err != nil {
		return "", nil, err
	}
	if len(paths) == 0 {
		return "", nil, errs.New(errs.CodeInvalidArgument, "This PDF has no pages.")
	}
	png, err := os.ReadFile(paths[0])
	return "", png, err
}

func (d TryDeps) passwords(ctx context.Context, t Try, f TryFile) []string {
	var out []string
	if f.Password != "" {
		out = append(out, f.Password)
	}
	for _, saved := range d.Statements.Passwords.saved(ctx, t.BudgetID) {
		out = append(out, saved.password)
	}
	return out
}

// statement reads f the way an upload is read, and keeps nothing.
func (d TryDeps) statement(ctx context.Context, t Try, f TryFile) error {
	steps := &shownStatementSteps{StatementImportPipeline: d.Statements.Import, d: d, t: t, csv: !isPDF(f.Data)}
	if isPicture(f.Data) {
		return d.step(ctx, t, tryStepStatement, func(context.Context) (any, error) {
			return nil, errs.New(errs.CodeInvalidArgument, "A statement is read from a PDF or a bank's CSV, not from a photo.")
		})
	}
	res, err := readStatement(ctx, steps, t.BudgetID, f.Data, d.passwords(ctx, t, f))
	if err != nil {
		return err // told by the step it stopped
	}
	end := TryStatementEnd{Statement: shownStatement(res), Kept: tryStepStatement}
	if steps.again != nil && statementcheck.Better(statementcheck.Check(*steps.again), statementcheck.Check(*steps.first)) {
		end.Kept = tryStepReread
	}
	if len(f.BankCSV) > 0 {
		// A CSV that can't be read has been told, and the reading still stands.
		if compared, err := d.compared(ctx, t, steps, f.BankCSV); err == nil {
			end.Compared = compared.First
			if end.Kept == tryStepReread {
				end.Compared = compared.Again
			}
		}
	}
	t.Tell(TryStep{Step: tryStepEnd, State: TryDone, Output: end})
	return nil
}

// compared reads the bank's CSV, which needs no model, and holds the readings
// against it.
func (d TryDeps) compared(ctx context.Context, t Try, steps *shownStatementSteps, csv []byte) (out TryCompared, err error) {
	err = d.step(ctx, t, tryStepCompare, func(ctx context.Context) (any, error) {
		if isPDF(csv) || isPicture(csv) {
			return nil, errs.New(errs.CodeInvalidArgument, "The file to compare with has to be the bank's CSV.")
		}
		ctx = pipeline.WithChoice(ctx, &model.MessageStepChoice{Step: string(pipeline.StepStatementExtract), Adapter: csvReader})
		reader, err := d.Statements.Import.Extract(ctx, t.BudgetID)
		if err != nil {
			return nil, err
		}
		bank, err := reader.ExtractStatement(ctx, csv, nil)
		if err != nil {
			return nil, err
		}
		first := statementcheck.Compare(bank, *steps.first)
		out.First = &first
		if steps.again != nil {
			again := statementcheck.Compare(bank, *steps.again)
			out.Again = &again
		}
		return out, nil
	})
	return out, err
}

// shownStatementSteps tells of each reading. A reader is built when it runs, so
// one that can't be is told like one that failed.
type shownStatementSteps struct {
	factory.StatementImportPipeline
	d            TryDeps
	t            Try
	csv          bool
	first, again *model.StatementExtractResponse
}

func (s *shownStatementSteps) Extract(context.Context, uuid.UUID) (ports.StatementImport, error) {
	return shownReader{s, tryStepStatement, pipeline.StepStatementExtract, s.StatementImportPipeline.Extract, &s.first}, nil
}

func (s *shownStatementSteps) Fallback(context.Context, uuid.UUID) (ports.StatementImport, error) {
	return shownReader{s, tryStepReread, pipeline.StepStatementFallback, s.StatementImportPipeline.Fallback, &s.again}, nil
}

type shownReader struct {
	steps *shownStatementSteps
	name  string
	step  pipeline.StepID
	build func(context.Context, uuid.UUID) (ports.StatementImport, error)
	kept  **model.StatementExtractResponse
}

func (r shownReader) ExtractStatement(ctx context.Context, pdf []byte, passwords []string) (res model.StatementExtractResponse, err error) {
	d, t := r.steps.d, r.steps.t
	err = d.step(ctx, t, r.name, func(ctx context.Context) (any, error) {
		var err error
		if pick, ok := t.Models[r.name]; r.steps.csv {
			// The only reader for one, whatever the budget reads its PDFs with.
			ctx = pipeline.WithChoice(ctx, &model.MessageStepChoice{Step: string(r.step), Adapter: csvReader})
		} else if ok {
			if ctx, err = d.Statements.Import.WithModel(ctx, t.BudgetID, r.step, pick); err != nil {
				return nil, err
			}
		}
		instead := false
		if _, picked := t.Models[r.name]; !picked && !r.steps.csv {
			usual, err := d.Statements.Import.Reader(ctx, t.BudgetID, r.step)
			if err != nil {
				return nil, err
			}
			if instead = usual == csvReader; instead {
				ctx = pipeline.WithChoice(ctx, &model.MessageStepChoice{Step: string(r.step), Adapter: "llm"})
			}
		}
		reader, err := r.build(ctx, t.BudgetID)
		if err != nil {
			return nil, err
		}
		if res, err = reader.ExtractStatement(ctx, pdf, passwords); err != nil {
			return nil, err
		}
		*r.kept = &res
		shown := shownStatement(res)
		shown.Instead = instead
		return shown, nil
	})
	return res, err
}
