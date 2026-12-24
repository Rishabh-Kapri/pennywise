import assert from 'node:assert';
import AsyncStorage from './stubs/asyncStorage.mjs';
import { importable, looksLikePayment, sendPicked } from '../src/features/sms/smsImport.ts';
import { smsRoute, SMS_OUTBOX_KEY } from '../src/features/sms/smsForwarder.ts';

let posted: any[] = [];
let failAt = Infinity;
let status = 500;
const had = new Set<string>();
globalThis.fetch = (async (url: string, init: any) => {
  if (posted.length >= failAt) return new Response('{"error":"nope"}', { status });
  const body = JSON.parse(init.body);
  posted.push({ url, body, budget: init.headers['x-budget-id'] });
  return new Response(JSON.stringify({ jobs: [{ duplicate: had.has(body.body) }] }), { status: 202 });
}) as any;

async function reset() {
  AsyncStorage.__mem.clear();
  await AsyncStorage.setItem('pennywise_auth', JSON.stringify({
    user: { id: 'u1' },
    tokens: { accessToken: 'a', refreshToken: 'r', expiresAt: Date.now() + 600_000 }
  }));
  // The budget on screen decides, not the saved one.
  await AsyncStorage.setItem('pennywise_selected_budget_id', 'other');
  posted = [];
  failAt = Infinity;
  had.clear();
}

let failures = 0;
async function test(name: string, fn: () => Promise<void> | void) {
  try {
    await fn();
    console.log(`  PASS  ${name}`);
  } catch (err) {
    failures++;
    console.log(`  FAIL  ${name}\n        ${(err as Error).message}`);
  }
}

const sms = (body: string, timestamp: number, sender = 'AX-HDFCBK') => ({ sender, body, timestamp });
const to = { userId: 'u1', budgetId: 'budget-1' };

await test('lists newest first, without phone numbers, blanks or repeats', () => {
  const list = importable([sms('a', 1), sms('hi', 2, '+919876543210'), sms('  ', 3), sms('b', 4), sms('b', 4)]);
  assert.deepStrictEqual(list.map((m) => m.payload.body), ['b', 'a']);
});

await test('sends every picked message, past the outbox size, oldest first, without live sync', async () => {
  await reset();
  assert.strictEqual(await smsRoute(), null);
  const picked = importable(Array.from({ length: 80 }, (_, i) => sms(`m${i}`, i + 1)));
  had.add('m3');
  const seen: number[] = [];
  const outcome = await sendPicked(picked, to, (n) => seen.push(n));
  assert.strictEqual(outcome.sent.length, 80);
  assert.strictEqual(outcome.duplicates, 1);
  assert.strictEqual(outcome.error, undefined);
  assert.strictEqual(seen.at(-1), 80);
  assert.strictEqual(posted[0].body.body, 'm0');
  assert.strictEqual(posted[0].body.receivedAt, '1970-01-01T00:00:00.001Z');
  assert.ok(posted[0].url.endsWith('/ingest/sms'));
  assert.ok(posted.every((p) => p.budget === 'budget-1' && p.body.deviceId === posted[0].body.deviceId));
  assert.strictEqual(await AsyncStorage.getItem(SMS_OUTBOX_KEY), null);
  assert.strictEqual(await smsRoute(), null, 'importing must not turn on live sync');
});

await test('a failure stops, and says which were sent', async () => {
  await reset();
  failAt = 2;
  const outcome = await sendPicked(importable([sms('a', 1), sms('b', 2), sms('c', 3)]), to);
  assert.strictEqual(outcome.sent.length, 2);
  assert.match(outcome.error ?? '', /nope/);
});

await test('another account signed in: nothing is sent', async () => {
  await reset();
  const outcome = await sendPicked(importable([sms('a', 1)]), { ...to, userId: 'u2' });
  assert.deepStrictEqual(posted, []);
  assert.ok(outcome.error);
});

await test('picks out payments and bills', () => {
  for (const body of [
    'Rs.500.00 debited from A/c XX1234 on 12-12-26. Not you? Call 18001234. Never share your OTP.',
    'INR 1,250 spent on card XX9999 at A SHOP',
    'Your bill of ₹ 999 is due on 28 Dec',
    'Rs 20 credited to\nyour account'
  ]) assert.ok(looksLikePayment(body), body);
  for (const body of [
    '482913 is your OTP for a txn of Rs 500 at A SHOP. Do not share it.',
    'OTP for payment of INR 500 is 482913',
    'Get flat Rs 200 off this weekend!',
    'Your parcel is out for delivery'
  ]) assert.ok(!looksLikePayment(body), body);
});

if (failures) {
  console.log(`\n${failures} failed`);
  process.exit(1);
}
