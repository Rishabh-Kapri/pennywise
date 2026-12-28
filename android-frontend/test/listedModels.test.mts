import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { describeLimits, describeListed, findListed, limitFields, limitsProblem, sameLimits, toLimits } from '../src/features/ai/listedModels.ts';

const claude = {
  slug: 'anthropic/claude-haiku-5.5', name: 'Anthropic: Claude Haiku 5.5', tools: true, images: true, contextTokens: 1_050_000,
  priceInputPerMTokMicros: 1_000_000, priceOutputPerMTokMicros: 5_000_000
};
const plain = { slug: 'tiny/no-tools', tools: false, chatOnly: true, priceInputPerMTokMicros: 0, priceOutputPerMTokMicros: 0 };
const unknown = { slug: 'old:1b' };

await test('search matches every word, and models without tools are left out at first', async () => {
  const all = [claude, plain, unknown];
  assert.deepEqual(findListed(all, '', false), [claude, unknown]);
  assert.deepEqual(findListed(all, '', true), all);
  assert.deepEqual(findListed(all, 'haiku ANTHROPIC', false), [claude]);
});

await test('a row says what is known', async () => {
  assert.equal(describeListed(claude), '$1 in / $5 out per 1M · 1.05M context · reads pictures');
  assert.equal(describeListed(plain), "free · can't run the assistant · chat only, not bank messages");
  assert.equal(describeListed(unknown), '');
});

await test('limits are off until typed', async () => {
  assert.deepEqual(toLimits(limitFields()), { maxOutputTokens: undefined, contextWindow: undefined });
  assert.equal(limitsProblem({ reply: '', context: '' }), '');
  assert.equal(limitsProblem({ reply: '4096', context: '32768' }), '');
  for (const reply of ['0', '-1', '1.5', 'many', '1e3']) assert.notEqual(limitsProblem({ reply, context: '' }), '', reply);
  assert.notEqual(limitsProblem({ reply: '', context: '4096' }), '');
  assert.ok(sameLimits({}, toLimits({ reply: ' ', context: '' })));
  assert.equal(describeLimits({ maxOutputTokens: 4000, contextWindow: 32768 }), 'replies up to 4000 tokens · 33K context');
  assert.equal(describeLimits({}), '');
});

await test('both apps share the file', async () => {
  const read = (path: string) => readFileSync(new URL(`../../${path}/listedModels.ts`, import.meta.url), 'utf8');
  assert.equal(read('android-frontend/src/features/ai'), read('react-frontend/src/features/onboarding'));
});

finish();
