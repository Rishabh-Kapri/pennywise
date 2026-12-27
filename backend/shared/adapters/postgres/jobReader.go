package postgres

import (
	"context"
	stderrors "errors"
	"maps"
	"slices"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	errs "github.com/Rishabh-Kapri/pennywise/backend/shared/errors"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/model"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/ports/job"
)

// jobReader reads jobs, their history and their totals.
type jobReader struct {
	BaseRepository
}

// GetJobByID implements [job.JobStore].
func (s *jobReader) GetJobByID(ctx context.Context, id uuid.UUID) (*job.Job, error) {
	j, err := queryOne(ctx, s, byName[job.Job],
		`SELECT `+jobColumns+` FROM jobs WHERE id = $1 AND deleted_at IS NULL`, id)
	if stderrors.Is(err, pgx.ErrNoRows) {
		return nil, errs.Wrap(errs.CodeJobNotFound, "job not found", err, errs.WithDetail("job_id", id))
	}
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "get job", err, errs.WithDetail("job_id", id))
	}
	if err := s.attachUsage(ctx, []*job.Job{j}); err != nil {
		return nil, err
	}
	return j, nil
}

// attachUsage fills Usage on the jobs that recorded an agent run, totalled
// live from llm_usage so a running job shows what it has spent so far.
func (s *jobReader) attachUsage(ctx context.Context, jobs []*job.Job) error {
	byRun := map[uuid.UUID][]*job.Job{}
	for _, j := range jobs {
		if j.AgentRunID != nil {
			byRun[*j.AgentRunID] = append(byRun[*j.AgentRunID], j)
		}
	}
	if len(byRun) == 0 {
		return nil
	}
	type runUsage struct {
		AgentRunID uuid.UUID
		job.ModelUsage
	}
	usages, err := queryAll(ctx, s, byName[runUsage], `
		SELECT agent_run_id, count(*) AS calls, sum(input_tokens) AS input_tokens,
			sum(output_tokens) AS output_tokens, sum(cost_micros) AS cost_micros,
			COALESCE((array_agg(model ORDER BY (status = 'ok') DESC, created_at DESC, id DESC))[1], '') AS model,
            bool_or(provider <> 'ollama' OR model LIKE '%cloud') AS cloud,
            count(*) FILTER (WHERE status <> 'ok') AS failed
		FROM llm_usage
		WHERE agent_run_id = ANY($1)
		GROUP BY agent_run_id`, slices.Collect(maps.Keys(byRun)))
	if err != nil {
		return errs.Wrap(errs.CodeJobLookupFailed, "load job usage", err)
	}
	for _, usage := range usages {
		for _, j := range byRun[usage.AgentRunID] {
			own := usage.ModelUsage
			j.Usage = &own
		}
	}
	return nil
}

// ListByRoot implements [job.JobStore]: the root job and every job it
// spawned, oldest first.
func (s *jobReader) ListByRoot(ctx context.Context, rootID uuid.UUID) ([]job.Job, error) {
	jobs, err := queryAll(ctx, s, byName[job.Job], `
		SELECT `+jobColumns+` FROM jobs
		WHERE (id = $1 OR root_job_id = $1) AND deleted_at IS NULL
		ORDER BY created_at`, rootID)
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "list jobs by root", err,
			errs.WithDetail("root_job_id", rootID))
	}
	ptrs := make([]*job.Job, len(jobs))
	for i := range jobs {
		ptrs[i] = &jobs[i]
	}
	if err := s.attachUsage(ctx, ptrs); err != nil {
		return nil, err
	}
	return jobs, nil
}

// ListChildren implements [job.JobStore]. Usage isn't attached.
func (s *jobReader) ListChildren(ctx context.Context, rootID, parentID uuid.UUID) ([]job.Job, error) {
	jobs, err := queryList(ctx, s, byName[job.Job], `
		SELECT `+jobColumns+` FROM jobs
		WHERE root_job_id = $1 AND parent_id = $2 AND deleted_at IS NULL
		ORDER BY created_at`, rootID, parentID)
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "list child jobs", err,
			errs.WithDetail("parent_id", parentID))
	}
	return jobs, nil
}

// inScope is the condition for a job the scope may see directly: the budget's
// own, or the system job of one of its mailboxes.
func inScope(alias string, scope job.JobScope) sq.Sqlizer {
	return sq.Expr(
		alias+`.budget_id = ? OR (`+alias+`.budget_id IS NULL AND `+alias+`.type = ? AND lower(`+alias+`.payload->>'account') = ANY(?))`,
		scope.BudgetID, model.JobTypeMailboxChanged, scope.Accounts,
	)
}

