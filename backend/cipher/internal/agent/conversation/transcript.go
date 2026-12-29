package conversation

import (
	"fmt"
	"strings"
	"time"

	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/llm"
	"github.com/Rishabh-Kapri/pennywise/backend/cipher/internal/agent/tools"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

// observerTimeLayout is the timestamp rendered next to each transcript entry and
// the format the observer is told to copy back.
const (
	observerDateLayout = "2006-01-02"
	observerTimeLayout = "15:04"
)

// formatMessagesForObserver is the transcript the observer reads, or "" when
// the messages have nothing to observe.
func formatMessagesForObserver(messages []sharedModel.AgentMessage, now time.Time, loc *time.Location) string {
	var b strings.Builder
	for _, msg := range messages {
		at := messageTime(msg, now, loc)
		if msg.ToolResult != nil {
			appendToolResultForObserver(&b, msg.ToolResult, msg.Sequence, at)
		} else if text := llm.JoinText(msg.Content, "\n\n"); text != "" {
			appendObserverSection(&b, roleLabel(msg.Role), text, msg.Sequence, at)
		}
	}
	if b.Len() == 0 {
		return ""
	}

	header := fmt.Sprintf("## New Message History To Observe\n\n"+
		"System/developer messages are intentionally omitted. "+
		"Tool call arguments and internal IDs are intentionally omitted. "+
		"Tool results are included only as evidence for conversation continuity.\n\n"+
		"Each entry is prefixed with the real timestamp it occurred at, in %s. "+
		"Copy those into the date and time fields; do not infer them.\n\n",
		loc.String())
	return strings.TrimSpace(header + b.String())
}

func appendToolResultForObserver(
	b *strings.Builder,
	result *sharedModel.ToolResult,
	sequence int,
	at time.Time,
) {
	if result.Name == "get_schema" { // a tool of older chats, as is execute_sql
		return
	}

	text := llm.JoinText(result.Content, "\n\n")
	if text == "" {
		return
	}

	title := "Tool Result"
	switch result.Name {
	case tools.UpdateWorkingMemoryToolName:
		title = "Working Memory Update Result"
	case "find", "execute_sql":
		title = "Finance Lookup Result"
	}
	if result.IsError {
		title += " Error"
	}

	appendObserverSection(b, title, text, sequence, at)
}

func appendObserverSection(b *strings.Builder, title string, text string, sequence int, at time.Time) {
	fmt.Fprintf(b, "%d. [%s %s] %s:\n%s\n\n",
		sequence, at.Format(observerDateLayout), at.Format(observerTimeLayout), title, text)
}

func roleLabel(role sharedModel.Role) string {
	switch role {
	case sharedModel.RoleUser:
		return "User"
	case sharedModel.RoleAssistant:
		return "Assistant"
	case sharedModel.RoleTool:
		return "Tool Result"
	default:
		return string(role)
	}
}

// messageTime is when a message happened, in the agent's timezone. Replayed
// messages carry their stored CreatedAt; messages produced during the current
// run have none, and "now" is correct for those since the observer runs
// immediately after the run completes.
func messageTime(msg sharedModel.AgentMessage, now time.Time, loc *time.Location) time.Time {
	if msg.CreatedAt.IsZero() {
		return now.In(loc)
	}
	return msg.CreatedAt.In(loc)
}
