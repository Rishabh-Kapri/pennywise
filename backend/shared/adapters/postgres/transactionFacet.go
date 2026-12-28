package postgres

import (
	"context"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
)

func (r *transactionReader) GetFacets(
	ctx context.Context,
	budgetId uuid.UUID,
	filter *model.TransactionFilter,
) (model.TransactionFacets, error) {
	base := model.TransactionFilter{}
	if filter != nil {
		base = *filter
	}
	withoutPayees, withoutAccounts, withoutCategories, withoutTags := base, base, base, base
	withoutPayees.PayeeIDs = nil
	withoutAccounts.AccountIDs = nil
	withoutCategories.CategoryIDs = nil
	withoutTags.TagIDs = nil

	var facets model.TransactionFacets
	for _, f := range []struct {
		out          *[]model.TransactionFacet
		filter       model.TransactionFilter
		from, column string
	}{
		{&facets.Payees, withoutPayees, "transactions", "transactions.payee_id"},
		{&facets.Accounts, withoutAccounts, "transactions", "transactions.account_id"},
		// A split payment counts once under each of its categories.
		{&facets.Categories, withoutCategories, `transactions CROSS JOIN LATERAL (SELECT transactions.category_id WHERE transactions.category_parts IS NULL
			UNION ALL SELECT (p->>'categoryId')::uuid FROM jsonb_array_elements(transactions.category_parts) p) AS part(category_id)`, "part.category_id"},
		// A transaction with two tags counts once under each.
		{&facets.Tags, withoutTags, "transactions CROSS JOIN LATERAL unnest(transactions.tag_ids) AS tag(id)", "tag.id"},
	} {
		found, err := r.facet(ctx, budgetId, f.filter, f.from, f.column)
		if err != nil {
			return model.TransactionFacets{}, err
		}
		*f.out = found
	}
	return facets, nil
}

// facet counts the live transactions matching filter per value of column,
// most used first. Rows where the column is NULL are left out.
func (r *transactionReader) facet(
	ctx context.Context,
	budgetId uuid.UUID,
	filter model.TransactionFilter,
	from string,
	column string,
) ([]model.TransactionFacet, error) {
	query := sq.StatementBuilder.PlaceholderFormat(sq.Dollar).
		Select(column+" AS id", "COUNT(*) AS count").
		From(from).
		Where(sq.Eq{"transactions.budget_id": budgetId}).
		Where(sq.Eq{"transactions.deleted": false}).
		Where(sq.NotEq{column: nil})
	sql, args, err := applyTransactionFilters(query, &filter).
		GroupBy(column).
		OrderBy("COUNT(*) DESC", column).
		ToSql()
	if err != nil {
		return nil, err
	}
	return queryList(ctx, r, byName[model.TransactionFacet], sql, args...)
}
