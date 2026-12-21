-- +goose Up
-- Before uploader tracking, personal budgets stored originals without a member ID.
-- Assign only unattributed legacy originals. Never override a known importer.
UPDATE transaction_documents d SET uploaded_by=b.user_id
FROM budgets b WHERE b.id=d.budget_id AND b.user_id IS NOT NULL
 AND d.uploaded_by IS NULL AND d.mime_type='application/pdf' AND NOT d.deleted;

UPDATE statement_imports s SET imported_by=b.user_id
FROM budgets b WHERE b.id=s.budget_id AND b.user_id IS NOT NULL
 AND s.imported_by IS NULL AND NOT s.deleted;

-- +goose Down
-- Ownership cannot be safely distinguished from later uploads after backfill.
SELECT 1;
