package postgres

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestDocumentSharing(t *testing.T) {
	ctx := context.Background()
	m := newMoneyBudget(t)
	db, b := m.pool, m.budgetID
	owner := newLoginUser(t, db, "Owner", uuid.NewString()+"@example.com")
	editor := newLoginUser(t, db, "Editor", uuid.NewString()+"@example.com")
	_, err := db.Exec(ctx, "UPDATE budgets SET user_id=$2 WHERE id=$1", b, owner)
	require.NoError(t, err)
	members := NewBudgetMemberRepository(db)
	_, err = members.Add(ctx, b, owner, model.BudgetRoleOwner, nil)
	require.NoError(t, err)
	_, err = members.Add(ctx, b, editor, model.BudgetRoleEditor, &owner)
	require.NoError(t, err)
	docs := NewDocumentSharing(db)
	audit := NewAudit(db)
	who, grants, err := docs.Shared(ctx, b)
	require.NoError(t, err)
	require.Equal(t, owner, who)
	require.Empty(t, grants)
	stmts := NewStatementImportRepository(db)
	for _, u := range []*uuid.UUID{nil, &editor} {
		imp, err := stmts.Create(ctx, model.StatementImport{BudgetID: b, FileName: "original.pdf", FileHash: uuid.NewString(), Status: model.StatementImportProcessing, ImportedBy: u})
		require.NoError(t, err)
		if u == nil {
			u = &owner
		}
		require.Equal(t, u, imp.ImportedBy)
		require.Error(t, stmts.ClaimOriginal(ctx, b, imp.ID, imp.FileHash, editor))
	}
	list, err := stmts.List(ctx, b, 10)
	require.NoError(t, err)
	require.Len(t, list, 2)
	for _, enabled := range []bool{true, false} {
		op := model.AuditOperation{ID: uuid.New(), BudgetID: b, UserID: &editor, Kind: "SET_STATEMENT_SHARING"}
		require.NoError(t, audit.Do(ctx, op, func(ctx context.Context) error { return docs.SetShared(ctx, b, editor, "", enabled) }))
		_, grants, err = docs.Shared(ctx, b)
		require.NoError(t, err)
		require.Equal(t, enabled, grants[editor][""])
		ids := []uuid.UUID{owner}
		if grants[editor][""] {
			ids = append(ids, editor)
		}
		scoped := utils.WithOriginalReaders(ctx, ids)
		visible, err := stmts.List(scoped, b, 10)
		require.NoError(t, err)
		for _, imp := range list {
			if *imp.ImportedBy == editor {
				_, err = stmts.GetByID(scoped, b, imp.ID)
				if enabled {
					require.NoError(t, err)
					require.Len(t, visible, 2)
				} else {
					require.Error(t, err)
					require.Len(t, visible, 1)
				}
			}
		}
		require.False(t, grants[owner][""])
	}
	feed, err := audit.History(ctx, b, nil)
	require.NoError(t, err)
	require.Equal(t, "SET_STATEMENT_SHARING", feed[0].Kind)
	require.Equal(t, &editor, feed[0].UserID)
	mailbox := uuid.NewString() + "@example.com"
	_, err = db.Exec(ctx, `INSERT INTO mail_connections(provider,account,budget_ids,credentials) VALUES('gmail',$1,ARRAY[$2::uuid],'test')`, mailbox, b)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := db.Exec(ctx, "DELETE FROM mail_connections WHERE account=$1", mailbox)
		require.NoError(t, err)
	})
	require.NoError(t, docs.SetShared(ctx, b, owner, mailbox, true))
	_, grants, err = docs.Shared(ctx, b)
	require.NoError(t, err)
	require.True(t, grants[owner][mailbox])
	require.False(t, grants[owner][""])
	msgs := NewInboundMessageRepository(db)
	report := parkedReport(model.InboundMessageKey{BudgetID: b, Source: "email", Provider: "gmail", ExternalID: "alert"})
	report.MailAccount = mailbox
	_, err = msgs.RecordReport(ctx, report)
	require.NoError(t, err)
	for _, allowed := range [][]string{{}, {mailbox}} {
		items, err := msgs.List(ctx, b, model.InboundMessageNeedsReview, 1, allowed)
		require.NoError(t, err)
		require.Len(t, items, len(allowed))
		counts, err := msgs.CountByStatus(ctx, b, allowed)
		require.NoError(t, err)
		require.Equal(t, len(allowed), counts[model.InboundMessageNeedsReview])
	}
	txn := m.create(t, m.txn(m.checking, &m.categories[0], "2026-01-02", -600))
	sources := NewTransactionSourceRepository(db)
	_, err = sources.RecordFromPipeline(ctx, b, txn.ID, model.MessageSource{Kind: "EMAIL", MailAccount: mailbox, Text: "private"})
	require.NoError(t, err)
	found, err := sources.ListByTransaction(ctx, b, txn.ID)
	require.NoError(t, err)
	require.Len(t, found, 1)
	require.Equal(t, mailbox, found[0].MailAccount)
	var raw, amount bool
	require.NoError(t, db.QueryRow(ctx, `SELECT has_column_privilege('pennywise_agent_ro','transactions','raw_bank_text','SELECT'),has_column_privilege('pennywise_agent_ro','transactions','amount','SELECT')`).Scan(&raw, &amount))
	mail := NewMailConnectionRepository(db)
	address := uuid.NewString() + "@example.com"
	editorCtx := utils.WithUserID(ctx, editor)
	conn, err := mail.Upsert(editorCtx, "gmail", address, []byte("sealed"), b)
	require.NoError(t, err)
	require.Equal(t, &editor, conn.ConnectedBy)
	_, err = mail.Upsert(utils.WithUserID(ctx, owner), "gmail", address, []byte("other"), b)
	require.Error(t, err)
	owners, err := docs.MailOwners(ctx, b)
	require.NoError(t, err)
	require.Equal(t, editor, owners[address])
	require.NoError(t, members.UpdateRole(ctx, b, editor, model.BudgetRoleViewer))
	_, err = mail.GetByID(ctx, conn.ID)
	require.Error(t, err)
	_, err = mail.Upsert(editorCtx, "gmail", address, []byte("sealed"), b)
	require.Error(t, err)
	require.False(t, raw)
	require.True(t, amount)
}
