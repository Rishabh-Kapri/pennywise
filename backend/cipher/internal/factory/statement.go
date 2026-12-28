package factory

import (
	"context"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/bankexport"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
)

// StatementImportPipeline builds the readers for statement.json's steps. Both
// steps choose from the same readers: fallback reruns extract another way.
// Save isn't cipher's: go-pennywise-api runs it.
type StatementImportPipeline interface {
	// Extract returns the reader for this budget's extract step.
	Extract(ctx context.Context, budgetID uuid.UUID) (ports.StatementImport, error)
	// Fallback returns the reader for this budget's fallback step, run when
	// extract's rows don't check out.
	Fallback(ctx context.Context, budgetID uuid.UUID) (ports.StatementImport, error)
	// Enabled reports whether the budget runs stepID; only email and fallback
	// can be off.
	Enabled(ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID) (bool, error)
}

type statementImport struct{ stepSource }

// statementReaders are the ways to read a statement, for either step. Each
// returns rows: glm_ocr reads page images, llm the PDF's text, export a CSV
// from the bank (no model; not offered for fallback).
var statementReaders = builders[ports.StatementImport]{
	"glm_ocr": Deps.localOCR,
	"llm":     func(d Deps, a pipeline.Attempt) (ports.StatementImport, error) { return d.llm(a) },
	"export":  func(Deps, pipeline.Attempt) (ports.StatementImport, error) { return bankexport.New(), nil },
	// "docling": once it's built; the pipeline file marks it unavailable.
}

func NewStatementPipelineFactory(deps Deps) (StatementImportPipeline, error) {
	steps, err := loadPipeline(pipeline.StatementPipeline, deps)
	if err != nil {
		return nil, err
	}
	return statementImport{steps}, nil
}

func (s statementImport) Extract(ctx context.Context, budgetID uuid.UUID) (ports.StatementImport, error) {
	return s.reader(ctx, budgetID, pipeline.StepStatementExtract)
}

func (s statementImport) Fallback(ctx context.Context, budgetID uuid.UUID) (ports.StatementImport, error) {
	return s.reader(ctx, budgetID, pipeline.StepStatementFallback)
}

func (s statementImport) reader(
	ctx context.Context,
	budgetID uuid.UUID,
	stepID pipeline.StepID,
) (ports.StatementImport, error) {
	return buildStep(ctx, s.stepSource, budgetID, stepID, statementReaders,
		func(links []chainLink[ports.StatementImport]) ports.StatementImport {
			return statementChain{stepID, links}
		})
}
