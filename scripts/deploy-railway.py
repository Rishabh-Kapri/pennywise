"""Queue once, then track the returned Railway deployment ID, never the log stream."""
import json
import os
import subprocess
import sys
import time
from uuid import UUID


ACTIVE = {'WAITING', 'INITIALIZING', 'QUEUED', 'BUILDING', 'DEPLOYING', 'NEEDS_APPROVAL'}


def scope():
    return ['--project', os.environ['RAILWAY_PROJECT_ID'],
            '--environment', os.environ['RAILWAY_DEV_ENVIRONMENT_ID'],
            '--service', os.environ['RAILWAY_SERVICE_ID']]


def deployments(timeout=20):
    result = subprocess.run(['railway', 'deployment', 'list', '--json', '--limit', '100', *scope()],
                            check=True, capture_output=True, text=True, timeout=timeout)
    return json.loads(result.stdout)


def ensure_idle():
    # A cancelled GitHub runner can leave its remote build running.
    deadline = time.monotonic() + 180
    while True:
        busy = [d for d in deployments() if d['status'] in ACTIVE]
        if not busy:
            return
        if time.monotonic() >= deadline:
            raise SystemExit(f"Deployment {busy[0]['id']} is still active. Check Railway before retrying.")
        print(f"Waiting for previous deployment {busy[0]['id']} to finish", flush=True)
        time.sleep(10)


def upload():
    message = subprocess.check_output(['git', 'log', '-1', '--format=%s'], text=True).strip()
    for attempt in range(3):
        result = subprocess.run(['railway', 'up', os.environ['RUNNER_TEMP'] + '/railway-source',
                                 '--path-as-root', '--no-gitignore', '--detach', '--json',
                                 *scope(), '--message', message],
                                capture_output=True, text=True, timeout=120)
        # A lost acknowledgement must not enqueue a second deployment.
        for line in reversed(result.stdout.splitlines()):
            try:
                data = json.loads(line)
            except ValueError:
                continue
            if isinstance(data, dict) and data.get('deploymentId'):
                return str(UUID(data['deploymentId']))
        output = result.stdout + result.stderr
        if (not result.returncode or attempt == 2 or
                not all(x in output for x in ('Uploading...', 'error sending request for url',
                                               'operation timed out'))):
            raise SystemExit(f'Railway upload returned no deployment ID (exit {result.returncode}). Check Railway before retrying.')
        print('Upload timed out. Retrying in 10 seconds.', flush=True)
        time.sleep(10)


def outcome(deployments, target):
    current = next((d for d in deployments if d['id'] == target), None)
    if not current:
        return 'NOT_VISIBLE', None
    status = current['status']
    if status in ('REMOVED', 'SKIPPED', 'REMOVING'):
        newer = next((d for d in deployments if d['status'] == 'SUCCESS' and
                      d['createdAt'] > current['createdAt']), None)
        if newer:
            return 'SUPERSEDED', newer['id']
    return status, None


def diagnostics(target):
    # Raw build/runtime logs may contain secrets. Emit only fixed failure categories.
    signatures = ('out of memory', 'healthcheck failed', 'no space left on device',
                  'failed to build', 'exit code', 'panic:', 'permission denied')
    for source in ('--build', '--deployment'):
        try:
            logs = subprocess.check_output(
                ['railway', 'logs', target, source, '--lines', '100', *scope()],
                timeout=10, stderr=subprocess.DEVNULL, text=True, errors='replace').lower()
        except subprocess.SubprocessError:
            continue
        for signature in signatures:
            if signature in logs:
                print(f'::warning::Railway {source[2:]} log contains: {signature}')


def wait(target):
    deadline = time.monotonic() + 600
    last = None
    while time.monotonic() < deadline:
        try:
            remaining = max(1, min(20, deadline - time.monotonic()))
            status, replacement = outcome(deployments(remaining), target)
        except (subprocess.SubprocessError, ValueError, KeyError, TypeError):
            status, replacement = 'LOOKUP_ERROR', None
        if status != last:
            print(f'Deployment {target}: {status}', flush=True)
            last = status
        if status == 'SUCCESS':
            return
        if replacement:
            print(f'::notice::Deployment {target} superseded by successful deployment {replacement}.')
            return
        if status == 'NEEDS_APPROVAL' or status not in ACTIVE | {'LOOKUP_ERROR', 'NOT_VISIBLE'}:
            break
        time.sleep(max(0, min(10, deadline - time.monotonic())))
    diagnostics(target)
    print(f"::error::Deployment {target} did not succeed (last status: {last}). "
          f"See https://railway.com/project/{os.environ['RAILWAY_PROJECT_ID']}/service/"
          f"{os.environ['RAILWAY_SERVICE_ID']}?id={target}&environmentId={os.environ['RAILWAY_DEV_ENVIRONMENT_ID']}",
          file=sys.stderr)
    raise SystemExit(1)


if __name__ == '__main__':
    ensure_idle()
    wait(upload())
