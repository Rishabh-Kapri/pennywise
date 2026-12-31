package pipeline

import (
	"context"
	"maps"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

type receiptModelKey struct{}

// WithReceiptModel carries the model the owner picked to read one receipt with.
// Nil leaves ctx as it is.
func WithReceiptModel(ctx context.Context, pick *model.ReceiptModel) context.Context {
	if pick == nil {
		return ctx
	}
	return context.WithValue(ctx, receiptModelKey{}, *pick)
}

// ReceiptModelFrom returns the pick carried in ctx, if any.
func ReceiptModelFrom(ctx context.Context) (model.ReceiptModel, bool) {
	pick, ok := ctx.Value(receiptModelKey{}).(model.ReceiptModel)
	return pick, ok
}

// PickReceiptModel finds the picked model among the owner's usable ones. It
// never stands another in for it: the owner agreed to this one. With
// IgnorePrivacy the copy it returns may read receipts whatever its settings
// say; the saved settings, and every other task, stay as they are.
func PickReceiptModel(models []model.UserLLMModel, pick model.ReceiptModel) (model.UserLLMModel, error) {
	m, ok := findModel(models, pick.ID)
	if !ok || m.Kind != model.LLMModelChat {
		return m, errs.New(errs.CodeInvalidArgument, "That model was turned off or removed. Choose another one.")
	}
	if pick.IgnorePrivacy {
		m.Privacy = maps.Clone(m.Privacy)
		if m.Privacy == nil {
			m.Privacy = model.LLMPrivacy{}
		}
		m.Privacy[model.LLMPrivacyReceipts] = model.LLMPrivacyRule{Mode: model.LLMPrivacyExact}
	}
	if m.PrivacyRule(model.LLMPrivacyReceipts).Mode == model.LLMPrivacyOff {
		return m, errs.New(errs.CodeInvalidArgument, "Your privacy settings keep receipts from %s.", m.Slug)
	}
	return m, nil
}
