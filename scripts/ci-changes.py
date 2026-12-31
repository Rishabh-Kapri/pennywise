"""Select validation jobs from a two-tree diff, including both sides of renames."""
import os
import subprocess


def select(paths):
    jobs = set()
    for path in paths:
        if path.endswith('.md') or path.startswith('docs/'):
            continue
        if path.startswith('android-frontend/'):
            jobs.add('android')
        elif path.startswith('react-frontend/'):
            jobs.update(('web', 'smoke'))
        elif path.startswith('backend/ingest/'):
            jobs.add('go')
        elif path.startswith('backend/'):
            jobs.update(('go', 'smoke'))
        elif path.startswith('contracts/'):
            jobs.update(('web', 'smoke', 'android'))
        else:
            # Build scripts, workflows and unknown inputs may affect every job.
            return ALL
    return jobs


ALL = {'go', 'web', 'android', 'smoke'}
if __name__ == '__main__':
    base = os.environ.get('BASE_SHA')
    jobs = ALL
    if base and base.strip('0'):
        diff = subprocess.run(['git', 'diff', '--no-renames', '--name-only', '-z', base, 'HEAD', '--'],
                              stdout=subprocess.PIPE)
        if diff.returncode == 0:
            jobs = select(os.fsdecode(diff.stdout).split('\0')[:-1])
    print('Selected:', sorted(jobs))
    with open(os.environ['GITHUB_OUTPUT'], 'a') as output:
        for job in sorted(ALL):
            print(f'{job}={str(job in jobs).lower()}', file=output)
