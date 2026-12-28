package main

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/config"
	longterm "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	sharedFactory "github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// openAgentDB is the read-only pool for the agent's query tools, and whether
// execute_sql may use it. The built-in query tools bind the budget as a
// parameter, so they are safe on any pool. execute_sql runs SQL the model
// wrote, so it is registered only on a pool whose role row-level security
// actually confines (tools.CheckAgentRole): without AGENT_DB_URL, or with a
// role that fails the check, the agent has no free-form SQL at all rather than
// SQL that can read every budget.
func openAgentDB(ctx context.Context, cfg config.Config, database *sharedFactory.Database) (*pgxpool.Pool, bool) {
	if cfg.AgentReadOnlyDatabaseURL == "" {
		logger.Logger(ctx).Warn(
			"AGENT_DB_URL is not set: execute_sql is disabled; the agent keeps its budget-scoped query tools",
		)
		return database.Pool, false
	}
	pool, err := sharedFactory.OpenSQLPool(
		ctx,
		sharedFactory.Config{Driver: cfg.DatabaseDriver, URL: cfg.AgentReadOnlyDatabaseURL},
	)
	if err != nil {
		logger.Fatal("error connecting to agent read-only database", "error", err)
	}
	var appRole string
	if err := database.Pool.QueryRow(ctx, "SELECT current_user").Scan(&appRole); err != nil {
		logger.Fatal("error reading the application role", "error", err)
	}
	if err := tools.CheckAgentRole(ctx, pool, appRole); err != nil {
		logger.Logger(ctx).Error("AGENT_DB_URL role can't confine agent SQL: execute_sql is disabled", "error", err)
		return pool, false
	}
	return pool, true
}

// agentTools are the chat agent's tools. Registration order is the order tools
// are sent to the provider, and it must stay stable for prompt caching.
// Specific tools come before execute_sql so the model sees the purpose-built
// options first.
func agentTools(
	db *pgxpool.Pool, sqlAllowed bool, location *time.Location, memory repository.AgentMemoryRepository,
	purchases longterm.Service,
) *tools.ToolRegistry {
	registry := tools.NewToolRegistry()
	registry.RegisterTool(tools.NewGetTodayTool(location))
	registry.RegisterTool(tools.NewGetBudgetInfoTool(db))
	registry.RegisterTool(tools.NewGetSpendingSummaryTool(db))
	registry.RegisterTool(tools.NewGetTopTransactionsTool(db))
	registry.RegisterTool(tools.NewFindPurchasesTool(purchases, location))
	registry.RegisterTool(tools.NewGetSchemaTool())
	if sqlAllowed {
		registry.RegisterTool(tools.NewExecuteSQLTool(db))
	}
	registry.RegisterTool(tools.NewUpdateWorkingMemoryTool(memory))

	return registry
}
