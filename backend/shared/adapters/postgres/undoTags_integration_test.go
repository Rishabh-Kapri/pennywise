package postgres

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
)

func TestUndoAfterTagDeletion(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	s := newSeed(t, pool)
	a, tags := NewAudit(pool), NewTagRepository(pool)
	trip, keep := uuid.New(), uuid.New()
	const edit = `UPDATE transactions SET version=version+1,updated_at=now(),`

	for _, tt := range []struct {
		name string
		// before and after are the tags around the edit being undone.
		before, after []uuid.UUID
		set           string
		deleteFirst   bool
		then          string
		want          []uuid.UUID
		conflict      error
	}{
		{name: "note edited after the tag was deleted", before: []uuid.UUID{trip}, after: []uuid.UUID{trip}, set: "note='Return'", deleteFirst: true, want: []uuid.UUID{trip}},
		{name: "note edited before the tag was deleted", before: []uuid.UUID{trip}, after: []uuid.UUID{trip}, set: "note='Return'", want: []uuid.UUID{trip}},
		{name: "transaction deleted", before: []uuid.UUID{trip}, after: []uuid.UUID{trip}, set: "deleted=true", deleteFirst: true, want: []uuid.UUID{trip}},
		{name: "the edit added the tag", before: []uuid.UUID{keep}, after: []uuid.UUID{keep, trip}, set: "note='Return'", want: []uuid.UUID{keep}},
		{name: "the edit removed the tag and more", before: []uuid.UUID{trip, keep}, after: []uuid.UUID{}, set: "note='Return'", want: []uuid.UUID{keep}},
		{name: "the edit only removed the tag", before: []uuid.UUID{keep, trip}, after: []uuid.UUID{keep}, set: "note=note", want: []uuid.UUID{keep}, conflict: repository.ErrAuditConflict},
		{name: "the note changed again", before: []uuid.UUID{trip}, after: []uuid.UUID{trip}, set: "note='Return'", then: "note='Later'", want: []uuid.UUID{trip}, conflict: repository.ErrAuditConflict},
		{name: "the category has gone too", before: []uuid.UUID{trip}, after: []uuid.UUID{trip}, set: "note='Return',category_id=NULL", then: "category", want: []uuid.UUID{trip}, conflict: repository.ErrAuditConflict},
		{name: "note edited, then the account closed", before: []uuid.UUID{trip}, after: []uuid.UUID{trip}, set: "note='Return'", deleteFirst: true, then: "account", want: []uuid.UUID{trip}},
		{name: "transaction deleted, then the account closed", before: []uuid.UUID{trip}, after: []uuid.UUID{trip}, set: "deleted=true", deleteFirst: true, then: "account", want: []uuid.UUID{trip}, conflict: repository.ErrUndoClosedAccount},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mustExec(t, pool, `UPDATE categories SET deleted=false WHERE id=$1`, s.categoryID)
			mustExec(t, pool, `UPDATE accounts SET closed=false WHERE id=$1`, s.accountID)
			mustExec(t, pool, `INSERT INTO tags(id,budget_id,name,color,deleted) VALUES($1,$3,'trip','#fff',false),($2,$3,'keep','#fff',false)
 ON CONFLICT(id) DO UPDATE SET deleted=false`, trip, keep, s.budgetID)
			id := uuid.New()
			mustExec(t, pool, `INSERT INTO transactions(id,budget_id,account_id,payee_id,category_id,date,amount,note,tag_ids)
 VALUES($1,$2,$3,$4,$5,'2026-12-01',-275,'Outbound',$6)`, id, s.budgetID, s.accountID, s.payeeID, s.categoryID, tt.before)
			removeTag := func() { require.NoError(t, tags.DeleteById(ctx, s.budgetID, trip)) }
			if tt.deleteFirst {
				removeTag()
			}
			op := model.AuditOperation{ID: uuid.New(), BudgetID: s.budgetID, Kind: "UPDATE_TRANSACTION"}
			require.NoError(t, a.Do(ctx, op, func(ctx context.Context) error {
				return a.auditedTxn.exec(ctx, edit+tt.set+`,tag_ids=$2 WHERE id=$1`, id, tt.after)
			}))
			if !tt.deleteFirst {
				removeTag()
			}
			switch tt.then {
			case "":
			case "account":
				mustExec(t, pool, `UPDATE accounts SET closed=true WHERE id=$1`, s.accountID)
			case "category":
				mustExec(t, pool, `UPDATE categories SET deleted=true WHERE id=$1`, s.categoryID)
			default:
				mustExec(t, pool, edit+tt.then+` WHERE id=$1`, id)
			}

			err := undo(a, s.budgetID, op.ID)
			var note string
			var deleted, tagDeleted bool
			var got []uuid.UUID
			require.NoError(t, pool.QueryRow(ctx, `SELECT note,deleted,tag_ids,(SELECT deleted FROM tags WHERE id=$2) FROM transactions WHERE id=$1`, id, trip).
				Scan(&note, &deleted, &got, &tagDeleted))
			if tt.conflict != nil {
				require.ErrorIs(t, err, tt.conflict)
			} else {
				require.NoError(t, err)
				require.Equal(t, "Outbound", note)
				require.False(t, deleted)
			}
			require.Equal(t, tt.want, got)
			require.True(t, tagDeleted, "the tag stays deleted")
		})
	}
}
