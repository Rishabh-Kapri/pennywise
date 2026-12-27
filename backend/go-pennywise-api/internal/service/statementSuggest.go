package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// suggestFromPast fills each missing row's payee and category with what the
// budget gave the same line on an earlier statement (a "10% Swiggy CashBack"
// filed under Swiggy and Cashbacks last month). It only suggests: the user
// still picks. A failure is logged and the rows keep their own guesses.
func suggestFromPast(
	ctx context.Context,
	sources repository.TransactionSourceRepository,
	budgetID uuid.UUID,
	rec *model.StatementReconciliation,
	names *ledgerNameIndex,
) {
	if sources == nil {
		return
	}
	var keys []string
	for _, section := range rec.Sections {
		for _, r := range section.Missing {
			if k := model.StatementTextKey(statementRowText(r)); k != "" {
				keys = append(keys, k)
			}
		}
	}
	if len(keys) == 0 {
		return
	}
	past, err := sources.PastStatementChoices(ctx, budgetID, keys)
	if err != nil {
		logger.Logger(ctx).Warn("past statement choices not loaded", "error", err)
		return
	}
	for i := range rec.Sections {
		for j := range rec.Sections[i].Missing {
			r := &rec.Sections[i].Missing[j]
			c, ok := past[model.StatementTextKey(statementRowText(*r))]
			if !ok {
				continue
			}
			r.SuggestedPayeeName = c.PayeeName
			if c.CategoryID != nil {
				if _, pickable := names.pickable[*c.CategoryID]; pickable {
					r.SuggestedCategoryID = c.CategoryID
				}
			}
		}
	}
}
