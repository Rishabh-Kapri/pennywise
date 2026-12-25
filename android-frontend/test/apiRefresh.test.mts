import assert from 'node:assert';
import AsyncStorage from './stubs/asyncStorage.mjs';
import { test, finish } from './harness.mts';
import { apiClient } from '../src/utils/api.ts';

import { headlessApi } from '../src/utils/headlessApi.ts';

const session = { user: { id: 'user' }, tokens: { accessToken: 'stale', refreshToken: 'refresh', expiresAt: 0 } };
const AUTH_KEY = 'pennywise_auth';

apiClient.setGetState(
  () =>
    ({
      auth: session,
      budgets: { selectedBudget: null }
    }) as never
);

const json = (status: number, body: unknown) =>
  ({ ok: status < 400, status, statusText: String(status), text: async () => JSON.stringify(body), json: async () => body });

/** Every call gets a 401 until it reaches auth/refresh, which `refresh` answers. */
function stubRefresh(refresh: () => Promise<unknown>) {
  globalThis.fetch = (async (url: string) =>
    url.endsWith('/auth/refresh') ? refresh() : json(401, { error: 'expired' })) as never;
}

/** Whether the call left the stored session in place. */
async function sessionSurvives() {
  await AsyncStorage.setItem(AUTH_KEY, JSON.stringify(session));
  await apiClient.get('things').catch(() => undefined);
  return (await AsyncStorage.getItem(AUTH_KEY)) !== null;
}

await test('server down during refresh keeps the session', async () => {
  stubRefresh(async () => {
    throw new TypeError('Network request failed');
  });
  assert.strictEqual(await sessionSurvives(), true);
});

await test('server error during refresh keeps the session', async () => {
  stubRefresh(async () => json(503, { error: 'down' }));
  assert.strictEqual(await sessionSurvives(), true);
});

await test('a rejected refresh ends the session', async () => {
  stubRefresh(async () => json(401, { error: 'invalid refresh token' }));
  assert.strictEqual(await sessionSurvives(), false);
});

await test('a background rotation is reused by stale foreground state and the next refresh', async () => {
  await AsyncStorage.setItem(AUTH_KEY, JSON.stringify(session));
  const sent: string[] = [];
  globalThis.fetch = (async (url: string, init: RequestInit) => {
    if (!url.endsWith('/auth/refresh')) return json(200, {});
    sent.push(JSON.parse(String(init.body)).refreshToken);
    return json(200, { accessToken: 'fresh', refreshToken: 'rotated', expiresIn: 900 });
  }) as never;
  await headlessApi.get('transactions');
  assert.equal((await apiClient.refreshSession()).refreshToken, 'rotated');
  assert.deepEqual(sent, ['refresh']);
  const stored = JSON.parse((await AsyncStorage.getItem(AUTH_KEY))!);
  stored.tokens.expiresAt = 0;
  await AsyncStorage.setItem(AUTH_KEY, JSON.stringify(stored));
  await apiClient.refreshSession();
  assert.deepEqual(sent, ['refresh', 'rotated']);
});

await test('background, websocket and HTTP calls share a pending rotation', async () => {
  await AsyncStorage.setItem(AUTH_KEY, JSON.stringify(session));
  let calls = 0;
  const reply = Promise.withResolvers<unknown>();
  globalThis.fetch = (async (url: string, init: any) => {
    if (!url.endsWith('/auth/refresh')) return json(init.headers.Authorization === 'Bearer fresh' ? 200 : 401, {});
    calls++;
    return reply.promise;
  }) as never;
  const requests = Promise.all([headlessApi.get('things'), apiClient.refreshSession(), apiClient.get('things')]);
  await new Promise(resolve => setImmediate(resolve));
  reply.resolve(json(200, { accessToken: 'fresh', refreshToken: 'rotated', expiresIn: 900 }));
  await requests;
  assert.equal(calls, 1);
  assert.equal(JSON.parse((await AsyncStorage.getItem(AUTH_KEY))!).tokens.refreshToken, 'rotated');
});

await test('a request refused after a refresh uses the new tokens instead of replacing them', async () => {
  await AsyncStorage.setItem(AUTH_KEY, JSON.stringify(session));
  const live = { ...session, tokens: { ...session.tokens } };
  apiClient.setGetState(() => ({ auth: live, budgets: { selectedBudget: null } }) as never);
  let refreshes = 0;
  const late = Promise.withResolvers<unknown>();
  globalThis.fetch = (async (url: string, init: any) => {
    if (url.endsWith('/auth/refresh')) {
      refreshes++;
      return json(200, { accessToken: 'fresh', refreshToken: 'rotated', expiresIn: 900 });
    }
    if (init.headers.Authorization === 'Bearer fresh') return json(200, {});
    return url.endsWith('/slow') ? late.promise : json(401, {});
  }) as never;
  const slow = apiClient.get('slow');
  await apiClient.get('things');
  live.tokens.accessToken = 'fresh'; // what the store does with the refreshed session
  late.resolve(json(401, {}));
  await slow;
  apiClient.setGetState(() => ({ auth: session, budgets: { selectedBudget: null } }) as never);
  assert.equal(refreshes, 1);
});

await test('a grace response preserves the rotation saved by another runtime', async () => {
  await AsyncStorage.setItem(AUTH_KEY, JSON.stringify(session));
  stubRefresh(async () => {
    await AsyncStorage.setItem(AUTH_KEY, JSON.stringify({ ...session, tokens: { accessToken: 'winner', refreshToken: 'new', expiresAt: Date.now()+900000 } }));
    return json(200, { accessToken: 'grace', expiresIn: 900 });
  });
  assert.equal((await apiClient.refreshSession()).refreshToken, 'new');
  assert.equal(JSON.parse((await AsyncStorage.getItem(AUTH_KEY))!).tokens.refreshToken, 'new');
});

await test('a late response cannot recreate a signed-out session', async () => {
  await AsyncStorage.setItem(AUTH_KEY, JSON.stringify(session));
  stubRefresh(async () => {
    await AsyncStorage.removeItem(AUTH_KEY);
    return json(200, { accessToken: 'late', refreshToken: 'late', expiresIn: 900 });
  });
  await assert.rejects(() => apiClient.refreshSession(), /Session changed/);
  assert.equal(await AsyncStorage.getItem(AUTH_KEY), null);
});

await test('a refresh that never answers gives up, and the next call can refresh', async () => {
  await AsyncStorage.setItem(AUTH_KEY, JSON.stringify(session));
  const realSetTimeout = globalThis.setTimeout;
  globalThis.setTimeout = ((fn: () => void) => realSetTimeout(fn, 5)) as never;
  try {
    globalThis.fetch = ((url: string, init: RequestInit) =>
      url.endsWith('/auth/refresh')
        ? new Promise((_, reject) => init.signal?.addEventListener('abort', () => reject(new Error('Aborted'))))
        : Promise.resolve(json(401, {}))) as never;
    await assert.rejects(() => apiClient.get('things'), /too long/);
  } finally {
    globalThis.setTimeout = realSetTimeout;
  }
  assert.notEqual(await AsyncStorage.getItem(AUTH_KEY), null);
  globalThis.fetch = (async (url: string, init: any) =>
    url.endsWith('/auth/refresh')
      ? json(200, { accessToken: 'fresh', refreshToken: 'rotated', expiresIn: 900 })
      : json(init.headers.Authorization === 'Bearer fresh' ? 200 : 401, { ok: true })) as never;
  assert.deepEqual(await apiClient.get('things'), { ok: true });
});

finish();