// ListTrees implements [job.JobStore].
func (s *jobReader) ListTrees(ctx context.Context, f job.JobTreeFilter) ([]job.JobTree, int, error) {
	if f.Scope.Accounts == nil {
		f.Scope.Accounts = []string{}
	}
	direct, directArgs, err := inScope("jobs", f.Scope).ToSql()
	if err != nil {
		return nil, 0, errs.Wrap(errs.CodeJobLookupFailed, "build job scope", err)
	}
	where := sq.And{
		sq.Expr("jobs.deleted_at IS NULL AND jobs.root_job_id IS NULL"),
		// A system job is also visible through a job of this budget under it,
		// which keeps old jobs reachable after a mailbox is detached.
		sq.Expr(`(`+direct+` OR (jobs.budget_id IS NULL AND EXISTS (
			SELECT 1 FROM jobs c
			WHERE c.root_job_id = jobs.id AND c.budget_id = ? AND c.deleted_at IS NULL)))`,
			append(directArgs, f.Scope.BudgetID)...),
	}

	match := sq.And{
		sq.Expr("(m.id = jobs.id OR m.root_job_id = jobs.id)"),
		sq.Expr("m.deleted_at IS NULL"),
		sq.Expr("(m.budget_id = ? OR m.budget_id IS NULL)", f.Scope.BudgetID),
	}
	filtering := false
	add := func(cond sq.Sqlizer) {
		match, filtering = append(match, cond), true
	}
	if f.Status != "" {
		add(sq.Expr("m.status = ?::job_status", string(f.Status)))
	}
	if f.Retrying {
		add(sq.Expr("m.status = 'queued' AND m.attempt > 0"))
	}
	if f.Type != "" {
		add(sq.Eq{"m.type": f.Type})
	}
	if f.Queue != "" {
		add(sq.Eq{"m.queue": f.Queue})
	}
	if f.JobID != nil {
		add(sq.Eq{"m.id": *f.JobID})
	}
	if f.ErrorCode != "" {
		add(sq.Expr(
			"split_part(m.last_error, ': ', 1) = ? AND (m.status = 'dead' OR (m.status = 'queued' AND m.attempt > 0))",
			f.ErrorCode,
		))
	}
	if filtering {
		cond, args, err := match.ToSql()
		if err != nil {
			return nil, 0, errs.Wrap(errs.CodeJobLookupFailed, "build job filter", err)
		}
		where = append(where, sq.Expr("EXISTS (SELECT 1 FROM jobs m WHERE "+cond+")", args...))
	}
	if f.Since != nil {
		where = append(where, sq.Expr("jobs.created_at >= ?", *f.Since))
	}
	if len(f.HiddenRootTypes) > 0 {
		where = append(where, sq.NotEq{"jobs.type": f.HiddenRootTypes})
	}
	if f.HideEmptySyncs {
		// A sync that broke or is still running stays. Children are matched the
		// way the tree's members are, so a sync that only found another budget's
		// email counts as empty here.
		where = append(where, sq.Expr(`NOT (
			jobs.type IN (?, ?) AND jobs.status IN ('succeeded', 'cancelled') AND NOT EXISTS (
				SELECT 1 FROM jobs c
				WHERE c.root_job_id = jobs.id AND c.deleted_at IS NULL
					AND (c.budget_id = ? OR c.budget_id IS NULL)))`,
			model.JobTypeMailboxChanged, model.JobTypeMailboxBackfill, f.Scope.BudgetID))
	}

	query := sq.StatementBuilder.PlaceholderFormat(sq.Dollar).
		Select(jobColumns, "count(*) OVER () AS total").
		From("jobs").
		Where(where).
		OrderBy("created_at DESC")
	if f.Limit > 0 {
		query = query.Limit(uint64(f.Limit))
	}
	if f.Offset > 0 {
		query = query.Offset(uint64(f.Offset))
	}
	sqlStr, args, err := query.ToSql()
	if err != nil {
		return nil, 0, errs.Wrap(errs.CodeJobLookupFailed, "build job tree query", err)
	}
	type rootJob struct {
		job.Job
		Total int
	}
	roots, err := queryAll(ctx, s, byName[rootJob], sqlStr, args...)
	if err != nil {
		return nil, 0, errs.Wrap(errs.CodeJobLookupFailed, "list job trees", err)
	}
	if len(roots) == 0 {
		return nil, 0, nil
	}
	trees := make([]job.JobTree, len(roots))
	ids := make([]uuid.UUID, len(roots))
	index := make(map[uuid.UUID]int, len(roots))
	for i, root := range roots {
		trees[i].Root = root.Job
		ids[i] = root.ID
		index[root.ID] = i
	}

	members, err := queryAll(ctx, s, byName[job.Job], `
		SELECT `+jobColumns+` FROM jobs
		WHERE (id = ANY($1) OR root_job_id = ANY($1))
			AND (budget_id = $2 OR budget_id IS NULL)
			AND deleted_at IS NULL
		ORDER BY created_at`, ids, f.Scope.BudgetID)
	if err != nil {
		return nil, 0, errs.Wrap(errs.CodeJobLookupFailed, "list job tree members", err)
	}
	for _, j := range members {
		rootID := j.ID
		if j.RootJobID != nil {
			rootID = *j.RootJobID
		}
		if i, ok := index[rootID]; ok {
			trees[i].Jobs = append(trees[i].Jobs, j)
		}
	}
	var all []*job.Job
	for i := range trees {
		for k := range trees[i].Jobs {
			all = append(all, &trees[i].Jobs[k])
		}
	}
	if err := s.attachUsage(ctx, all); err != nil {
		return nil, 0, err
	}
	return trees, roots[0].Total, nil
}

