-- Run only on a new, unpublished restore. Preserve the user's ID, budget
-- memberships, roles and selection so normal demo restrictions still apply.
\getenv source_email PREVIEW_SOURCE_EMAIL
BEGIN;
CREATE TEMP TABLE target ON COMMIT DROP AS
SELECT DISTINCT u.id
FROM auth_users u
JOIN auth_providers p ON p.auth_user_id = u.id
JOIN google_provider_users g ON (g.id,g.oauth_client_type) = (p.provider_id,p.oauth_client_type)
WHERE lower(g.email) = lower(trim(:'source_email'))
  AND NOT u.deleted AND NOT p.deleted AND NOT g.deleted;

DO $$
BEGIN
    IF current_database() !~ '^pwpriv_.*_load$' THEN
        RAISE EXCEPTION 'expected an unpublished private preview';
    END IF;
    IF (SELECT count(*) FROM target) <> 1 THEN
        RAISE EXCEPTION 'expected exactly one active source user';
    END IF;
    IF NOT EXISTS (SELECT FROM budget_members m JOIN target t ON t.id=m.user_id
                   JOIN budgets b ON b.id=m.budget_id WHERE NOT b.deleted) THEN
        RAISE EXCEPTION 'no active budgets for source user';
    END IF;
END $$;

-- Loans keep their accounts from being deleted with the budget.
SELECT to_regclass('public.loan_splits') IS NOT NULL AS has_splits \gset
\if :has_splits
DELETE FROM loan_splits s WHERE NOT EXISTS (
    SELECT FROM budget_members m JOIN target t ON t.id=m.user_id WHERE m.budget_id=s.budget_id
);
\endif
DELETE FROM loan_metadata l USING accounts a WHERE a.id=l.account_id AND NOT EXISTS (
    SELECT FROM budget_members m JOIN target t ON t.id=m.user_id WHERE m.budget_id=a.budget_id
);
DELETE FROM budgets b WHERE NOT EXISTS (
    SELECT FROM budget_members m JOIN target t ON t.id=m.user_id WHERE m.budget_id=b.id
);
-- The blob store uses paths instead of foreign keys.
DELETE FROM document_blobs d WHERE NOT EXISTS (
    SELECT FROM transaction_documents WHERE storage_path=d.key
) AND NOT EXISTS (
    SELECT FROM statement_imports WHERE file_path=d.key
);
DELETE FROM google_provider_users;
DELETE FROM auth_providers;
UPDATE auth_users SET refresh_token_hash=NULL, token_version=token_version+1;
INSERT INTO auth_providers (auth_user_id,provider_type,provider_id,oauth_client_type,verified_at)
SELECT id,'google','pennywise-demo-user','web',now() FROM target;
INSERT INTO google_provider_users (id,oauth_client_type,name,picture,email)
VALUES ('pennywise-demo-user','web','Demo User','','demo@pennywise.local');
COMMIT;
