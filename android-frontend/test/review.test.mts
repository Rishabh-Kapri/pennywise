import assert from 'node:assert';
import { finish, test } from './harness.mts';
import { buildRun } from '../src/features/jobs/jobTree.ts';
import { rowStatus, rowTitle, statementTitle } from '../src/features/jobs/jobText.ts';
import { prefill, toChoice } from '../src/features/jobs/reviewForm.ts';
import { groupByReason, messageAmount, messageOfRow, messageTitle, nextAfter, rerunChoice, withoutSettled } from '../src/features/jobs/reviewList.ts';
import { rerunMessages } from '../src/features/jobs/reviewApi.ts';
import { apiClient } from '../src/utils/api.ts';
import type { InboundMessage, JobSummary, MessageReview, PipelineStep } from '../src/features/jobs/types.ts';

function message(id: string, review: Partial<MessageReview> = {}, reportJobId = `${id}-report`): InboundMessage {
  return {
    id,
    source: 'sms',
    status: 'needs_review',
    outcome: 'needs_review',
    review: { step: 'predict', text: 'Paid', ...review },
    transactionIds: [],
    reportJobId,
    reportedAt: '2026-12-11T09:00:00Z'
  };
}

const inbox = (items: InboundMessage[], count = items.length) => ({ status: 'needs_review', items, counts: { needs_review: count } });

await test('a settled message leaves the list and the count at once', () => {
  const list = inbox([message('a'), message('b')], 120);
  const { items, count } = withoutSettled(list, { a: 'a-report' });
  assert.deepEqual(items.map((m) => m.id), ['b']);
  assert.equal(count, 119);
});

await test('a message that parks again after a rerun comes back', () => {
  const { items, count } = withoutSettled(inbox([message('a', {}, 'second-run')]), { a: 'a-report' });
  assert.equal(items.length, 1);
  assert.equal(count, 1);
});

await test('groups follow the review order, and next walks across them', () => {
  const groups = groupByReason([
    message('failed', { reason: 'step_failed' }),
    message('old'),
    message('first', { reason: 'no_category' }),
    message('second', { reason: 'no_category' })
  ]);
  assert.deepEqual(groups.map((g) => g.reason), ['no_category', 'step_failed', 'other']);
  const ordered = groups.flatMap((g) => g.messages);
  assert.equal(nextAfter(ordered, 'first')?.id, 'second');
  assert.equal(nextAfter(ordered, 'second')?.id, 'failed');
  assert.equal(nextAfter(ordered, 'old'), null);
  assert.equal(nextAfter(ordered, 'gone'), null);
});

await test('the form is filled from what the pipeline read', () => {
  const parked = message('a', {
    reason: 'no_category',
    draft: {
      verdict: { type: 'debit' },
      entities: { merchant: 'SURESH KUMAR', amount: -180.5, account: 'XX4821', date: '2026-12-10T00:00:00Z' }
    },
    suggestion: { payeeName: 'Cabs', categoryName: 'travel', confidence: 0.5, source: 'llm' }
  });
  const form = prefill(parked, [{ id: 'acc', name: 'HDFC', suffix: '4821' } as never], [{ id: 'cat', name: '🚕 Travel ' } as never]);
  assert.deepEqual(toChoice(form), {
    payeeName: 'Cabs',
    categoryId: 'cat',
    accountId: 'acc',
    amount: 180.5,
    direction: 'debit',
    date: '2026-12-10'
  });
  assert.equal(toChoice({ ...form, categoryId: '' }), 'Choose a category.');
  assert.equal(messageTitle(parked), 'SURESH KUMAR');
  assert.equal(messageAmount(parked), '₹180.50');
});

await test('a picked model runs on the adapter the step already uses', () => {
  const steps = [
    { id: 'predict', adapters: [{ id: 'llm', label: '', description: '', usesModel: true }], effective: { adapter: 'llm', fallback: false } }
  ] as unknown as PipelineStep[];
  assert.deepEqual(rerunChoice(steps, 'predict', 'm1'), { adapter: 'llm', modelId: 'm1' });
  assert.deepEqual(rerunChoice(steps, 'predict', ''), {});
  assert.deepEqual(rerunChoice([], 'predict', 'm1'), {});
});

const job = (id: string, type: string, extra: Partial<JobSummary> = {}): JobSummary => ({
  id,
  type,
  queue: 'pennywise',
  status: 'succeeded',
  attempt: 1,
  maxAttempts: 3,
  runAt: '2026-12-11T09:00:00Z',
  createdAt: '2026-12-11T09:00:00Z',
  ...extra
});

await test('an Activity row opens its waiting message, until it is settled', () => {
  const run = buildRun({
    rootId: 'm',
    jobs: [job('m', 'message.received'), job('a-report', 'pipeline.report', { parentId: 'm', label: 'needs_review' })]
  });
  assert.ok(run);
  assert.equal(messageOfRow(run.rows[0], [message('b'), message('a')])?.id, 'a');
  assert.equal(messageOfRow(run.rows[0], [message('b')]), undefined);
});

await test('a statement job reads as a statement', () => {
  const run = buildRun({ rootId: 's', jobs: [job('s', 'statement.extract', { label: 'Card.pdf', statementRows: 12 })] });
  assert.ok(run);
  assert.equal(run.kind, 'statement');
  assert.equal(rowTitle(run.rows[0]), 'Card.pdf');
  assert.equal(rowStatus(run.rows[0]), 'Read');
  assert.equal(statementTitle(run.rows, run.active, 0), '12 transactions read from a statement');
});

await test('a server without the review routes says so; its own 404 keeps its words', async () => {
  apiClient.setGetState(() => ({ auth: { tokens: null }, budgets: { selectedBudget: null } }) as never);
  const answer = (body: string) => {
    globalThis.fetch = (async () => ({ ok: false, status: 404, statusText: '', text: async () => body })) as never;
  };
  answer('404 page not found');
  await assert.rejects(rerunMessages({ messageIds: ['a'], from: 'predict' }), /latest Pennywise API/);
  answer('{"error":"message not found"}');
  await assert.rejects(rerunMessages({ messageIds: ['a'], from: 'predict' }), /message not found/);
});

finish();
