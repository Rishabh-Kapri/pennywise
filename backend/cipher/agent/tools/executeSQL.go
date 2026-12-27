package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	ExecuteSQLToolName = "execute_sql"
	executeSQLRowCap   = 500
	// executeSQLByteCap bounds the serialized result. The row cap alone is not
	// enough: 500 wide rows can be hundreds of KB of JSON, which crowds the
	// context window and makes every later turn more expensive.
	executeSQLByteCap = 128 * 1024
	// executeSQLRowByteCap bounds one row's JSON, cut by Postgres.
	executeSQLRowByteCap = 16 * 1024
)

type ExecuteSQLTool struct {
	pool *pgxpool.Pool
}

type executeSQLArgs struct {
	Query  string `json:"query"`
	Reason string `json:"reason"`
}

func NewExecuteSQLTool(pool *pgxpool.Pool) Tool {
	return ExecuteSQLTool{pool: pool}
}

func (t ExecuteSQLTool) Definition() sharedModel.ToolDefiniton {
	return sharedModel.ToolDefiniton{
		Name:        ExecuteSQLToolName,
		Description: "Fallback for questions no specific tool covers. Prefer get_spending_summary for spending totals grouped by category, payee, or tag; get_top_transactions for individual transactions; and get_budget_info to discover which categories, payees, and tags exist. Reach for this only when none of those can answer the question — for example category balances, account balances, month-over-month comparisons, or loan data. Call get_schema first unless its output is already in this conversation, and follow the query_rules it returns. The query must be a single SELECT or WITH statement scoped by budget_id. Use unique column aliases. Repeated column names hold arrays in SELECT order. If truncated is true, narrow the query or aggregate in SQL before reporting totals.",
		InputSchema: sharedModel.ToolSchema{
			Type: "object",
			Properties: map[string]sharedModel.ToolSchema{
				"query": {
					Type:        "string",
					Description: "A single read-only PostgreSQL SELECT query. Do not use INSERT, UPDATE, DELETE, DROP, ALTER, TRUNCATE, CREATE, or multiple statements.",
				},
				"reason": {
					Type:        "string",
					Description: "Brief explanation of why this query is needed and what user question it answers.",
				},
			},
			Required:             []string{"query", "reason"},
			AdditionalProperties: false,
		},
	}
}

func (t ExecuteSQLTool) Execute(ctx context.Context, call sharedModel.ToolCall) (*sharedModel.ToolResult, error) {
	var args executeSQLArgs
	if err := decodeToolArgs(ExecuteSQLToolName, call.Arguments, &args); err != nil {
		return nil, err
	}

	query, err := validateReadOnlyQuery(args.Query)
	if err != nil {
		return nil, err
	}

	budgetID := utils.MustBudgetID(ctx)
	result := newSQLResult()

	// Ask for one extra row and character to distinguish exact fits from cuts.
	// left bounds the transfer even for a huge value. Check UTF-8 bytes again
	// locally and never send a fragment that bypasses JSON privacy filtering.
	wrapped := fmt.Sprintf(
		"SELECT left(row_to_json(q)::text, %d) FROM (%s\n) q LIMIT %d",
		executeSQLRowByteCap+1, query, executeSQLRowCap+1,
	)
	err = withBudgetScopedTx(ctx, t.pool, budgetID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, wrapped)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			if err := result.add(raw); err != nil {
				return err
			}
			if result.Truncated {
				break
			}
		}
		rows.Close()
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}

	return jsonToolResult(call, call.Name, result)
}

type sqlResult struct {
	Rows      []json.RawMessage `json:"rows"`
	Truncated bool              `json:"truncated"`
	size      int
}

func newSQLResult() sqlResult {
	return sqlResult{Rows: []json.RawMessage{}, size: len(`{"rows":[],"truncated":false}`)}
}

func (r *sqlResult) add(raw []byte) error {
	if len(r.Rows) == executeSQLRowCap || len(raw) > executeSQLRowByteCap {
		r.Truncated = true
		return nil
	}
	row, err := encodeSQLRow(raw)
	if err != nil {
		return err
	}
	next := r.size + len(row)
	if len(r.Rows) != 0 {
		next++ // comma
	}
	if len(row) > executeSQLRowByteCap || next > executeSQLByteCap {
		r.Truncated = true
		return nil
	}
	r.Rows = append(r.Rows, row)
	r.size = next
	return nil
}

