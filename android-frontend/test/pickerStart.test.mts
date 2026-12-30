import assert from 'node:assert/strict';
import { finish, test } from './harness.mts';
import { pickerStart } from '../src/components/pickerStart.ts';

const rows = (count: number) => Array.from({ length: count }, () => 52);

await test('a list that fits starts at the top, so no row is left blank', () => {
  assert.equal(pickerStart(rows(5), 4, 600), undefined);
  assert.equal(pickerStart(rows(11), 10, 600), undefined);
});

await test('a long list opens on the current choice', () => {
  assert.equal(pickerStart(rows(100), 50, 600), 48);
  assert.equal(pickerStart(rows(100), 1, 600), undefined);
  assert.equal(pickerStart(rows(100), -1, 600), undefined, 'nothing chosen');
});

await test('near the end it starts where the last rows fill the list', () => {
  const start = pickerStart(rows(100), 99, 600) ?? 0;
  assert.ok(start * 52 <= 100 * 52 - 600, 'the list can scroll there');
  assert.ok((start + 1) * 52 + 600 > 100 * 52 - 52, 'and the choice is in view');
});

finish();
