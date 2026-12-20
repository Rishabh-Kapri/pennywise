package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

type HouseholdRepository interface {
	Get(context.Context, uuid.UUID, *uuid.UUID) (model.Household, error)
	AddPerson(context.Context, uuid.UUID, string) error
	SetOwners(context.Context, model.AuditOperation, model.Ownership) error
	Attribute(context.Context, uuid.UUID, uuid.UUID, model.Attribution) error
}
