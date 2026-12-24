package tools

import (
	"context"
	"encoding/json"

	sharedModel "github.com/Rishabh-Kapri/pennywise/backend/shared/model"
)

const GetSchemaToolName = "get_schema"

type GetSchemaTool struct{}

type getSchemaArgs struct {
	Tables []string `json:"tables"`
}

type tableSchema struct {
	Columns []string `json:"columns"`
	Notes   []string `json:"notes,omitempty"`
}

type schemaResult struct {
	DomainContext []string               `json:"domain_context"`
	Tables        map[string]tableSchema `json:"tables"`
	QueryRules    []string               `json:"query_rules"`
	ExampleQuery  string                 `json:"example_query"`
}

func NewGetSchemaTool() Tool {
	return GetSchemaTool{}
}

func (t GetSchemaTool) Definition() sharedModel.ToolDefiniton {
	return sharedModel.ToolDefiniton{
		Name:        GetSchemaToolName,
		Description: "Return Pennywise database schema and SQL rules for read-only transaction, account, category, payee, and category balance queries. Call this before execute_sql unless the schema was already returned in the current conversation.",
		InputSchema: sharedModel.ToolSchema{
			Type: "object",
			Properties: map[string]sharedModel.ToolSchema{
				"tables": {
					Type:        "array",
					Description: "Optional list of tables to return. Supported values: transactions, transaction_lines, accounts, categories, category_groups, payees, tags, monthly_budgets, category_goals, category_balances_by_month. Omit to return all supported schemas.",
					Items: &sharedModel.ToolSchema{
						Type: "string",
					},
				},
			},
			Required:             []string{},
			AdditionalProperties: false,
		},
	}
}

func (t GetSchemaTool) Execute(ctx context.Context, call sharedModel.ToolCall) (*sharedModel.ToolResult, error) {
	requested := map[string]bool{}
	if len(call.Arguments) > 0 {
		var args getSchemaArgs
		if err := decodeToolArgs(GetSchemaToolName, call.Arguments, &args); err != nil {
			return nil, err
		}
		for _, table := range args.Tables {
			requested[table] = true
		}
	}

	tables := make(map[string]tableSchema)
	for name, schema := range allTables {
		if len(requested) == 0 || requested[name] {
			tables[name] = schema
		}
	}

	return jsonToolResult(call, GetSchemaToolName, schemaResult{
		DomainContext: domainContext,
		Tables:        tables,
		QueryRules:    queryRules,
		ExampleQuery:  exampleQuery,
	})
}

// domainContext, queryRules and exampleQuery were declared on schemaResult but
// never populated, so execute_sql's instruction to "follow get_schema query
// rules" pointed at nothing.
var domainContext = []string{
	"Pennywise is zero-based budgeting software, similar to YNAB.",
	"Income is assigned to an inflow category first (categories.is_system = true), then budgeted out to individual categories.",
	"A transaction with a non-null transfer_account_id is a movement between the user's own accounts, not spending or income.",
}

var queryRules = []string{
	"Always filter deleted = FALSE on transactions, categories, payees, accounts and tags.",
	"A transaction with status = 'REJECTED' isn't real money: leave it out of every total with status <> 'REJECTED'.",
	"A payment can be split over several categories. Read transaction_lines instead of transactions whenever a query groups, filters or joins by category; count payments there with COUNT(DISTINCT id).",
	"Always scope budget-owned tables by budget_id using the budget id from application context.",
	"amount is negative for spending and positive for income. For spend totals use COALESCE(-SUM(amount), 0) WHERE amount < 0.",
	"Exclude transfers from spending and income figures with transfer_account_id IS NULL.",
	"date is TEXT in YYYY-MM-DD form; compare as text for ranges, or cast with date::date for date arithmetic.",
	"category_balances_by_month.month is YYYY-MM, not YYYY-MM-DD. Filter as month = '2026-05'; for ordering or arithmetic use TO_DATE(month, 'YYYY-MM').",
	"available_balance is the category's running balance to the end of that month. Use it directly; never recalculate it.",
	"Tags are a UUID[] column on transactions (tag_ids), not a join table. For one tag use tg.id = ANY(t.tag_ids); for any-of use t.tag_ids && ARRAY['<id>']::uuid[].",
	"Exclude the inflow category from spending breakdowns with COALESCE(c.is_system, FALSE) = FALSE.",
}

