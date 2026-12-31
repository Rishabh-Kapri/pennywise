package factory

import (
	"context"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/adapters/bankexport"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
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
	// WithModel picks the model of one step, for what is built under its ctx.
	WithModel(ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID, pick Pick) (context.Context, error)
	// Reader is the adapter the budget reads statements with at stepID.
	Reader(ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID) (string, error)
	// Identify tells what a file is, with a model that may read statements. Its
	// pick is fallback's.
	Identify(ctx context.Context, budgetID uuid.UUID) (ports.FileIdentifier, error)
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

var fileIdentifiers = builders[ports.FileIdentifier]{
	"llm": func(d Deps, a pipeline.Attempt) (ports.FileIdentifier, error) { return d.llm(a) },
}

// Identify is no step of the pipeline file: only trying something out uses it.
// It runs the model fallback reads text with, which may see statements.
func (s statementImport) Identify(ctx context.Context, budgetID uuid.UUID) (ports.FileIdentifier, error) {
	if _, picked := pipeline.ChoiceFor(ctx, pipeline.StepStatementFallback); !picked {
		ctx = pipeline.WithChoice(ctx, &model.MessageStepChoice{Step: string(pipeline.StepStatementFallback), Adapter: "llm"})
	}
	return buildStep(ctx, s.stepSource, budgetID, pipeline.StepStatementFallback, fileIdentifiers,
		func(links []chainLink[ports.FileIdentifier]) ports.FileIdentifier { return links[0].port })
}

func (s statementImport) Reader(ctx context.Context, budgetID uuid.UUID, stepID pipeline.StepID) (string, error) {
	step, err := s.step(stepID)
	if err != nil {
		return "", err
	}
	override, err := s.override(ctx, budgetID, stepID)
	if err != nil {
		return "", err
	}
	return pipeline.Resolve(step, override, nil).Effective.Adapter, nil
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
