// Test only: signs in to the demo budget and stands in for the job queue.
import { useEffect, useState } from 'react';
import { AppRegistry } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';

const API = 'http://10.0.2.2:5151/api';
const real = global.fetch;
const born = Date.now();
const ago = (min) => new Date(Date.now() - min * 60000).toISOString();
const text = 'Dear customer, INR 842.00 was debited from your account ending 4523 for a payment to CORNER BISTRO on 23-12-26. If this wasn’t you, call your bank immediately.';
const verdict = { messageType: 'transaction', isTransaction: true, type: 'debit' };
const entities = { account: '4523', merchant: 'CORNER BISTRO', amount: 842, date: '2026-12-23T00:00:00Z', channel: 'UPI' };
const message = { source: 'email', sender: 'Everyday Bank', receivedAt: ago(200) };
const prediction = { payeeName: 'Corner Bistro', categoryName: 'Dining Out', source: 'memory' };
const usage = { calls: 1, model: 'some/model', cloud: true };
const job = (id, type, parentId, more = {}) => ({ id, type, parentId, queue: 'q', status: 'succeeded', attempt: 1, maxAttempts: 3, runAt: ago(200), createdAt: more.at ?? ago(200), events: [], message: { ...message, text }, ...more });
const CHAIN = ['message.received', 'message.extract', 'message.verify', 'message.lookup', 'transaction.create'];
function mail(id, label, outcome, { at = ago(200), upto = 5, last = {}, source = 'email', parent, report = {} } = {}) {
  const jobs = CHAIN.slice(0, upto).map((type, i) => job(`${id}${i}`, type, i ? `${id}${i - 1}` : parent, {
    at, ...(i === 0 ? { label, source, payload: message, usage } : { payload: { message, verdict, ...(i > 1 ? { entities } : {}), ...(i === 4 ? { prediction } : {}) } }),
    ...(i === 4 ? { transactionIds: [global.__txn] } : {}), ...(i === upto - 1 ? last : {}),
  }));
  if (outcome) jobs.push(job(`${id}r`, 'pipeline.report', `${id}${upto - 1}`, { at, label: outcome, payload: { message, ...report } }));
  return jobs;
}
function trees() {
  const t = (Date.now() - born) / 1000;
  const step = Math.floor(t / 4);
  const total = 6;
  const done = Math.min(total, Math.floor(step / 5));
  const root = job('box', 'mailbox.changed', undefined, { label: 'me@example.com', at: ago(1) });
  const live = [root];
  for (let i = 0; i < total; i++) {
    const names = ['Card ending 4523 used', 'UPI payment to Metro Mart', 'Your December offers', 'NEFT credit received', 'Electricity bill', 'Payment alert'];
    if (i < done) live.push(...mail(`l${i}`, names[i], i === 2 ? 'not_transaction' : 'transaction_created', { at: ago(1), parent: 'box', upto: i === 2 ? 1 : 5 }));
    else if (i === done) live.push(...mail(`l${i}`, names[i], null, { at: ago(1), parent: 'box', upto: (step % 5) + 1, last: { status: 'running', progress: { message: 'Reading the details' } } }));
    else live.push(...mail(`l${i}`, names[i], null, { at: ago(1), parent: 'box', upto: 1, last: { status: 'queued', attempt: 0 } }));
  }
  const refundText = 'Your refund of Rs.1,840.50 for order 4400112233 is on its way.';
  const refund = [
    job('x', 'message.received', undefined, { label: 'Refund initiated', source: 'email', payload: message, at: ago(1500) }),
    job('y', 'message.extract', 'x', { at: ago(1500), message: { ...message, sender: 'Railbook', text: refundText }, payload: { message, verdict: { messageType: 'refund', isTransaction: false } }, result: { output: { party: 'Railbook', amount: 1840.5, dueDate: '2027-01-02', reference: '4400112233' } } }),
    job('z', 'refund.save', 'y', { at: ago(1500) }),
    job('w', 'pipeline.report', 'y', { at: ago(1500), label: 'refund', payload: { message } }),
  ];
  const all = [live, mail('p', 'You paid Corner Bistro', 'transaction_created', { source: 'sms' }), mail('n', 'Win a holiday', 'not_transaction', { source: 'sms', upto: 1 }),
    mail('f', 'Card payment', null, { source: 'sms', upto: 3, last: { status: 'dead', attempt: 3, lastError: 'MESSAGE_VERIFY_FAILED: verify entities: timeout' } }),
    [job('st', 'statement.extract', undefined, { label: 'december-card.pdf', statementRows: 41, at: ago(1600) }), job('ss', 'statement.save', 'st', { at: ago(1600) })], refund];
  return all.map((jobs) => ({ rootId: jobs[0].id, jobs }));
}
const review = (id, reason, why, more = {}, e = {}) => ({ id, source: more.source ?? 'email', status: 'needs_review', outcome: 'needs_review', reason: why, transactionIds: [], reportJobId: `${id}r`, reportedAt: ago(more.min ?? 30),
  review: { step: 'verify', reason, text, entities: { ...entities, ...e }, unsure: more.unsure, draft: { verdict, entities: { ...entities, ...e }, prediction: { payeeName: e.merchant ?? 'Corner Bistro', categoryName: '' } } } });
