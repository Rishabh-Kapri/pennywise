import assert from 'node:assert';
import { configureStore } from '@reduxjs/toolkit';
import AsyncStorage from './stubs/asyncStorage.mjs';
import { test, finish } from './harness.mts';
import auth, { hydrateAuth, logout, refreshAccessToken, resetAuth } from '../src/features/auth/store/authSlice.ts';
import { configureSms, flushSmsOutbox, SMS_OUTBOX_KEY, smsRoute, smsTask } from '../src/features/sms/smsForwarder.ts';
import { smsSignOutMiddleware } from '../src/features/sms/smsSignOut.ts';

const session = {
  user: { id: 'u1' },
  tokens: { accessToken: 'access', refreshToken: 'refresh', expiresAt: Date.now() + 10 * 60 * 1000 }
};
const signIn = (user = session.user) => AsyncStorage.setItem('pennywise_auth', JSON.stringify({ ...session, user }));
const queued = async () => JSON.parse((await AsyncStorage.getItem(SMS_OUTBOX_KEY)) ?? '[]').length;

let sent: string[] = [];
let online = true;
globalThis.fetch = (async (_url: string, init: RequestInit) => {
  if (!online) throw new Error('network down');
  sent.push(JSON.parse(String(init.body)).body);
  return new Response('{}', { status: 202 });
}) as never;

/** Signed in with SMS sync on and one message that couldn't be sent. */
async function start() {
  AsyncStorage.__mem.clear();
  await signIn();
  await configureSms('budget-1', 'u1');
  online = false;
  await smsTask({ sender: 'AX-HDFCBK', body: 'one', timestamp: 1 });
  online = true;
  sent = [];
  const store = configureStore({
    reducer: { auth },
    middleware: (defaults) => defaults({ serializableCheck: false }).concat(smsSignOutMiddleware)
  });
  store.dispatch(hydrateAuth.fulfilled(session as never, '', undefined));
  return store;
}
const settle = () => new Promise((resolve) => setTimeout(resolve, 20));

const expiries = {
  reset: resetAuth(),
  refresh: refreshAccessToken.rejected(null, '', undefined, { message: 'refused', sessionExpired: true })
};
for (const [name, expired] of Object.entries(expiries)) {
  await test(`an expired session (${name}) keeps sync on and the message queued`, async () => {
    const store = await start();
    store.dispatch(expired);
    assert.strictEqual(store.getState().auth.isAuthenticated, false);
    await AsyncStorage.removeItem('pennywise_auth');
    await settle();
    assert.strictEqual(await queued(), 1);

    await signIn();
    assert.strictEqual((await smsRoute())?.budgetId, 'budget-1');
    await flushSmsOutbox();
    assert.deepStrictEqual(sent, ['one']);
  });
}

await test('another member signing in after an expiry sends nothing', async () => {
  (await start()).dispatch(resetAuth());
  await signIn({ id: 'other' });
  assert.strictEqual(await smsRoute(), null);
  await flushSmsOutbox();
  assert.deepStrictEqual(sent, []);
});

await test('signing out on purpose turns sync off and clears the queue', async () => {
  const store = await start();
  store.dispatch(logout.pending('', undefined));
  await settle();
  assert.strictEqual(await smsRoute(), null);
  assert.strictEqual(await queued(), 0);
});

finish();
