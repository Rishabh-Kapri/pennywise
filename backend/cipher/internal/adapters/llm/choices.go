package llmAdapter

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/categorymatch"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// PastChoices is where predict reads what people chose for the same merchant.
type PastChoices interface {
	Past(ctx context.Context, budgetID uuid.UUID, e ports.ExtractedEntities) ([]sharedModel.MemoryPast, error)
}

// merchantChoices are where payments to this merchant went, newest first. Predict
// sees a merchant with any only when no single answer settles it.
type merchantChoices []merchantChoice

type merchantChoice struct {
	sharedModel.MemoryPast
	shown string // the category as the prompt lists it
}

func (a *adapter) loadChoices(
	ctx context.Context, budgetID uuid.UUID, categories []sharedModel.CategorySimplified, e ports.ExtractedEntities,
) merchantChoices {
	if a.cfg.Merchants == nil {
		return nil
	}
	past, err := a.cfg.Merchants.Past(ctx, budgetID, e)
	if err != nil {
		// They only sharpen the guess; predict goes on without them.
		logger.Logger(ctx).Warn("past choices not loaded", "error", err)
		return nil
	}
	names := categorymatch.PromptNames(categories)
	var out merchantChoices
	for _, p := range past {
		if shown, offered := names[p.CategoryName]; offered {
			out = append(out, merchantChoice{p, shown})
		}
	}
	return out
}

// prompt is the choices as the model reads them, or "" when there are none.
// Exceptions are left out: told that one was meant for that time only, a small
// model still counted it.
func (c merchantChoices) prompt() string {
	c = slices.DeleteFunc(slices.Clone(c), func(p merchantChoice) bool { return p.Applies == sharedModel.MemoryOnce })
	if len(c) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nPAST CHOICES\nWhere the user put earlier payments to this same merchant, newest first:\n")
	for i, p := range c {
		fmt.Fprintf(&b, "%d. %s", i+1, p.Date.Format("2 Jan 2006"))
		if p.Amount != 0 {
			fmt.Fprintf(&b, ", amount %.2f", math.Abs(p.Amount))
		}
		fmt.Fprintf(&b, ": category %q", p.shown)
		b.WriteString("\n")
	}
	b.WriteString("They don't always agree. Set suggestedTag to the one of these categories that fits this payment best, " +
		"going by what the message says, the amounts and the later choices. Pick another category only when the message " +
		"clearly says what was bought and none of these fits it.\n")
	return b.String()
}

// apply gives the prediction the payee those payments had. The user approves a
// guess about a merchant that isn't settled, however sure the model is.
func (c merchantChoices) apply(result ports.PredictionResult) ports.PredictionResult {
	if len(c) == 0 {
		return result
	}
	result.PayeeName = c[0].PayeeName
	for _, p := range c {
		if p.CategoryName == result.CategoryName {
			result.PayeeName = p.PayeeName
			break
		}
	}
	result.Confidence = min(result.Confidence, historyMaxConfidence)
	return result
}
