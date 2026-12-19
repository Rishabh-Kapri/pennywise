# Fly private previews

Owner-authored feature PR | `https://pwpriv-<slug>-<hash>-web.fly.dev` | `pwpriv_<slug>_<hash>` |
| Other same-repository feature PR | `https://pwp-<slug>-<hash>-web.fly.dev` | `pwp_<slug>_<hash>` |

Each standard env is three Fly apps (`-web`, `-api`, `-cipher`) in `sin`. Log in with **Try demo**; Google login is off here.

## Private personal demo

Owner-authored, same-repository feature PRs into `dev` or `master` automatically request the private preview on open, reopen and update. The workflow checks out the merge commit with the base. Forks and other authors are skipped. Pushes to dev do not deploy to Fly.

For a manual run, use **Fly private previews → Run workflow** on a trusted feature branch containing this workflow. Leave **reset_db** off to keep edits between deployments. The first run takes a fresh Railway dev snapshot. Select **reset_db** to replace that private copy with a fresh one.

Before the first run, configure a protected GitHub environment named `private-preview` with required reviewers and these environment secrets. Keep the source URL out of repository-wide secrets. Review the **checked-out branch** before approving because the workflow runs its scripts.

- `DEV_DATABASE_URL` — public PostgreSQL URL for Railway dev, preferably read-only with access to the full dump.
- `PREVIEW_SOURCE_EMAIL` — exact Google email of the dev account to use. The clone must match one active user with at least one active budget.
- `PREVIEW_PASSWORD` — a strong, unique single-line password. Spaces and punctuation are supported. Use at least 24 random characters. Generate one with `openssl rand -hex 24`.

The existing Fly token must be available to this job. Open the **Web** URL in the run summary, choose **Try Demo** and enter username `preview` and the preview password in the browser prompt. The landing page is public. The API challenges the demo login directly and issues regular Pennywise tokens after authentication. Each deployment rotates the signing key. Close the browser session to clear cached HTTP credentials on shared devices.

The private apps use the `pwpriv-` prefix and run only web and API. No Google sign-in, Cipher, mail sync, scheduled transaction creation or job processing. Demo restrictions still apply. The copy retains the chosen user's ID, accessible budgets (including shared budgets), roles, selection and related financial data. All Google identities are replaced with one demo identity. API keys, sessions, AI provider credentials, statement passwords, mail connections, push tokens and queued work are excluded. Other members' names may be missing.

**Trust boundary.** The temporary dump and unpublished restore contain other users' data before filtering. This uses the existing Fly staging Postgres cluster and its administrative login. Only use it where all staging operators and deployed code are trusted. A filtered copy still contains sensitive financial records, documents and transaction text.

For local deployment export those three variables, authenticate Fly and use PostgreSQL 18 clients. Run `scripts/staging/deploy.sh feature/roadmap`. Add `RESET_DB=1` only to discard private preview edits. A failed restore, filter or migration leaves the previous database in place. The swap happens before app deployment.

Closing the last PR removes the branch apps and database. For standalone previews run `scripts/staging/destroy.sh feature/roadmap`.

Keep the shared `pennywise-staging-postgres` app and `pennywise-api-cache` Redis service. After a fresh Postgres install, create the NOLOGIN role `pennywise_agent_ro` before restoring. Use `STAGING_PG_APP` and `FLY_ORG` to override Fly defaults. The optional `STAGING_PG_PASSWORD` secret replaces the SSH password lookup.
