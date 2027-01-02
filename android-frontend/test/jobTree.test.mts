import assert from 'node:assert';
import { finish, test } from './harness.mts';
import { billsTitle, cleanupReason, cleanupTitle, buildRows, buildRun, canRunAgain, emailGroup, messageSteps, receiptPayment, receiptReason, receiptsTitle, receiptTitle, shortSteps, type JobRow, type JobRun } from '../src/features/jobs/jobTree.ts';
import { mergeBySource, splitByDay } from '../src/features/jobs/runGroups.ts';
import { runTitle } from '../src/features/jobs/runText.ts';
import type { JobSummary, JobTree } from '../src/features/jobs/types.ts';

function job(id: string, type: string, parentId?: string, extra: Partial<JobSummary> = {}): JobSummary {
  return {
    id,
    parentId,
    type,
    queue: 'pennywise',
    status: 'succeeded',
    attempt: 1,
    maxAttempts: 3,
    runAt: '2026-11-08T00:00:00Z',
    createdAt: '2026-11-08T00:00:00Z',
    ...extra
  };
}

function row(jobs: JobSummary[]): JobRow {
  const tree: JobTree = { rootId: jobs[0].id, jobs };
  const built = buildRows(tree);
  assert.ok(built);
  return built;
}

await test('any finished message can run again, except one in Review', () => {
  const message = (label?: string, status: JobSummary['status'] = 'succeeded') =>
    row([job('m', 'message.received'), ...(label ? [job('r', 'pipeline.report', 'm', { label, status })] : [])]);
  for (const outcome of ['not_transaction', 'refund', 'bill', 'statement', 'transaction_created', 'unverified']) {
    assert.equal(canRunAgain(message(outcome)), true, outcome);
  }
  assert.equal(canRunAgain(message('needs_review')), false);
  assert.equal(canRunAgain(message('not_transaction', 'running')), false);
  assert.equal(canRunAgain(message()), false);
  assert.equal(canRunAgain(row([job('b', 'receipt.read')])), false);
});

await test('a bill says what became of it', () => {
  const bill = (receipt: JobSummary['receipt'], save: Partial<JobSummary> = {}) =>
    row([job('a', 'receipt.read', undefined, { receipt }), job('b', 'receipt.save', 'a', { receipt, ...save })]);

  const added = bill({ status: 'added', items: 12, transactionId: 't' });
  assert.equal(receiptTitle(added), 'Bill added as a transaction');
  assert.equal(receiptReason(added), 'Read 12 items from the bill and added a transaction for it.');
  assert.equal(emailGroup(added), 'created');
  assert.deepEqual(shortSteps(added).map((s) => s.state), ['done', 'done']);

  const waiting = bill({ status: 'waiting', items: 1, problem: "The date couldn't be read." });
  assert.equal(receiptReason(waiting), "The date couldn't be read. Finish it at the top of Transactions.");
  assert.equal(emailGroup(waiting), 'attention');
  assert.deepEqual(shortSteps(waiting).map((s) => s.state), ['done', 'stopped']);

  assert.equal(receiptTitle(bill({ status: 'waiting', problem: 'x' }, { status: 'running' })), 'Adding the bill');
  assert.equal(receiptTitle(row([job('a', 'receipt.read', undefined, { status: 'dead', receipt: { status: 'attached' } })])), "Couldn't read the receipt");
  assert.equal(receiptTitle(row([job('a', 'receipt.read')])), 'Bill read');
});

await test('Learn only appears once the message has a learn job', () => {
  const stopped = row([job('a', 'message.received'), job('b', 'pipeline.report', 'a', { label: 'not_transaction' })]);
  assert.ok(!messageSteps(stopped).some((step) => step.label === 'Learn'));

  const learned = row([
    job('a', 'message.received'),
    job('b', 'transaction.create', 'a'),
    job('c', 'pipeline.report', 'b', { label: 'transaction_created' }),
    job('d', 'transaction.learn', 'c')
  ]);
  assert.equal(messageSteps(learned).at(-1)?.label, 'Learn');
  assert.equal(emailGroup(learned), 'created');
});

await test('a duplicate skips Create and is not counted as created', () => {
  const duplicate = row([
    job('a', 'message.received'),
    job('b', 'transaction.create', 'a'),
    job('c', 'pipeline.report', 'b', { label: 'transaction_duplicate' })
  ]);
  assert.equal(messageSteps(duplicate).find((step) => step.label === 'Create')?.state, 'skipped');
  assert.equal(emailGroup(duplicate), 'skipped');
});

await test('a dead job needs attention', () => {
  const dead = row([job('a', 'message.received', undefined, { status: 'dead' })]);
  assert.equal(emailGroup(dead), 'attention');
});

function message(id: string, createdAt: string, source = 'sms'): JobRun {
  const run = buildRun({ rootId: id, jobs: [job(id, 'message.received', undefined, { source, createdAt })] });
  assert.ok(run);
  return run;
}

