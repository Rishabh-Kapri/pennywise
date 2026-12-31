import assert from 'node:assert/strict';
import { test, finish } from './harness.mts';
import { apkLink, latestBuild, nativeChanges } from '../scripts/previewPlan.mjs';

await test('a version without a finished APK needs a build', () => {
  assert.deepEqual(latestBuild([]), { state: 'none' });
  assert.deepEqual(latestBuild([{ status: 'ERRORED' }, { status: 'CANCELED' }]), { state: 'none' });
});

await test('a running build gives the continuation its ID, even with an older APK', () => {
  assert.deepEqual(latestBuild([{ status: 'IN_QUEUE', id: 'pending' }, { status: 'FINISHED', gitCommitHash: 'a' }]), { state: 'building', id: 'pending' });
});

await test('the newest finished APK is the one updates must fit', () => {
  const builds = [{ status: 'ERRORED' }, { status: 'FINISHED', gitCommitHash: 'b' }, { status: 'FINISHED', gitCommitHash: 'a' }];
  assert.deepEqual(latestBuild(builds), { state: 'built', commit: 'b', build: builds[1] });
});

await test('the API gets the link with its version and expiry', () => {
  const build = { appVersion: '0.3.0', expirationDate: '2027-01-19', artifacts: { buildUrl: 'b', applicationArchiveUrl: 'a' } };
  assert.deepEqual(JSON.parse(apkLink(build)), { version: '0.3.0', url: 'a', expiresAt: '2027-01-19' });
});

await test('added, removed and changed native inputs are listed', () => {
  const print = (sources: Record<string, string>) => ({
    sources: Object.entries(sources).map(([name, hash]) => ({ name, hash }))
  });
  const before = print({ same: '1', changed: '1', removed: '1' });
  assert.deepEqual(nativeChanges(before, before), []);
  assert.deepEqual(nativeChanges(before, print({ same: '1', changed: '2', added: '1' })), ['added', 'changed', 'removed']);
});

finish();
