package repository

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/google/uuid"
)

// AgentConnectionRepository is agent_connections. A revoked connection is
// ErrNotFound everywhere.
type AgentConnectionRepository interface {
	Create(ctx context.Context, c model.AgentConnection) (*model.AgentConnection, error)
	// List returns userID's connections to the budget, newest first.
	List(ctx context.Context, budgetID, userID uuid.UUID) ([]model.AgentConnection, error)
	// Update sets the name and privacy.
	Update(ctx context.Context, c model.AgentConnection) (*model.AgentConnection, error)
	// Revoke stops one of userID's keys from working.
	Revoke(ctx context.Context, userID, id uuid.UUID) error
	// Use finds the connection a key belongs to and notes that it was used.
	Use(ctx context.Context, keyHash string) (*model.AgentConnection, error)
}

// AgentDataRepository holds the queries only agent tools need.
type AgentDataRepository interface {
	// Names lists everything in the budget that has a name.
	Names(ctx context.Context, budgetID uuid.UUID) ([]model.Named, error)
	// Summarize adds up money, largest group first, or in order by month.
	Summarize(ctx context.Context, budgetID uuid.UUID, q model.MoneySummaryQuery) ([]model.MoneySummaryRow, error)
	// TransactionsByID finds up to two transactions whose id starts with start.
	TransactionsByID(ctx context.Context, budgetID uuid.UUID, start string) ([]uuid.UUID, error)
}
