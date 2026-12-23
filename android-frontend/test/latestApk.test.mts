import assert from 'node:assert/strict';
import { test, finish } from './harness.mts';
import { isExpired, isNewer } from '../src/features/settings/latestApk.ts';

await test('versions compare by number, not as text', () => {
  assert.equal(isNewer('0.3.0', '0.2.0'), true);
  assert.equal(isNewer('0.10.0', '0.9.0'), true);
  assert.equal(isNewer('1.0', '0.9.9'), true);
  assert.equal(isNewer('0.2.0', '0.2.0'), false);
  assert.equal(isNewer('0.2', '0.2.0'), false);
  assert.equal(isNewer('0.2.0', '0.3.0'), false);
});

await test('a link is dead once Expo deletes the file', () => {
  const apk = { version: '0.3.0', url: 'https://expo.dev/a.apk', expiresAt: '2027-01-19T16:34:21.948Z' };
  assert.equal(isExpired(apk, Date.parse('2027-01-19T16:00:00Z')), false);
  assert.equal(isExpired(apk, Date.parse('2027-01-19T17:00:00Z')), true);
});

finish();
