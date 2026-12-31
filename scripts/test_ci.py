"""CI policy tests use synthetic responses and never contact deployment services."""
import importlib.util
from pathlib import Path
import subprocess
import unittest
from unittest.mock import patch


def module(name):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(name + '.py'))
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


capacity = module('ci-capacity')
deploy = module('deploy-railway')


class Validation(unittest.TestCase):
    def test_capacity(self):
        for count, size in [(1, 12), (2, 6), (3, 4), (4, 3), (5, 2), (20, 2)]:
            self.assertEqual(capacity.shards(count), list(range(1, size + 1)))

    def test_active_includes_self_once(self):
        with patch.dict('os.environ', GITHUB_RUN_ID='42'), patch.object(capacity, 'api', return_value={
            'workflow_runs': [{'status': 'in_progress', 'id': 42},
                              {'status': 'queued', 'id': 43}, {'status': 'completed', 'id': 44}]
        }):
            self.assertEqual(capacity.active_runs(), 2)

    def test_only_exact_successful_pr_tree_from_this_attempt(self):
        run = dict(id=45, run_attempt=2, conclusion='success', head_repository={'full_name': 'owner/app'})
        marker = dict(name='smoke-tree-abc-2', expired=False)
        with patch.object(capacity, 'api', return_value={'artifacts': [marker]}):
            self.assertEqual(capacity.verified('abc', [run], 'owner/app'), 45)
            self.assertIsNone(capacity.verified('other', [run], 'owner/app'))
            self.assertIsNone(capacity.verified('abc', [run], 'fork/app'))
            self.assertIsNone(capacity.verified('abc', [dict(run, conclusion='cancelled')], 'owner/app'))
            self.assertIsNone(capacity.verified('abc', [dict(run, run_attempt=3)], 'owner/app'))
            marker['expired'] = True
            self.assertIsNone(capacity.verified('abc', [run], 'owner/app'))


class Deployment(unittest.TestCase):
    def test_only_later_success_can_supersede_removed_deployment(self):
        current = dict(id='target', status='REMOVED', createdAt='2026-12-01T01:00:00Z')
        other = dict(id='other', status='SUCCESS', createdAt='2026-12-01T02:00:00Z')
        self.assertEqual(deploy.outcome([other, current], 'target'), ('SUPERSEDED', 'other'))
        for replacement in [dict(other, status='FAILED'), dict(other, createdAt='2026-11-01T00:00:00Z')]:
            self.assertEqual(deploy.outcome([replacement, current], 'target'), ('REMOVED', None))
        self.assertEqual(deploy.outcome([other], 'target'), ('NOT_VISIBLE', None))
        for state in ['FAILED', 'CRASHED', 'DEPLOYING', 'SUCCESS']:
            self.assertEqual(deploy.outcome([other, dict(current, status=state)], 'target'), (state, None))

    def test_poll_retries_lookup_without_reupload(self):
        with patch.object(deploy, 'scope', return_value=[]), patch.object(deploy.time, 'sleep') as sleep, \
                patch.object(deploy.subprocess, 'run', side_effect=[
                    subprocess.TimeoutExpired('railway', 20),
                    subprocess.CompletedProcess([], 0, '[{"id":"target","status":"SUCCESS"}]')]):
            deploy.wait('target')
            sleep.assert_called_once_with(10)

    def test_upload_uses_returned_id(self):
        target = '12345678-1234-1234-1234-123456789abc'
        response = subprocess.CompletedProcess([], 0, '{"deploymentId":"' + target + '"}', '')
        with patch.dict('os.environ', RUNNER_TEMP='/tmp'), patch.object(deploy, 'scope', return_value=[]), \
                patch.object(deploy.subprocess, 'check_output', return_value='test'), \
                patch.object(deploy.subprocess, 'run', return_value=response) as cli:
            self.assertEqual(deploy.upload(), target)
            self.assertIn('--detach', cli.call_args.args[0])
            self.assertIn('--json', cli.call_args.args[0])

    def test_busy_service_drains_before_new_upload(self):
        with patch.object(deploy, 'deployments', side_effect=[
                [{'status': 'DEPLOYING', 'id': 'previous'}], [{'status': 'SUCCESS'}]]), \
                patch.object(deploy.time, 'sleep') as sleep:
            deploy.ensure_idle()
            sleep.assert_called_once_with(10)

    def test_timeout_fails_and_collects_diagnostics(self):
        with patch.dict('os.environ', RAILWAY_PROJECT_ID='project', RAILWAY_SERVICE_ID='api',
                        RAILWAY_DEV_ENVIRONMENT_ID='dev'), \
                patch.object(deploy.time, 'monotonic', side_effect=[0, 601]), \
                patch.object(deploy, 'diagnostics') as diagnostics, patch.object(deploy, 'sys'):
            with self.assertRaises(SystemExit):
                deploy.wait('target')
            diagnostics.assert_called_once_with('target')
