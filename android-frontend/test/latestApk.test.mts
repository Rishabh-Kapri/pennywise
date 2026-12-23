import assert from 'node:assert/strict';
import { mayRestart } from '../src/utils/updatePolicy.ts';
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

await test('a downloaded update restarts the app only when nothing is in progress', () => {
  const back = { awayMs: 10 * 60_000, screen: 'Main', openForms: 0 };
  assert.equal(mayRestart(back), true);
  assert.equal(mayRestart({ ...back, awayMs: 60_000 }), false);
  assert.equal(mayRestart({ ...back, openForms: 1 }), false);
  assert.equal(mayRestart({ ...back, screen: 'Bills' }), false);
  assert.equal(mayRestart({ ...back, screen: undefined }), false);
});

finish();