const inbox = [
  review('m1', 'no_category', 'Couldn’t pick a category for this payment, so choose one.'),
  review('m2', 'no_category', 'Couldn’t pick a category for this payment, so choose one.', { source: 'sms', min: 90 }, { merchant: 'Metro Mart', amount: 1249 }),
  review('m3', 'unverified', 'The details read from this message don’t match it.', { unsure: ['amount', 'merchant'], min: 300 }, { merchant: 'Harbour Books', amount: 560.5 }),
];
const schedules = { enabled: true, schedules: [
  { id: 's1', type: 'mailbox.watch.start', label: 'me@example.com', cron: '30 3 * * *', timezone: 'Asia/Kolkata', enabled: true, nextRunAt: ago(-600), lastRun: { jobId: 'a', status: 'succeeded', scheduledFor: ago(900), completedAt: ago(899) } },
  { id: 's2', type: 'mailbox.watch.start', label: 'old@example.com', cron: '30 3 * * *', timezone: 'Asia/Kolkata', enabled: false, nextRunAt: ago(-600) } ] };
const answer = (body, wait = 1200) => new Promise((ok) => setTimeout(() => ok(new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } })), wait));
global.fetch = (input, init) => {
  const url = typeof input === 'string' ? input : input.url;
  const path = url.replace(API, '').split('?')[0];
  if (path === '/jobs') return answer({ enabled: true, counts: {}, failures: [{ code: 'MESSAGE_VERIFY_FAILED', message: 'timeout', count: 1, lastSeen: ago(12) }], trees: trees(), total: 6 });
  if (path === '/jobs/schedules') return answer(schedules);
  if (path.startsWith('/jobs/')) return answer(trees().flatMap((x) => x.jobs).find((j) => j.id === path.split('/')[2]) ?? {});
  if (path === '/messages') return answer({ status: 'needs_review', items: inbox, counts: { needs_review: inbox.length } });
  if (path.startsWith('/messages/')) return answer({});
  return real(input, init);
};
async function seed() {
  const login = await (await real(`${API}/auth/demo`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })).json();
  const h = { Authorization: 'Bearer ' + login.accessToken };
  const b = (await (await real(API + '/budgets', { headers: h })).json()).find((x) => x.name === 'Demo Budget');
  const page = await (await real(API + '/transactions/normalized?limit=1', { headers: { ...h, 'X-Budget-ID': b.id } })).json();
  global.__txn = page.data[0].id;
  await AsyncStorage.setItem('pennywise_auth', JSON.stringify({ user: login.user, tokens: { accessToken: login.accessToken, refreshToken: login.refreshToken } }));
}
function Root() {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    seed().catch((e) => console.error('SEED', String(e))).finally(() => setReady(true));
    const { store } = require('./src/app/store');
    const { jobsMayHaveChanged } = require('./src/features/jobs/store/jobSlice');
    const timer = setInterval(() => store.dispatch(jobsMayHaveChanged()), 4000);
    return () => clearInterval(timer);
  }, []);
  if (!ready) return null;
  const App = require('./App').default;
  return <App />;
}
AppRegistry.registerComponent('main', () => Root);