// Overview implements [job.JobStore].
func (s *jobReader) Overview(
	ctx context.Context,
	scope job.JobScope,
	since time.Time,
) (job.JobCounts, []job.JobFailure, error) {
	if scope.Accounts == nil {
		scope.Accounts = []string{}
	}
	counts, err := queryOne(ctx, s, byName[job.JobCounts], `
		SELECT
			count(*) FILTER (WHERE status = 'running') AS running,
			count(*) FILTER (WHERE status = 'queued' AND attempt = 0) AS queued,
			count(*) FILTER (WHERE status = 'queued' AND attempt > 0) AS retrying,
			count(*) FILTER (WHERE status = 'dead') AS failed,
			count(*) FILTER (WHERE status = 'succeeded' AND completed_at >= $3) AS done
		FROM jobs j
		WHERE deleted_at IS NULL AND (
			j.budget_id = $1 OR (j.budget_id IS NULL AND j.type = $4 AND lower(j.payload->>'account') = ANY($2)))`,
		scope.BudgetID, scope.Accounts, since, model.JobTypeMailboxChanged,
	)
	if err != nil {
		return job.JobCounts{}, nil, errs.Wrap(errs.CodeJobLookupFailed, "count jobs", err)
	}

	failures, err := queryAll(ctx, s, byName[job.JobFailure], `
		SELECT
			split_part(last_error, ': ', 1) AS code,
			(array_agg(last_error ORDER BY updated_at DESC))[1] AS message,
			count(*) AS count,
			max(updated_at) AS last_seen
		FROM jobs j
		WHERE deleted_at IS NULL
			AND last_error IS NOT NULL
			AND (status = 'dead' OR (status = 'queued' AND attempt > 0))
			AND (j.budget_id = $1 OR (j.budget_id IS NULL AND j.type = $3 AND lower(j.payload->>'account') = ANY($2)))
		GROUP BY code
		ORDER BY count(*) DESC, max(updated_at) DESC
		LIMIT 10`,
		scope.BudgetID, scope.Accounts, model.JobTypeMailboxChanged,
	)
	if err != nil {
		return *counts, nil, errs.Wrap(errs.CodeJobLookupFailed, "group job failures", err)
	}
	return *counts, failures, nil
}

// ListEvents implements [job.JobStore].
func (s *jobReader) ListEvents(ctx context.Context, jobID uuid.UUID) ([]job.JobEvent, error) {
	events, err := queryAll(ctx, s, byName[job.JobEvent], `
		SELECT id, job_id, type, status, attempt, actor, COALESCE(error, '') AS error,
			COALESCE(reason, '') AS reason, duration_ms, next_run_at, created_at
		FROM job_events
		WHERE job_id = $1
		ORDER BY created_at, id`, jobID)
	if err != nil {
		return nil, errs.Wrap(errs.CodeJobLookupFailed, "list job events", err, errs.WithDetail("job_id", jobID))
	}
	return events, nil
}
