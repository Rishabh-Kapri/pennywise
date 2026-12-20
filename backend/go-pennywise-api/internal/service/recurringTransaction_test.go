package service

import (
	"context"
	"testing"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeRecurringRepo keeps one rule and moves it on like the real MarkRun.
type fakeRecurringRepo struct {
	repository.RecurringTransactionRepository
	rule     model.RecurringTransaction
	stolenAt model.Date // MarkRun at this occurrence finds another run got there first
	marks    []model.Date
}

func (f *fakeRecurringRepo) MarkRun(_ context.Context, rule model.RecurringTransaction, next model.Date) (bool, error) {
	occurrence := rule.NextDate
	if occurrence == f.stolenAt || f.rule.NextDate != occurrence {
		return false, nil
	}
	f.rule.NextDate = next
	f.marks = append(f.marks, occurrence)
	return true, nil
}

// fakeCreatingTxnService records the transactions it is asked to create and
// whether each was inside the caller's database transaction.
type fakeCreatingTxnService struct {
	TransactionService
	dates []model.Date
	inTx  []bool
}

func (f *fakeCreatingTxnService) Create(ctx context.Context, txn model.Transaction) ([]model.Transaction, error) {
	f.dates = append(f.dates, txn.Date)
	f.inTx = append(f.inTx, inTx(ctx))
	return []model.Transaction{txn}, nil
}

func monthlyRule(next model.Date, anchor int) model.RecurringTransaction {
	payee := uuid.New()
	return model.RecurringTransaction{
		ID: uuid.New(), BudgetID: uuid.New(), Name: "Rent", AccountID: uuid.New(), PayeeID: &payee,
		Amount: -1000, Frequency: model.RecurringFrequencyMonthly, IntervalCount: 1,
		NextDate: next, AnchorDay: anchor,
	}
}

// C11 + C10: catching up from the 31st keeps the 31st, and every occurrence
// is created and marked in one database transaction.
func TestRecurringMaterialize_CatchesUpOnTheAnchorDay(t *testing.T) {
	repo := &fakeRecurringRepo{rule: monthlyRule("2027-01-31", 31)}
	txns := &fakeCreatingTxnService{}
	db := &recordingDBTxn{}
	svc := &recurringTransactionService{repo: repo, transactionService: txns, dbTxn: db}

	created, err := svc.materializeRule(context.Background(), repo.rule, "2027-05-31")

	require.NoError(t, err)
	assert.Equal(t, 5, created)
	assert.Equal(t, []model.Date{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30", "2027-05-31"}, txns.dates)
	assert.Equal(t, []bool{true, true, true, true, true}, txns.inTx)
	begun, committed, rolledBack := db.counts()
	assert.Equal(t, [3]int{5, 5, 0}, [3]int{begun, committed, rolledBack})
}

// C10: when another run already moved the rule on, this run's transaction is
// rolled back and it stops, so the occurrence exists once.
func TestRecurringMaterialize_StopsWhenAnotherRunGotThereFirst(t *testing.T) {
	repo := &fakeRecurringRepo{rule: monthlyRule("2027-01-15", 15), stolenAt: "2027-02-15"}
	txns := &fakeCreatingTxnService{}
	db := &recordingDBTxn{}
	svc := &recurringTransactionService{repo: repo, transactionService: txns, dbTxn: db}

	created, err := svc.materializeRule(context.Background(), repo.rule, "2027-04-30")

	require.NoError(t, err)
	assert.Equal(t, 1, created)
	assert.Equal(t, []model.Date{"2027-01-15"}, repo.marks)
	assert.Equal(t, repo.marks, txns.dates, "lost reservation must not invoke Create")
	_, committed, rolledBack := db.counts()
	assert.Equal(t, [2]int{1, 1}, [2]int{committed, rolledBack}, "the second occurrence's transaction was rolled back")
}
