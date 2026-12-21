package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestLegacyOriginals(t *testing.T) {
	url := os.Getenv(testDatabaseURLEnv)
	if url == "" {
		t.Skip("needs disposable PostgreSQL")
	}
	db, drop, err := createMigratedDatabase(url, "00053")
	require.NoError(t, err)
	defer drop()
	ctx := context.Background()
	s := newSeed(t, db)
	owner := newLoginUser(t, db, "Owner", uuid.NewString()+"@example.org")
	partner := newLoginUser(t, db, "Partner", uuid.NewString()+"@example.org")
	_, err = db.Exec(ctx, "UPDATE budgets SET user_id=$1 WHERE id=$2", owner, s.budgetID)
	require.NoError(t, err)
	var txn uuid.UUID
	require.NoError(t, db.QueryRow(ctx, "INSERT INTO transactions(budget_id,account_id,date,amount) VALUES($1,$2,'2026-01-01',10) RETURNING id", s.budgetID, s.accountID).Scan(&txn))
	_, err = db.Exec(ctx, `INSERT INTO transaction_documents(budget_id,transaction_id,file_name,mime_type,size_bytes,storage_path,uploaded_by)
 SELECT $1,$2,name,'application/pdf',10,name,member FROM (VALUES ('old.pdf',NULL::uuid),('partner.pdf',$3::uuid)) v(name,member)`, s.budgetID, txn, partner)
	require.NoError(t, err)
	_, err = db.Exec(ctx, `INSERT INTO statement_imports(budget_id,file_name,file_hash,status,imported_by)
 VALUES ($1,'old.pdf','old',$2,NULL),($1,'partner.pdf','partner',$2,$3)`, s.budgetID, model.StatementImportProcessing, partner)
	require.NoError(t, err)
	require.NoError(t, applyMigrations(ctx, db, "00053", "00054"))
	for id, name := range map[uuid.UUID]string{owner: "old.pdf", partner: "partner.pdf"} {
		scoped := utils.WithOriginalReaders(ctx, []uuid.UUID{id})
		files, err := NewTransactionDocumentRepository(db).Search(scoped, s.budgetID, model.DocumentFilter{})
		require.NoError(t, err)
		require.Len(t, files.Data, 1)
		require.Equal(t, name, files.Data[0].FileName)
		imports, err := NewStatementImportRepository(db).List(scoped, s.budgetID, 10)
		require.NoError(t, err)
		require.Len(t, imports, 1)
		require.Equal(t, name, imports[0].FileName)
	}
}
