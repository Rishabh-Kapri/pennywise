package tools

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/stretchr/testify/require"
)

func TestSQLResultDuplicateColumns(t *testing.T) {
	row, err := encodeSQLRow([]byte(`{"name":"Book Store","name":"Books","count":9007199254740993,"name":null,"name_2":["unrelated"]}`))
	require.NoError(t, err)
	require.Equal(t, `{"count":9007199254740993,"name":["Book Store","Books",null],"name_2":["unrelated"]}`, string(row))
}

func TestSQLResultLimits(t *testing.T) {
	for _, tt := range []struct {
		name      string
		rows      int
		value     string
		wantRows  int
		truncated bool
	}{
		{"exact row cap", executeSQLRowCap, "a", executeSQLRowCap, false},
		{"row cap", executeSQLRowCap + 1, "a", executeSQLRowCap, true},
		{"exact single row", 1, strings.Repeat("a", executeSQLRowByteCap-len(`{"v":""}`)), 1, false},
		{"single row", 1, strings.Repeat("a", executeSQLRowByteCap), 0, true},
		{"UTF-8 bytes", 1, strings.Repeat("₹", executeSQLRowByteCap/2), 0, true},
		{"serialized bytes", 1, strings.Repeat("&", executeSQLRowByteCap/2), 0, true},
		{"result bytes", 10, strings.Repeat("a", 16000), 8, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := newSQLResult()
			for range tt.rows {
				require.NoError(t, r.add([]byte(`{"v":"`+tt.value+`"}`)))
				if r.Truncated {
					break
				}
			}
			require.Equal(t, tt.truncated, r.Truncated)
			require.Len(t, r.Rows, tt.wantRows)
			encoded, err := json.Marshal(r)
			require.NoError(t, err)
			require.LessOrEqual(t, len(encoded), executeSQLByteCap)
			require.Contains(t, string(encoded), `"truncated":`)
			checkSQLSummary(t, string(encoded), tt.wantRows, tt.truncated)
		})
	}
	checkSQLSummary(t, `[{"amount":50}]`, 1, false) // replay from before the envelope
}

func checkSQLSummary(t *testing.T, body string, rows int, truncated bool) {
	t.Helper()
	encoded, err := json.Marshal(model.ToolResult{Content: []model.ContentBlock{{Type: "text", Text: body}}})
	require.NoError(t, err)
	got, err := (ExecuteSQLTool{}).Normalize(model.ToolCall{}, encoded)
	require.NoError(t, err)
	var summary struct {
		RowCount  int
		Truncated bool
	}
	require.NoError(t, json.Unmarshal(got.Result, &summary))
	require.Equal(t, rows, summary.RowCount)
	require.Equal(t, truncated, summary.Truncated)
	require.Equal(t, truncated, strings.Contains(got.Summary, "truncated"))
}
