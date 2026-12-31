package worker

import (
	"context"
	"errors"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/factory"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type fakeReader struct {
	res   model.StatementExtractResponse
	err   error
	calls int
}

func (f *fakeReader) ExtractStatement(context.Context, []byte, []string) (model.StatementExtractResponse, error) {
	f.calls++
	return f.res, f.err
}

type fakeStatementPipeline struct {
	factory.StatementImportPipeline
	extract, fallback ports.StatementImport
	fallbackErr       error
	off               pipeline.StepID // the step the budget turned off
}

func (f fakeStatementPipeline) Enabled(_ context.Context, _ uuid.UUID, step pipeline.StepID) (bool, error) {
	return step != f.off, nil
}

func (f fakeStatementPipeline) Extract(context.Context, uuid.UUID) (ports.StatementImport, error) {
	return f.extract, nil
}

func (f fakeStatementPipeline) Fallback(context.Context, uuid.UUID) (ports.StatementImport, error) {
	return f.fallback, f.fallbackErr
}

func amount(v float64) *float64 { return &v }

// adds up: 1000 - 200 = 800.
var checksOut = model.StatementExtractResponse{Sections: []model.StatementSection{{
	AccountNumber: "XX1", Kind: model.StatementKindBank, OpeningBalance: amount(1000), ClosingBalance: amount(800),
	Rows: []model.StatementRow{{Amount: 200, Direction: model.StatementDebit}},
}}}

// nothing printed to check against.
var unchecked = model.StatementExtractResponse{Sections: []model.StatementSection{{
	AccountNumber: "XX2",
	Rows:          []model.StatementRow{{Amount: 200, Direction: model.StatementDebit}},
}}}

func TestReadStatement(t *testing.T) {
	const pdf, fallbackStep = "%PDF-1.7", pipeline.StepStatementFallback
	for _, tt := range []struct {
		name          string
		first, second fakeReader
		fallbackErr   error
		off           pipeline.StepID
		file          string
		wantAccount   string
		wantFallback  int // times the fallback reader ran
	}{
		{"first read checks out", fakeReader{res: checksOut}, fakeReader{res: unchecked}, nil, "", pdf, "XX1", 0},
		{"fallback checks out", fakeReader{res: unchecked}, fakeReader{res: checksOut}, nil, "", pdf, "XX1", 1},
		{"fallback no better", fakeReader{res: unchecked}, fakeReader{}, nil, "", pdf, "XX2", 1},
		{"fallback fails", fakeReader{res: unchecked}, fakeReader{err: errors.New("model down")}, nil, "", pdf, "XX2", 1},
		{"fallback can't be built", fakeReader{res: unchecked}, fakeReader{}, errors.New("no model"), "", pdf, "XX2", 0},
		{"fallback turned off", fakeReader{res: unchecked}, fakeReader{res: checksOut}, nil, fallbackStep, pdf, "XX2", 0},
		{"CSV has no fallback", fakeReader{res: unchecked}, fakeReader{res: checksOut}, nil, "", "Date,Narration\n", "XX2", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			steps := fakeStatementPipeline{extract: &tt.first, fallback: &tt.second, fallbackErr: tt.fallbackErr, off: tt.off}
			res, err := readStatement(context.Background(), steps, uuid.New(), []byte(tt.file), nil)
			require.NoError(t, err)
			require.Equal(t, tt.wantAccount, res.Sections[0].AccountNumber)
			require.Equal(t, 1, tt.first.calls, "extract ran")
			require.Equal(t, tt.wantFallback, tt.second.calls, "fallback ran")
		})
	}
}
