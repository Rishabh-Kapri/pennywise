package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBoundToolJSON(t *testing.T) {
	small, size, cut := boundToolJSON([]byte(`{"rows":[1,2]}`))
	require.JSONEq(t, `{"rows":[1,2]}`, string(small))
	require.Equal(t, 14, size)
	require.False(t, cut)

	invalid, _, cut := boundToolJSON([]byte(`{"from": "2026-`))
	require.False(t, cut)
	require.Equal(t, `"{\"from\": \"2026-"`, string(invalid), "malformed arguments are kept as a string")

	nul, _, _ := boundToolJSON([]byte(`{"text":"a\u0000b"}`))
	require.NotContains(t, string(nul), `\u0000`, "jsonb refuses NUL")

	big := `{"rows":"` + strings.Repeat("é", toolPayloadLimit) + `"}`
	stored, size, cut := boundToolJSON([]byte(big))
	require.True(t, cut)
	require.Equal(t, len(big), size)
	require.LessOrEqual(t, len(stored), toolPayloadLimit)
	require.True(t, json.Valid(stored))
	preview, ok := TruncatedPreview(stored)
	require.True(t, ok)
	require.True(t, strings.HasPrefix(big, preview))
}
