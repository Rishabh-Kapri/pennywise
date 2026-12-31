package postgres

import (
	"context"
	"fmt"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type agentDataRepo struct{ BaseRepository }

func NewAgentDataRepository(pool *pgxpool.Pool) repository.AgentDataRepository {
	return &agentDataRepo{BaseRepository: NewBaseRepository(pool)}
}

func (r *agentDataRepo) Names(ctx context.Context, budgetID uuid.UUID) ([]model.Named, error) {
	rows, err := r.Executor(ctx).Query(ctx, `
 SELECT 'account',id,name,NULL::uuid,type,coalesce(bank,''),closed,false,deleted,'' FROM accounts WHERE budget_id=$1
 UNION ALL SELECT 'category_group',id,name,NULL,'','',hidden,is_system,deleted,'' FROM category_groups WHERE budget_id=$1
 UNION ALL SELECT 'category',id,name,category_group_id,'','',hidden,is_system,deleted,coalesce(description,'') FROM categories WHERE budget_id=$1
 UNION ALL SELECT 'payee',id,name,transfer_account_id,'','',false,false,deleted,'' FROM payees WHERE budget_id=$1
 UNION ALL SELECT 'tag',id,name,NULL,'','',false,false,deleted,'' FROM tags WHERE budget_id=$1
 ORDER BY 1,3,2`, budgetID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Named
	for rows.Next() {
		var n model.Named
		if err := rows.Scan(&n.Kind, &n.ID, &n.Name, &n.ParentID, &n.Type, &n.Bank, &n.Hidden, &n.System, &n.Deleted, &n.Description); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

var moneyGroupings = map[model.MoneyGrouping]string{
	"":                         "NULL::uuid,''",
	model.GroupByCategory:      "c.id,''",
	model.GroupByCategoryGroup: "c.category_group_id,''",
	model.GroupByPayee:         "t.payee_id,''",
	model.GroupByAccount:       "t.account_id,''",
	model.GroupByTag:           "tag.id,''",
	model.GroupByMonth:         "NULL::uuid,left(t.date,7)",
	model.GroupByCategoryMonth: "c.id,left(t.date,7)",
}

// Summarize uses the rules of GetCashFlowSpendingRows and
// GetCashFlowIncomeRows, so its totals are the ones the cash flow report shows.
func (r *agentDataRepo) Summarize(ctx context.Context, budgetID uuid.UUID, q model.MoneySummaryQuery) ([]model.MoneySummaryRow, error) {
	group, ok := moneyGroupings[q.GroupBy]
	if !ok {
		return nil, fmt.Errorf("unknown grouping %q", q.GroupBy)
	}
	amount, only := `-SUM(t.amount)`, `(c.id IS NULL OR (NOT c.is_system
	  AND c.id IS DISTINCT FROM (b.metadata->>'inflowCategoryId')::uuid
	  AND (b.metadata->>'ccGroupId' IS NULL OR c.category_group_id IS DISTINCT FROM (b.metadata->>'ccGroupId')::uuid)))`
	if q.Flow == model.MoneyIncome {
		amount, only = `SUM(t.amount)`, `t.category_id=(b.metadata->>'inflowCategoryId')::uuid
	  AND t.payee_id IS DISTINCT FROM (b.metadata->>'startingBalPayeeId')::uuid`
	}
	tags := ""
	if q.GroupBy == model.GroupByTag {
		tags = `LEFT JOIN LATERAL unnest(t.tag_ids) AS tag(id) ON TRUE`
	}
	usual := `NULL::uuid`
	if q.GroupBy == model.GroupByPayee {
		usual = `mode() WITHIN GROUP (ORDER BY c.id)`
	}
	query := `SELECT ` + group + `,(` + amount + `)::float8,COUNT(DISTINCT t.id),` + usual + `
	 FROM transaction_lines t
	 JOIN budgets b ON b.id=t.budget_id
	 JOIN accounts a ON a.id=t.account_id AND a.budget_id=t.budget_id AND NOT a.deleted
	 LEFT JOIN categories c ON c.id=t.category_id AND c.budget_id=t.budget_id ` + tags + `
	 WHERE t.budget_id=@budget AND NOT t.deleted AND t.status<>'REJECTED' AND t.date>=@start AND t.date<=@end
      AND (COALESCE(cardinality(@tags::uuid[]), 0) = 0 OR t.tag_ids && @tags)
      AND (COALESCE(cardinality(@payees::uuid[]), 0) = 0 OR t.payee_id = ANY(@payees))` + inAccounts + inCategories + `
      AND a.type IN ` + budgetAccountTypes + ` AND t.transfer_account_id IS NULL AND ` + only
	args := pgx.NamedArgs{"budget": budgetID, "start": q.StartDate, "end": q.EndDate,
		"accounts": q.AccountIDs, "categories": q.CategoryIDs, "payees": q.PayeeIDs, "tags": q.TagIDs}
	rows, err := r.Executor(ctx).Query(ctx, query+` GROUP BY 1,2 ORDER BY 2,3 DESC,1`, args)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.MoneySummaryRow{}
	for rows.Next() {
		var row model.MoneySummaryRow
		if err := rows.Scan(&row.ID, &row.Month, &row.Amount, &row.Count, &row.CategoryID); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (r *agentDataRepo) TransactionsByID(ctx context.Context, budgetID uuid.UUID, start string) ([]uuid.UUID, error) {
	return queryAll(ctx, r, pgx.RowTo[uuid.UUID], `SELECT id FROM transactions
 WHERE budget_id=$1 AND NOT deleted AND starts_with(id::text,$2) ORDER BY id LIMIT 2`, budgetID, start)
}
