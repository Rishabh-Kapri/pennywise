package main

import (
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	longterm "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// agentTools are the chat agent's tools. Registration order is the order tools
// are sent to the provider, and it must stay stable for prompt caching.
func agentTools(
	budget *tools.BudgetTools, location *time.Location, memory repository.AgentMemoryRepository,
	purchases longterm.Service, records repository.ReceiptReadRepository,
) *tools.ToolRegistry {
	registry := tools.NewToolRegistry()
	registry.RegisterTool(tools.NewGetTodayTool(location))
	for _, tool := range tools.ChatTools(budget) {
		registry.RegisterTool(tool)
	}
	registry.RegisterTool(tools.NewFindPurchasesTool(purchases, records, location))
	registry.RegisterTool(tools.NewUpdateWorkingMemoryTool(memory))

	return registry
}
