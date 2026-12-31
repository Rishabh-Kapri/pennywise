"""Read-only Actions queries. Uncertain evidence always means running smoke."""
import json
import os
import subprocess


def api(path):
    return json.loads(subprocess.check_output(
        ['gh', 'api', 'repos/' + os.environ['GITHUB_REPOSITORY'] + '/' + path],
        timeout=12, stderr=subprocess.DEVNULL))


def shards(active):
    return list(range(1, max(2, 12 // max(1, active)) + 1))


def active_runs():
    runs = api('actions/workflows/check.yml/runs?per_page=100')['workflow_runs']
    return 1 + sum(r['status'] in ('in_progress', 'queued', 'pending', 'waiting', 'requested')
                   and str(r['id']) != os.environ['GITHUB_RUN_ID'] for r in runs)


def verified(tree, runs, repo):
    for run in runs:
        if (run['conclusion'] != 'success' or
                (run.get('head_repository') or {}).get('full_name') != repo):
            continue
        # Only a completed browser matrix publishes this marker. Never reuse
        # another push's skipped check, a fork's result or a head SHA alone.
        artifacts = api(f"actions/runs/{run['id']}/artifacts")['artifacts']
        if any(a['name'] == f"smoke-tree-{tree}-{run['run_attempt']}" and not a['expired']
               for a in artifacts):
            return run['id']
    return None


def previous_run():
    sha = os.environ['GITHUB_SHA']
    # Only reuse a PR merged into dev. Squash/rebase are safe if the trees match.
    prs = api(f'commits/{sha}/pulls')
    for pr in prs:
        if not pr['merged_at'] or pr['base']['ref'] != 'dev' or pr['merge_commit_sha'] != sha:
            continue
        head = pr['head']['sha']
        runs = api(f'actions/workflows/check.yml/runs?event=pull_request&head_sha={head}')['workflow_runs']
        tree = subprocess.check_output(['git', 'rev-parse', 'HEAD^{tree}'], text=True).strip()
        return verified(tree, runs, os.environ['GITHUB_REPOSITORY'])


if __name__ == '__main__':
    reuse = None
    active = 3
    try:
        if os.environ['GITHUB_EVENT_NAME'] == 'push' and os.environ['GITHUB_REF'] == 'refs/heads/dev':
            reuse = previous_run()
        if not reuse:
            active = active_runs()
    except (subprocess.SubprocessError, OSError, ValueError, KeyError, TypeError):
        print('::warning::Actions metadata unavailable. Running smoke with four shards.')
    matrix = shards(active)
    print(f'Reusing successful smoke run {reuse}' if reuse else f'Running {len(matrix)} browser shards')
    with open(os.environ['GITHUB_OUTPUT'], 'a') as out:
        print(f'reused={reuse or ""}', file=out)
        print(f'shards={json.dumps(matrix)}', file=out)
