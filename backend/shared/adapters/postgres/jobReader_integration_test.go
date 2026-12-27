package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
	"github.com/google/uuid"
)

func TestJobTreesAreScopedToTheBudget(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker := NewPgJobBrokerAdapter(pool)
	store := NewPgJobStoreAdapter(pool)
	mine, other := newSeed(t, pool).budgetID, newSeed(t, pool).budgetID
	scope := job.JobScope{BudgetID: mine, Accounts: []string{"me@gmail.com"}}
	queue := "test-" + time.Now().Format("150405.000000")

	enqueue := func(jobType string, payload string, opts ...job.EnqueueOption) uuid.UUID {
		t.Helper()
		res, err := broker.Enqueue(ctx, jobType, []byte(payload), append(opts, job.WithQueue(queue))...)
		require.NoError(t, err)
		return res.JobID
	}
	under := func(root uuid.UUID, budget *uuid.UUID) []job.EnqueueOption {
		return []job.EnqueueOption{job.WithRootJobID(&root), job.WithParentID(&root), job.WithBudgetID(budget)}
	}

	// A mailbox feeding this budget, stored with different casing.
	mailbox := enqueue(model.JobTypeMailboxChanged, `{"provider":"gmail","account":"ME@gmail.com"}`)
	ownMessage := enqueue(model.JobTypeMessageReceived, `{}`, under(mailbox, &mine)...)
	// The same mailbox also feeds another budget: that job must stay hidden.
	theirMessage := enqueue(model.JobTypeMessageReceived, `{}`, under(mailbox, &other)...)
	// Another budget's own job and an unrelated mailbox.
	theirs := enqueue(model.JobTypeMessageReceived, `{}`, job.WithBudgetID(&other))
	strangerMailbox := enqueue(model.JobTypeMailboxChanged, `{"provider":"gmail","account":"stranger@gmail.com"}`)
	// A detached mailbox: no longer in Accounts, but it led to this budget's job.
	detached := enqueue(model.JobTypeMailboxChanged, `{"provider":"gmail","account":"old@gmail.com"}`)
	enqueue(model.JobTypeMessageReceived, `{}`, under(detached, &mine)...)

	trees, total, err := store.ListTrees(ctx, job.JobTreeFilter{Scope: scope})
	require.NoError(t, err)
	roots := map[uuid.UUID]job.JobTree{}
	for _, tree := range trees {
		roots[tree.Root.ID] = tree
	}
	if total != 2 || len(roots) != 2 {
		t.Fatalf("total = %d, roots = %v", total, roots)
	}
	if _, ok := roots[theirs]; ok {
		t.Fatal("another budget's job is visible")
	}
	if _, ok := roots[strangerMailbox]; ok {
		t.Fatal("an unrelated mailbox is visible")
	}
	if _, ok := roots[detached]; !ok {
		t.Fatal("a detached mailbox with this budget's job is hidden")
	}
	members := roots[mailbox].Jobs
	if len(members) != 2 || members[0].ID != mailbox || members[1].ID != ownMessage {
		t.Fatalf("mailbox tree = %+v", members)
	}
	for _, j := range members {
		if j.ID == theirMessage {
			t.Fatal("another budget's job leaked through the shared root")
		}
	}

	// Fail the message for good: the filter returns the tree around it, and the
	// failure is grouped by its code.
	claimed, err := broker.ClaimJob(ctx, []string{queue}, nil, "worker-1")
	require.NoError(t, err)
	for claimed.ID != ownMessage {
		if claimed, err = broker.ClaimJob(ctx, []string{queue}, nil, "worker-1"); err != nil {
			t.Fatal(err)
		}
	}
	claim := job.Claim{JobID: claimed.ID, WorkerID: "worker-1", Attempt: claimed.Attempt}
	require.NoError(t, broker.MarkDead(ctx, claim, "MESSAGE_CHECK_FAILED: check transaction: boom", "exhausted"))

	for name, filter := range map[string]job.JobTreeFilter{
		"status": {Scope: scope, Status: job.DeadJobStatus},
		"code":   {Scope: scope, ErrorCode: "MESSAGE_CHECK_FAILED"},
		"job id": {Scope: scope, JobID: &ownMessage},
		"type":   {Scope: scope, Type: model.JobTypeMailboxChanged, Status: ""},
	} {
		trees, _, err := store.ListTrees(ctx, filter)
		require.NoErrorf(t, err, "%s", name)
		found := false
		for _, tree := range trees {
			found = found || tree.Root.ID == mailbox
		}
		require.Truef(t, found, "%s: mailbox tree missing from %+v", name, trees)
	}
	if trees, _, err := store.ListTrees(ctx, job.JobTreeFilter{Scope: scope, JobID: &theirs}); err != nil || len(trees) != 0 {
		t.Fatalf("another budget's job ID: %+v, %v", trees, err)
	}

	counts, failures, err := store.Overview(ctx, scope, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	if counts.Failed != 1 || len(failures) != 1 || failures[0].Code != "MESSAGE_CHECK_FAILED" ||
		failures[0].Count != 1 || failures[0].Message != "MESSAGE_CHECK_FAILED: check transaction: boom" {
		t.Fatalf("counts = %+v, failures = %+v", counts, failures)
	}
	otherCounts, otherFailures, err := store.Overview(ctx, job.JobScope{BudgetID: other}, time.Now().Add(-time.Hour))
	require.NoError(t, err)
	if otherCounts.Failed != 0 || len(otherFailures) != 0 {
		t.Fatalf("other budget sees %+v, %+v", otherCounts, otherFailures)
	}
}

func TestJobEventsReadBack(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker := job.NewObservedBroker(NewPgJobBrokerAdapter(pool), NewPgJobLogAdapter(pool))
	store := NewPgJobStoreAdapter(pool)
	queue := "test-" + time.Now().Format("150405.000000")

	res, err := broker.Enqueue(ctx, "test.events", []byte(`{}`), job.WithQueue(queue))
	require.NoError(t, err)
	claimed, err := broker.ClaimJob(ctx, []string{queue}, nil, "worker-1")
	require.NoError(t, err)
	claim := job.Claim{JobID: claimed.ID, WorkerID: "worker-1", Attempt: claimed.Attempt}
	require.NoError(t, broker.MarkCompleted(ctx, claim, []byte(`{}`), 1500*time.Millisecond))

	events, err := store.ListEvents(ctx, res.JobID)
	require.NoError(t, err)
	if len(events) != 3 || events[0].Type != job.EventEnqueued || events[1].Type != job.EventClaimed ||
		events[2].Type != job.EventCompleted {
		t.Fatalf("events = %+v", events)
	}
	if events[2].DurationMs == nil || *events[2].DurationMs != 1500 {
		t.Fatalf("duration = %v", events[2].DurationMs)
	}
}

func TestJobStore_ListTreesHidesEmptySyncs(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker := NewPgJobBrokerAdapter(pool)
	store := NewPgJobStoreAdapter(pool)
	mine, other := newSeed(t, pool).budgetID, newSeed(t, pool).budgetID
	// Its own address: the tests share a database, and another test's mailbox
	// jobs would be in this scope too.
	scope := job.JobScope{BudgetID: mine, Accounts: []string{"empty-syncs@gmail.com"}}
	queue := "test-" + time.Now().Format("150405.000000")

	sync := func(status job.JobStatus) uuid.UUID {
		t.Helper()
		res, err := broker.Enqueue(ctx, model.JobTypeMailboxChanged,
			[]byte(`{"provider":"gmail","account":"empty-syncs@gmail.com"}`), job.WithQueue(queue))
		require.NoError(t, err)
		mustExec(t, pool, `UPDATE jobs SET status = $1 WHERE id = $2`, string(status), res.JobID)
		return res.JobID
	}
	message := func(root uuid.UUID, budget *uuid.UUID) {
		t.Helper()
		if _, err := broker.Enqueue(ctx, model.JobTypeMessageReceived, []byte(`{}`), job.WithQueue(queue),
			job.WithRootJobID(&root), job.WithParentID(&root), job.WithBudgetID(budget)); err != nil {
			t.Fatal(err)
		}
	}

	empty := sync(job.SucceededJobStatus)
	onlyTheirs := sync(job.SucceededJobStatus)
	message(onlyTheirs, &other)
	withEmail := sync(job.SucceededJobStatus)
	message(withEmail, &mine)
	running := sync(job.RunningJobStatus)
	broken := sync(job.DeadJobStatus)

	trees, total, err := store.ListTrees(ctx, job.JobTreeFilter{Scope: scope, HideEmptySyncs: true})
	require.NoError(t, err)
	listed := map[uuid.UUID]bool{}
	for _, tree := range trees {
		listed[tree.Root.ID] = true
	}
	for name, id := range map[string]uuid.UUID{"withEmail": withEmail, "running": running, "broken": broken} {
		if !listed[id] {
			t.Errorf("%s sync is missing", name)
		}
	}
	for name, id := range map[string]uuid.UUID{"empty": empty, "onlyTheirs": onlyTheirs} {
		if listed[id] {
			t.Errorf("%s sync is still listed", name)
		}
	}
	assert.EqualValues(t, 3, total, "total")
}

func TestJobStore_ListTreesHiddenRootTypes(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker := NewPgJobBrokerAdapter(pool)
	store := NewPgJobStoreAdapter(pool)
	mine := newSeed(t, pool).budgetID
	scope := job.JobScope{BudgetID: mine, Accounts: []string{"me@gmail.com"}}
	queue := "test-" + time.Now().Format("150405.000000")

	enqueue := func(jobType string, payload string, opts ...job.EnqueueOption) uuid.UUID {
		t.Helper()
		res, err := broker.Enqueue(ctx, jobType, []byte(payload), append(opts, job.WithQueue(queue))...)
		require.NoError(t, err)
		return res.JobID
	}
	under := func(root uuid.UUID, budget *uuid.UUID) []job.EnqueueOption {
		return []job.EnqueueOption{job.WithRootJobID(&root), job.WithParentID(&root), job.WithBudgetID(budget)}
	}

	root := enqueue(model.JobTypeTransactionLearn, `{}`, job.WithBudgetID(&mine))
	parent := enqueue(model.JobTypeMessageReceived, `{}`, job.WithBudgetID(&mine))
	child := enqueue(model.JobTypeTransactionLearn, `{}`, under(parent, &mine)...)

	trees, _, err := store.ListTrees(ctx, job.JobTreeFilter{
		Scope:           scope,
		HiddenRootTypes: []string{model.JobTypeTransactionLearn},
	})
	require.NoError(t, err)
	var pipeline *job.JobTree
	for i := range trees {
		if trees[i].Root.ID == root {
			t.Fatal("a standalone learn job is still listed")
		}
		if trees[i].Root.ID == parent {
			pipeline = &trees[i]
		}
	}
	if pipeline == nil || len(pipeline.Jobs) != 2 || pipeline.Jobs[1].ID != child {
		t.Fatalf("the learn job inside a pipeline should stay: %+v", pipeline)
	}
}

func TestJobStore_ListChildren(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	broker := NewPgJobBrokerAdapter(pool)
	store := NewPgJobStoreAdapter(pool)
	queue := "test-children-" + time.Now().Format("150405.000000")

	parent, err := broker.Enqueue(ctx, "test.parent", []byte(`{}`), job.WithQueue(queue))
	require.NoError(t, err)
	child, err := broker.Enqueue(ctx, "test.child", []byte(`{}`), job.WithQueue(queue),
		job.WithRootJobID(&parent.JobID), job.WithParentID(&parent.JobID))
	require.NoError(t, err)
	if _, err := broker.Enqueue(ctx, "test.grandchild", []byte(`{}`), job.WithQueue(queue),
		job.WithRootJobID(&parent.JobID), job.WithParentID(&child.JobID)); err != nil {
		t.Fatal(err)
	}
	children, err := store.ListChildren(ctx, parent.JobID, parent.JobID)
	require.NoError(t, err)
	if len(children) != 1 || children[0].ID != child.JobID {
		t.Fatalf("children = %+v", children)
	}
}
