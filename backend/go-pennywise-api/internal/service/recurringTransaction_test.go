package service

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/repository"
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
	dates []model.Date
	inTx  []bool
}

func (f *fakeCreatingTxnService) ValidateBooking(context.Context, model.Transaction) error {
	return nil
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
	svc := &RecurringTransactionService{repo: repo, transactions: txns, dbTxn: db}

	created, err := svc.materializeRule(context.Background(), repo.rule, "2027-05-31")

	require.NoError(t, err)
	assert.Equal(t, 5, created)
	assert.Equal(t, []model.Date{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30", "2027-05-31"}, txns.dates)
	assert.Equal(t, []bool{true, true, true, true, true}, txns.inTx)
	assert.Equal(t, txCounts{begun: 5, committed: 5}, db.counts())
}

// C10: when another run already moved the rule on, this run's transaction is
// rolled back and it stops, so the occurrence exists once.
func TestRecurringMaterialize_StopsWhenAnotherRunGotThereFirst(t *testing.T) {
	repo := &fakeRecurringRepo{rule: monthlyRule("2027-01-15", 15), stolenAt: "2027-02-15"}
	txns := &fakeCreatingTxnService{}
	db := &recordingDBTxn{}
	svc := &RecurringTransactionService{repo: repo, transactions: txns, dbTxn: db}

	created, err := svc.materializeRule(context.Background(), repo.rule, "2027-04-30")

	require.NoError(t, err)
	assert.Equal(t, 1, created)
	assert.Equal(t, []model.Date{"2027-01-15"}, repo.marks)
	assert.Equal(t, repo.marks, txns.dates, "lost reservation must not invoke Create")
	assert.Equal(t, txCounts{begun: 2, committed: 1, rolledBack: 1}, db.counts(), "the second occurrence's transaction was rolled back")
}

// editedRules is one stored rule that can be updated.
type editedRules struct {
	repository.RecurringTransactionRepository
	rule model.RecurringTransaction
}

func (f *editedRules) GetById(context.Context, uuid.UUID, uuid.UUID) (*model.RecurringTransaction, error) {
	rule := f.rule
	return &rule, nil
}

func (f *editedRules) Update(_ context.Context, _, _ uuid.UUID, rule model.RecurringTransaction) error {
	f.rule = rule
	return nil
}

// A rule that has run past its end date can change as long as its dates don't.
func TestRecurringUpdate_FinishedRuleKeepsItsDates(t *testing.T) {
	ctx := newTxnFixture().ctx
	rule := func(next, end model.Date) model.RecurringTransaction {
		r := monthlyRule(next, 5)
		r.EndDate = &end
		return r
	}
	finished := rule("2026-11-05", "2026-10-05")
	for _, tc := range []struct {
		name        string
		stored, new model.RecurringTransaction
		ok          bool
	}{
		{"same dates", finished, rule("2026-11-05", "2026-10-05"), true},
		{"extended", finished, rule("2026-11-05", "2026-12-05"), true},
		{"another end, still past", finished, rule("2026-11-05", "2026-10-20"), false},
		{"another next date, still past", finished, rule("2026-11-06", "2026-10-05"), false},
		{"ended before its next date", rule("2026-11-05", "2026-12-05"), rule("2026-11-05", "2026-10-05"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &editedRules{rule: tc.stored}
			svc := &RecurringTransactionService{repo: repo, transactions: &fakeCreatingTxnService{}}
			tc.new.Paused = true

			_, err := svc.Update(ctx, uuid.New(), tc.new)

			if tc.ok {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, model.ErrEndBeforeNext)
			}
			assert.Equal(t, tc.ok, repo.rule.Paused)
		})
	}
	_, err := (&RecurringTransactionService{repo: &editedRules{rule: finished}, transactions: &fakeCreatingTxnService{}}).Create(ctx, finished)
	require.ErrorIs(t, err, model.ErrEndBeforeNext, "a new rule can't start finished")
}