const exampleQuery = `-- Spending by category for one month, transfers and inflow excluded:
SELECT COALESCE(c.name, 'Uncategorized') AS category, COALESCE(-SUM(t.amount), 0) AS total
FROM transaction_lines t
LEFT JOIN categories c ON c.id = t.category_id AND c.budget_id = t.budget_id
WHERE t.budget_id = '<budget id>'
  AND t.deleted = FALSE
  AND t.status <> 'REJECTED'
  AND t.date >= '2026-05-01' AND t.date <= '2026-05-31'
  AND t.amount < 0
  AND t.transfer_account_id IS NULL
  AND COALESCE(c.is_system, FALSE) = FALSE
GROUP BY 1
ORDER BY total DESC;

-- Transactions carrying a given tag:
SELECT t.date, t.amount FROM transactions t
JOIN tags tg ON tg.id = ANY(t.tag_ids) AND tg.budget_id = t.budget_id AND tg.deleted = FALSE
WHERE t.budget_id = '<budget id>' AND t.deleted = FALSE AND tg.name = 'Holiday';`

var allTables = map[string]tableSchema{
	"accounts": {
		Columns: []string{
			"id UUID PRIMARY KEY",
			"name TEXT NOT NULL",
			"budget_id UUID NOT NULL REFERENCES budgets(id)",
			"type TEXT NOT NULL",
			"suffix TEXT",
			"closed BOOLEAN DEFAULT false",
			"deleted BOOLEAN DEFAULT false",
		},
	},
	"transactions": {
		Columns: []string{
			"id UUID PRIMARY KEY",
			"budget_id UUID NOT NULL REFERENCES budgets(id)",
			"date TEXT NOT NULL",
			"payee_id UUID REFERENCES payees(id)",
			"category_id UUID REFERENCES categories(id) -- only the largest one when category_parts is set",
			"category_parts JSONB -- [{categoryId, amount}] when the payment is split, else NULL; read transaction_lines instead",
			"account_id UUID NOT NULL REFERENCES accounts(id)",
			"amount NUMERIC(12, 2) NOT NULL",
			"note TEXT",
			"status TEXT NOT NULL",
			"transfer_account_id UUID REFERENCES accounts(id)",
			"tag_ids UUID[]",
			"deleted BOOLEAN DEFAULT false",
		},
		Notes: []string{
			"amount: negative = spending, positive = income. For spend totals: COALESCE(-SUM(amount),0) WHERE amount < 0.",
			"date is TEXT YYYY-MM-DD, cast with date::date for comparisons.",
			"transfer_account_id IS NOT NULL means a transfer between the user's own accounts; exclude from spending and income.",
			"tag_ids is an array of tags.id, not a foreign key to a join table.",
			"Always filter deleted = FALSE.",
		},
	},
	"transaction_lines": {
		Columns: []string{
			"id UUID -- transactions.id, repeated for each part of a split payment",
			"budget_id UUID", "date TEXT", "payee_id UUID", "category_id UUID", "account_id UUID",
			"amount NUMERIC(12, 2) -- this category's share",
			"note TEXT", "status TEXT", "transfer_account_id UUID", "tag_ids UUID[]", "deleted BOOLEAN",
			"split BOOLEAN -- true when the payment covers several categories",
		},
		Notes: []string{
			"View over transactions with one row per category of each payment. Its amounts add up to the same totals as transactions.",
			"Use it for anything by category. For single payments, such as the largest purchase, use transactions.",
			"Filter it exactly like transactions: deleted = FALSE, status <> 'REJECTED', transfer_account_id IS NULL.",
		},
	},
	"categories": {
		Columns: []string{
			"id UUID PRIMARY KEY",
			"name TEXT NOT NULL",
			"budget_id UUID NOT NULL REFERENCES budgets(id)",
			"category_group_id UUID REFERENCES category_groups(id)",
			"note TEXT",
			"description TEXT NOT NULL DEFAULT '' -- what belongs in the category",
			"hidden BOOLEAN DEFAULT false",
			"is_system BOOLEAN DEFAULT false",
			"deleted BOOLEAN DEFAULT false",
		},
		Notes: []string{
			"is_system = true marks the inflow / ready-to-assign category. Exclude it from spending breakdowns; include it when asked about money available to assign.",
			"hidden = true means the user archived the category; it may still have historical activity.",
		},
	},
	"category_groups": {
		Columns: []string{
			"id UUID PRIMARY KEY",
			"name TEXT NOT NULL",
			"budget_id UUID NOT NULL REFERENCES budgets(id)",
			"hidden BOOLEAN DEFAULT false",
			"deleted BOOLEAN DEFAULT false",
		},
	},
	"payees": {
		Columns: []string{
			"id UUID PRIMARY KEY",
			"name TEXT NOT NULL",
			"budget_id UUID NOT NULL REFERENCES budgets(id)",
			"transfer_account_id UUID REFERENCES accounts(id)",
			"deleted BOOLEAN DEFAULT false",
		},
		Notes: []string{
			"A payee with a non-null transfer_account_id represents the other side of an account transfer, not a merchant.",
		},
	},
	"tags": {
		Columns: []string{
			"id UUID PRIMARY KEY",
			"name TEXT NOT NULL",
			"budget_id UUID NOT NULL REFERENCES budgets(id)",
			"color TEXT NOT NULL",
			"deleted BOOLEAN DEFAULT false",
		},
		Notes: []string{
			"Join through the transactions.tag_ids array: tg.id = ANY(t.tag_ids).",
			"A transaction may carry several tags, so per-tag totals can sum to more than total spending.",
		},
	},
	"monthly_budgets": {
		Columns: []string{
			"id UUID PRIMARY KEY",
			"month TEXT NOT NULL",
			"budget_id UUID NOT NULL REFERENCES budgets(id)",
			"category_id UUID NOT NULL REFERENCES categories(id)",
			"budgeted NUMERIC(12, 2) NOT NULL",
		},
		Notes: []string{
			"month is YYYY-MM. At most one row per category and month.",
			"A row exists only for months where an amount was assigned to the category.",
			"Prefer category_balances_by_month, which joins this to actual activity.",
		},
	},
	"category_goals": {
		Columns: []string{
			"id UUID PRIMARY KEY",
			"budget_id UUID NOT NULL REFERENCES budgets(id)",
			"category_id UUID NOT NULL UNIQUE REFERENCES categories(id)",
			"type TEXT NOT NULL -- NEED | TB | TBD | MF | DEBT",
			"target NUMERIC(12, 2) NOT NULL",
			"cadence TEXT -- NEED only: none | weekly | monthly | yearly",
			"cadence_frequency INTEGER -- every N months/years",
			"day SMALLINT -- weekday (0 = Sunday) for weekly, else day of month; NULL = last day",
			"needs_whole_amount BOOLEAN NOT NULL -- NEED: true refills up to target, false sets aside another",
			"target_month TEXT -- YYYY-MM",
			"creation_month TEXT NOT NULL -- YYYY-MM",
			"snoozed_month TEXT -- YYYY-MM",
		},
		Notes: []string{
			"A category's savings/spending target (YNAB goal); at most one per category, and most categories have none.",
			"NEED = needed for spending on a cadence; TB = savings balance; TBD = savings balance by target_month; MF = assign target every month; DEBT = monthly debt payment.",
			"target_month is the deadline for TBD and the first due month for once/yearly/every-N NEED targets.",
			"Only the definition is stored. Whether a month is funded is derived: compare target with budgeted (MF, DEBT, set-aside NEED) or available_balance (TB, refill NEED) in category_balances_by_month.",
			"Ignore a target for months before creation_month and for its snoozed_month.",
		},
	},
	"category_balances_by_month": {
		Columns: []string{
			"category_id UUID",
			"category_name TEXT",
			"budget_id UUID",
			"hidden BOOLEAN",
			"is_system BOOLEAN",
			"month TEXT NOT NULL",
			"available_balance NUMERIC(12, 2)",
			"budgeted NUMERIC(12, 2)",
			"monthly_activity NUMERIC(12, 2)",
		},
		Notes: []string{
			"View over monthly_budgets and transactions. One row per category for every month from its first budget or activity until the budget's last month (at least the current one).",
			"month is YYYY-MM (not YYYY-MM-DD). Filter: month = '2026-05'.",
			"Use available_balance directly; do not recalculate it. It is never NULL.",
			"monthly_activity is signed like transactions.amount: negative for spending. It counts live, non-rejected transactions on budget accounts (checking, savings, creditCard), categorized transfers included; tracking accounts don't count.",
			"The inflow category's row (is_system = true) is Ready to Assign: its monthly_activity is income plus uncategorized money on budget accounts, its budgeted is minus everything assigned that month, and its available_balance is Ready to Assign at the end of that month.",
			"For any month, available_balance summed over all of a budget's rows equals the total of its budget accounts.",
			"For month comparisons use TO_DATE(month,'YYYY-MM').",
		},
	},
}

func (t GetSchemaTool) GetNormalizedName(isDone bool) string {
	return ""
}

func (t GetSchemaTool) Normalize(
	call sharedModel.ToolCall,
	result json.RawMessage,
) (*sharedModel.ToolResultNormalized, error) {
	// this tool will not return any result, won't be shown in the ui
	return nil, nil
}
