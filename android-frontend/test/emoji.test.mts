import assert from 'node:assert';
import { finish, test } from './harness.mts';
import { initialOf, leadingEmoji } from '../src/utils/emoji.ts';

await test('a name starting with an emoji gives the whole emoji', async () => {
  assert.equal(leadingEmoji('🍔 Food'), '🍔');
  assert.equal(leadingEmoji('  🏠Rent'), '🏠');
  assert.equal(leadingEmoji('☕️ Coffee'), '☕️');
  assert.equal(leadingEmoji('👍🏽 Tips'), '👍🏽');
  assert.equal(leadingEmoji('👨‍👩‍👧 Family'), '👨‍👩‍👧');
  assert.equal(leadingEmoji('🇮🇳 Travel'), '🇮🇳');
  assert.equal(leadingEmoji('✈️ Flights'), '✈️');
});

await test('a plain name has no emoji and keeps its first letter', async () => {
  assert.equal(leadingEmoji('Groceries'), null);
  assert.equal(leadingEmoji(''), null);
  assert.equal(leadingEmoji('₹ Cash'), null);
  assert.equal(initialOf('groceries'), 'G');
  assert.equal(initialOf(''), '?');
});

finish();
