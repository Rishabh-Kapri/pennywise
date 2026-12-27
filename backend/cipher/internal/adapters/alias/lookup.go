// Package aliasAdapter is the lookup step: has this budget seen this merchant
// before? It reads no model, so private bank text stays in the process.
//
// Memory answers first. The budget's counterparty aliases, learned before memory
// existed and written no more, are only for merchants it was never told about.
package aliasAdapter

import (
	"context"
	"strings"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/ports"
	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"

	"github.com/google/uuid"
)

// Merchants is the part of memory.Merchants the lookup uses.
type Merchants interface {
	Match(ctx context.Context, budgetID uuid.UUID, key string) (memory.Match, error)
}

type lookup struct {
	merchants Merchants
	aliases   repository.CounterpartyAliasRepository
}

func NewLookup(merchants Merchants, aliases repository.CounterpartyAliasRepository) ports.MemoryLookup {
	return &lookup{merchants: merchants, aliases: aliases}
}

// Lookup implements [ports.MemoryLookup]. A UPI payment is tried by its VPA and
// then by name, because what was learned before VPAs were used is under the name.
func (l *lookup) Lookup(
	ctx context.Context,
	_ ports.Message,
	entities ports.ExtractedEntities,
) (ports.PredictionResult, bool, error) {
	log := logger.Logger(ctx).With("step", "lookup")
	budgetID, err := utils.BudgetIDFromContext(ctx)
	if err != nil {
		return ports.PredictionResult{}, false, err
	}
	keys := memory.Keys(entities)
	for _, key := range keys {
		known, err := l.merchants.Match(ctx, budgetID, key)
		if err != nil {
			return ports.PredictionResult{}, false, errs.Wrap(errs.CodeMessageLookupFailed, "ask memory", err)
		}
		if known.Place != nil {
			log.Info("merchant remembered", "key", key, "payee", known.Place.PayeeName, "category", known.Place.CategoryName)
			return ports.PredictionResult{
				PayeeName: known.Place.PayeeName, CategoryID: &known.CategoryID, CategoryName: known.Place.CategoryName, Confidence: personConfidence,
			}, true, nil
		}
		if known.Known {
			// People changed their mind, disagree, or said it depends: predict
			// decides, with what they chose before.
			log.Info("merchant remembered, but its category isn't settled", "key", key)
			return ports.PredictionResult{}, false, nil
		}
	}
	for _, key := range keys {
		channel, merchant, _ := strings.Cut(key, " | ")
		match, err := l.aliases.FindMatch(ctx, budgetID, channel, merchant)
		if err != nil {
			return ports.PredictionResult{}, false, errs.Wrap(errs.CodeMessageLookupFailed, "find alias", err)
		}
		if match == nil {
			log.Debug("no alias for key", "key", key)
			continue
		}
		if model.IsUncategorized(match.CategoryName) {
			// It knows the payee but not where the money goes, so predict.
			log.Debug("alias has no real category", "key", key)
			continue
		}
		log.Info("alias matched", "key", key, "payee", match.PayeeName, "category", match.CategoryName, "source", match.Source)
		return ports.PredictionResult{
			PayeeName:    match.PayeeName,
			CategoryID:   &match.CategoryID,
			CategoryName: match.CategoryName,
			Confidence:   aliasConfidence(match.Source),
		}, true, nil
	}
	return ports.PredictionResult{}, false, nil
}

// Learned aliases come only from confident predictions, but a person's choice
// is still worth more.
const (
	personConfidence       = 1.0
	learnedAliasConfidence = 0.8
)

func aliasConfidence(source string) float64 {
	if source == model.AliasSourceManual {
		return personConfidence
	}
	return learnedAliasConfidence
}
