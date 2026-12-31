-- +goose Up
-- Workers LISTEN for this instead of asking for jobs every few seconds. A
-- trigger covers every way a job gets queued, and NOTIFY is sent on commit, so
-- the job is always there to claim. The payload is the queue's name.
-- +goose StatementBegin
CREATE FUNCTION notify_job_queued() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_notify('jobs_queued', NEW.queue);
    RETURN NULL;
END $$;
-- +goose StatementEnd

CREATE TRIGGER jobs_notify_queued AFTER INSERT OR UPDATE OF status, run_at, queue ON jobs
    FOR EACH ROW WHEN (NEW.status = 'queued') EXECUTE FUNCTION notify_job_queued();

-- +goose Down
DROP TRIGGER jobs_notify_queued ON jobs;
DROP FUNCTION notify_job_queued();
