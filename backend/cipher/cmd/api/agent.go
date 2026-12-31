package main

import (
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	longterm "github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/memory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

// agentTools are the chat agent's tools. Registration order is the order tools
// are sent to the provider, and it must stay stable for prompt caching.
//
// Left out on purpose: get_today, since the prompt and every answer have the
// date, and update_working_memory, which asks a small model to edit a JSON
// document. What was saved with it is still in the prompt.
func agentTools(
	budget *tools.BudgetTools, location *time.Location,
	purchases longterm.Service, records repository.ReceiptReadRepository,
) *tools.ToolRegistry {
	registry := tools.NewToolRegistry()
	for _, tool := range tools.ChatTools(budget) {
		registry.RegisterTool(tool)
	}
	registry.RegisterTool(tools.NewFindPurchasesTool(purchases, records, location))
	return registry
}