// row_to_json preserves duplicate column labels. Decoding directly into a
// map would discard all but the last. Group duplicates in SELECT order under
// the original key so filters for private fields still apply to every value.
func encodeSQLRow(raw []byte) (json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return nil, fmt.Errorf("invalid SQL result row")
	}
	row := make(map[string]any)
	for d.More() {
		label, err := d.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, err
		}
		key := label.(string)
		switch old := row[key].(type) {
		case nil:
			row[key] = value
		case json.RawMessage:
			row[key] = []json.RawMessage{old, value}
		case []json.RawMessage:
			row[key] = append(old, value)
		}
	}
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	return json.Marshal(row)
}

func validateReadOnlyQuery(query string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", errs.New(errs.CodeInternalError, "execute_sql query is empty")
	}

	query = strings.TrimSuffix(query, ";")
	if strings.Contains(query, ";") {
		return "", errs.New(errs.CodeInternalError, "execute_sql accepts only one statement")
	}

	// Structural check only — a fast, obvious rejection with a clear message the
	// model can act on. It is deliberately NOT the security boundary: the old
	// keyword blocklist here was bypassable (UPDATE\r\n, DELETE(, a data-modifying
	// CTE) and produced false positives on any query containing a blocked word in
	// a string literal. Writes are now rejected by the read-only transaction in
	// withBudgetScopedTx, and cross-budget reads by row-level security.
	queryParts := strings.Fields(strings.ToUpper(query))
	if len(queryParts) == 0 || (queryParts[0] != "SELECT" && queryParts[0] != "WITH") {
		return "", errs.New(errs.CodeInvalidArgument, "execute_sql accepts only SELECT or WITH queries")
	}

	return query, nil
}

func (t ExecuteSQLTool) GetNormalizedName(isDone bool) string {
	if isDone {
		return "Queried data"
	}
	return "Querying data..."
}

func (t ExecuteSQLTool) Normalize(
	call sharedModel.ToolCall,
	result json.RawMessage,
) (*sharedModel.ToolResultNormalized, error) {
	var args executeSQLArgs
	if len(call.Arguments) > 0 {
		if err := json.Unmarshal(call.Arguments, &args); err != nil {
			return nil, errs.Wrap(errs.CodeInternalError, "parse execute_sql normalized arguments", err)
		}
	}

	var toolResult sharedModel.ToolResult
	if err := json.Unmarshal(result, &toolResult); err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "parse execute_sql normalized result", err)
	}

	var data sqlResult
	for _, block := range toolResult.Content {
		if block.Type != "text" || strings.TrimSpace(block.Text) == "" {
			continue
		}
		body := strings.TrimSpace(block.Text)
		if strings.HasPrefix(body, "[") {
			// Older stored tool results were just an array, with no cut flag.
			if err := json.Unmarshal([]byte(body), &data.Rows); err != nil {
				return nil, errs.Wrap(errs.CodeInternalError, "parse legacy execute_sql rows", err)
			}
			data.Truncated = len(data.Rows) >= executeSQLRowCap
		} else if err := json.Unmarshal([]byte(body), &data); err != nil {
			return nil, errs.Wrap(errs.CodeInternalError, "parse execute_sql result rows", err)
		}
		break
	}

	rowCount := len(data.Rows)
	summary := fmt.Sprintf("Returned %d rows", rowCount)
	if rowCount == 1 {
		summary = "Returned 1 row"
	}
	if data.Truncated {
		summary += " (truncated)"
	}

	normalized := map[string]any{
		"rowCount": rowCount,
	}
	if args.Reason != "" {
		normalized["reason"] = args.Reason
	}
	if data.Truncated {
		normalized["truncated"] = true
		if rowCount == executeSQLRowCap {
			normalized["rowCap"] = executeSQLRowCap
		}
	}

	normalizedJSON, err := json.Marshal(normalized)
	if err != nil {
		return nil, errs.Wrap(errs.CodeInternalError, "marshal execute_sql normalized result", err)
	}

	return &sharedModel.ToolResultNormalized{
		DisplayName: t.GetNormalizedName(true),
		Summary:     summary,
		Result:      json.RawMessage(normalizedJSON),
	}, nil
}