await test('messages from one source fold into one row per day', () => {
  // Newest first, like the API.
  const runs = [
    message('c', '2026-11-08T12:00:00'),
    message('b', '2026-11-08T09:00:00'),
    message('e', '2026-11-08T08:00:00', 'api'),
    message('a', '2026-11-07T12:00:00')
  ];
  const merged = mergeBySource(runs);
  assert.equal(merged.length, 3);
  assert.equal(merged[0].emailCount, 2);
  assert.equal(merged[0].id, 'b');
  assert.equal(merged[0].startedAt, '2026-11-08T09:00:00');
  assert.equal(merged[1].startedAt, undefined);

  const days = splitByDay(merged);
  assert.deepEqual(days.map((day) => day.runs.length), [2, 1]);
});

await test('a day of receipts folds into one row, and each says which payment it is for', async () => {
  const at = (n: number) => new Date(2026, 11, 30, 11, n).toISOString();
  const run = (id: string, n: number, over: Partial<JobSummary> = {}) =>
    buildRun({ rootId: id, jobs: [{ ...job(id, 'receipt.read', undefined, { receipt: { status: 'attached', payment: { payee: `Shop ${id}`, amount: 255 } }, ...over }), createdAt: at(n) }] })!;
  const bill = run('bill', 5, { receipt: { status: 'added' } });
  const fold = (...runs: JobRun[]) => mergeBySource(runs);
  const merged = fold(run('c', 9), bill, run('b', 4), run('a', 1));
  assert.deepEqual(merged.map((r) => r.rows.length), [3, 1], 'a bill is not a receipt');
  assert.equal(receiptsTitle(merged[0].rows), '3 receipts read');
  assert.equal(receiptPayment(merged[0].rows[0]), 'Shop c · ₹255');
  assert.equal(receiptsTitle(fold(run('b', 2, { status: 'queued', attempt: 0 }), run('a', 1))[0].rows), 'Reading 2 receipts, 1 done');
  assert.equal(receiptsTitle(fold(run('b', 2, { status: 'dead' }), run('a', 1))[0].rows), '1 of 2 receipts needs attention');
});

await test('a day of finished bills folds into one row; one that needs you or is being read stays out', () => {
  const at = (n: number) => new Date(2026, 11, 31, 10, n).toISOString();
  const run = (id: string, n: number, status: NonNullable<JobSummary['receipt']>['status'], over: Partial<JobSummary> = {}) =>
    buildRun({ rootId: id, jobs: [{ ...job(id, 'receipt.read', undefined, { receipt: { status }, ...over }), createdAt: at(n) }] })!;
  const four = [run('d', 9, 'removed'), run('c', 7, 'matched'), run('b', 6, 'matched'), run('a', 5, 'removed')];
  const merged = mergeBySource(four);
  assert.deepEqual(merged.map((r) => r.rows.length), [4]);
  assert.equal(billsTitle(merged[0].rows), '4 bills: 2 removed, 2 attached to payments');
  assert.equal(runTitle(merged[0], 0, 2), '4 bills: 2 removed, 2 attached to payments');
  assert.equal(billsTitle(four.slice(1, 3).flatMap((r) => r.rows)), '2 bills attached to payments');

  assert.equal(billsTitle(four.slice(0, 2).flatMap((r) => r.rows)), '2 bills: 1 removed, 1 attached to a payment');

  const own = [run('g', 12, 'waiting'), run('f', 11, 'reading', { status: 'running' }), run('e', 10, 'reading', { status: 'dead' })];
  assert.deepEqual(mergeBySource([...own, ...four]).map((r) => r.rows.length), [1, 1, 1, 4]);
});

await test('a kind of job nobody has named folds too, until one breaks', () => {
  const run = (id: string, type: string, over: Partial<JobSummary> = {}) => buildRun({ rootId: id, jobs: [job(id, type, undefined, over)] })!;
  const merged = mergeBySource([run('d', 'something.new'), run('c', 'something.new', { status: 'dead' }), run('b', 'something.else'), run('a', 'something.new')]);
  assert.deepEqual(merged.map((r) => r.rows.length), [2, 1, 1]);
  assert.equal(runTitle(merged[0], 0, 0), 'something.new, 2 times');
});

await test('a cleanup says what it cleared, not its job type', () => {
  const at = (id: string, hour: number, extra: Partial<JobSummary> = {}) =>
    job(id, 'jobs.prune', undefined, { createdAt: new Date(2026, 10, 8, hour).toISOString(), ...extra });
  const title = (...jobs: JobSummary[]) => {
    const runs = mergeBySource(jobs.map((one) => buildRun({ rootId: one.id, jobs: [one] })).filter((run): run is JobRun => run !== null));
    assert.equal(runs.length, 1);
    return runTitle(runs[0], 0, 0);
  };
  assert.equal(title(at('a', 5, { clearedJobs: 0 })), 'No old jobs to clear');
  assert.equal(title(at('a', 5, { clearedJobs: 1 })), '1 old job cleared');
  assert.equal(title(at('b', 17, { clearedJobs: 3 }), at('a', 5, { clearedJobs: 4 })), '7 old jobs cleared');
  assert.equal(title(at('a', 5)), 'Old jobs cleared');
  assert.equal(title(at('a', 5, { status: 'running' })), 'Clearing old jobs');
  assert.equal(cleanupTitle([row([at('a', 5, { status: 'dead' })])]), "Couldn't clear old jobs");
  assert.equal(cleanupReason(row([at('a', 5, { clearedJobs: 0 })])), 'No finished job was old enough to clear.');
});

finish();
