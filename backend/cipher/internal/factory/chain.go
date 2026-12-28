package factory

import (
	"context"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/jobrunner"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/pipeline"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// chainLink is one model to try. name is what logs call it, e.g.
// "decisions:typesafe/jev-latest"; model is what the job's progress shows.
type chainLink[P any] struct {
	name  string
	model string
	port  P
}

type checkChain struct {
	links []chainLink[ports.CheckTransaction]
}

// firstSuccess calls each link in order and returns the first answer. Any error
// moves to the next link, unless the job itself was cancelled. When all fail and
// one was on a server that is off, that is the error.
func firstSuccess[P, R any](
	ctx context.Context,
	step pipeline.StepID,
	links []chainLink[P],
	call func(P) (R, error),
) (R, error) {
	log := logger.Logger(ctx).With("step", step)
	log.Debug("chain started", "links", linkNames(links))

	var zero R
	if len(links) == 0 {
		return zero, errs.New(errs.CodeAdapterNotConfigured, "no model configured for %s", step)
	}
	var lastErr, offErr error
	for i, link := range links {
		log.Debug("chain trying model", "model", link.name, "position", i+1, "of", len(links))
		if len(links) > 1 {
			jobrunner.ReportProgress(ctx, job.Progress{Message: "Asking " + link.model, Current: i + 1, Total: len(links)})
		}
		startedAt := time.Now()
		res, err := call(link.port)
		elapsedMs := time.Since(startedAt).Milliseconds()
		if err == nil {
			if i == 0 {
				log.Debug("chain answered", "model", link.name, "elapsedMs", elapsedMs)
			} else {
				log.Info("chain answered after fallback", "model", link.name, "position", i+1, "elapsedMs", elapsedMs)
			}
			return res, nil
		}
		if ctx.Err() != nil {
			log.Warn("chain stopped, job cancelled", "model", link.name, "error", ctx.Err())
			return zero, ctx.Err() // don't try next model on context cancel
		}
		lastErr = err
		if errs.HasCode(err, errs.CodeAIModelUnreachable) {
			offErr = err
		}
		if i < len(links)-1 {
			log.Warn("model failed, trying next",
				"model", link.name, "next", links[i+1].name, "elapsedMs", elapsedMs, "status", errs.StatusOf(err))
		} else {
			log.Warn("last model failed", "model", link.name, "elapsedMs", elapsedMs, "status", errs.StatusOf(err))
		}
	}
	log.Error("every model in the chain failed", "links", linkNames(links), "status", errs.StatusOf(lastErr))
	if offErr != nil {
		return zero, offErr // the job can wait for that server
	}
	return zero, lastErr
}

func (c checkChain) Check(ctx context.Context, msg ports.Message) (ports.TxnVerdict, error) {
	return firstSuccess(ctx, pipeline.StepCheck, c.links, func(link ports.CheckTransaction) (ports.TxnVerdict, error) {
		return link.Check(ctx, msg)
	})
}

type extractChain struct {
	links []chainLink[ports.ExtractTxn]
}

func (c extractChain) Extract(ctx context.Context, msg ports.Message) (ports.ExtractedEntities, error) {
	return firstSuccess(ctx, pipeline.StepExtract, c.links, func(link ports.ExtractTxn) (ports.ExtractedEntities, error) {
		return link.Extract(ctx, msg)
	})
}

func (c extractChain) ExtractBill(ctx context.Context, msg ports.Message) (sharedModel.BillNotice, error) {
	return firstSuccess(ctx, pipeline.StepExtract, c.links, func(link ports.ExtractTxn) (sharedModel.BillNotice, error) {
		return link.ExtractBill(ctx, msg)
	})
}

func (c extractChain) ExtractRefund(ctx context.Context, msg ports.Message) (sharedModel.RefundRead, error) {
	return firstSuccess(ctx, pipeline.StepExtract, c.links, func(link ports.ExtractTxn) (sharedModel.RefundRead, error) {
		return link.ExtractRefund(ctx, msg)
	})
}

type verifyChain struct {
	links []chainLink[ports.Verifier]
}

func (c verifyChain) Verify(
	ctx context.Context,
	msg ports.Message,
	entities ports.ExtractedEntities,
) (ports.VerifyResult, error) {
	return firstSuccess(ctx, pipeline.StepVerify, c.links, func(link ports.Verifier) (ports.VerifyResult, error) {
		return link.Verify(ctx, msg, entities)
	})
}

type predictChain struct {
	links []chainLink[ports.PredictTxn]
}

func (c predictChain) Predict(
	ctx context.Context,
	msg ports.Message,
	entities ports.ExtractedEntities,
) (ports.PredictionResult, error) {
	return firstSuccess(ctx, pipeline.StepPredict, c.links, func(link ports.PredictTxn) (ports.PredictionResult, error) {
		return link.Predict(ctx, msg, entities)
	})
}

// statementChain tries each statement reader in turn. step says which step of
// the statement pipeline it runs, for logs.
type statementChain struct {
	step  pipeline.StepID
	links []chainLink[ports.StatementImport]
}

func (c statementChain) ExtractStatement(
	ctx context.Context,
	pdf []byte,
	passwords []string,
) (sharedModel.StatementExtractResponse, error) {
	return firstSuccess(ctx, c.step, c.links,
		func(link ports.StatementImport) (sharedModel.StatementExtractResponse, error) {
			return link.ExtractStatement(ctx, pdf, passwords)
		})
}
