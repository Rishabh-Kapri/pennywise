import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { answeredText, basisText, learnedSections, placeText, questionText, type Learned } from '../src/features/memory/learned.ts';

const learned = (over: Partial<Learned>, ...places: string[]): Learned => ({
  id: '1', kind: 'merchant', name: 'Amazon', state: 'settled', private: false, updatedAt: '',
  places: places.map((name) => ({ categoryId: name, name, answers: 1 })), ...over,
});

await test('says where something goes, or that it is not settled', async () => {
  assert.equal(placeText(learned({}, 'Shopping')), 'Shopping');
  assert.equal(placeText(learned({ state: 'depends' })), 'Depends on the payment');
  assert.equal(placeText(learned({ state: 'open' }, 'Shopping', 'Groceries', 'Home')), 'Not settled: Shopping, Groceries or Home');
  assert.equal(placeText(learned({ state: 'open' }, 'Shopping')), 'Shopping, or it depends');
});

await test('says what it rests on, and who sees it', async () => {
  assert.equal(basisText(learned({ merchant: 'AMAZON' }, 'Shopping')), 'from 1 choice');
  assert.equal(basisText(learned({ merchant: 'AMZN MKTP', private: true }, 'A', 'B')), 'AMZN MKTP at the bank · from 2 choices · only you see this');
  assert.equal(basisText(learned({ kind: 'preference' })), '');
});

await test('groups by kind, unsettled first, and searches names, bank names and categories', async () => {
  const all = [
    learned({ id: 'b', name: 'Zepto', merchant: 'KIRANAKART' }, 'Groceries'),
    learned({ id: 'a', name: 'amazon' }, 'Shopping'),
    learned({ id: 'c', name: 'Uber', state: 'open' }, 'Travel', 'Work'),
    learned({ id: 'd', kind: 'category', name: 'atta' }, 'Groceries'),
  ];
  const ids = (search?: string) => learnedSections(all, search).map((s) => [s.title, s.items.map((i) => i.id).join('')]);
  assert.deepEqual(ids(), [['Who you pay', 'cab'], ['What you buy', 'd']]);
  assert.deepEqual(ids(' GROC'), [['Who you pay', 'b'], ['What you buy', 'd']]);
  assert.deepEqual(ids('kirana'), [['Who you pay', 'b']]);
  assert.deepEqual(ids('nope'), []);
});

await test('asks and confirms in the names of the payment', async () => {
  const q = { payee: 'Amazon', usual: 'Shopping', chosen: 'Gifts' };
  assert.equal(questionText(q), 'Amazon usually goes in Shopping. You put this one in Gifts.');
  assert.equal(answeredText(q, 'once'), 'Amazon still goes in Shopping.');
  assert.equal(answeredText(q, 'always'), 'Amazon goes in Gifts from now on.');
});

await test('the web and Android apps carry the same rules', async () => {
  const read = (app: string) => readFileSync(new URL(`../../${app}/src/features/memory/learned.ts`, import.meta.url), 'utf8');
  assert.equal(read('react-frontend'), read('android-frontend'));
});

finish();
