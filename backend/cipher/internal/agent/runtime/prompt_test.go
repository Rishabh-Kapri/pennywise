package agent

import (
	"testing"

	"github.com/stretchr/testify/require"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

func TestPromptVersionChangesWithPromptOrTools(t *testing.T) {
	base := PromptVersion(SystemPrompt{Static: "a", Dynamic: "today %s"}, []sharedModel.ToolDefiniton{{Name: "x"}})
	require.Equal(t, base, PromptVersion(SystemPrompt{Static: "a", Dynamic: "today %s", Args: []any{"now"}},
		[]sharedModel.ToolDefiniton{{Name: "x"}}), "the filled-in values don't change the version")
	require.NotEqual(t, base, PromptVersion(SystemPrompt{Static: "b", Dynamic: "today %s"}, []sharedModel.ToolDefiniton{{Name: "x"}}))
	require.NotEqual(t, base, PromptVersion(SystemPrompt{Static: "a", Dynamic: "today %s"}, []sharedModel.ToolDefiniton{{Name: "y"}}))
}
