import assert from 'node:assert/strict';
import { configureStore } from '@reduxjs/toolkit';
import { test, finish } from './harness.mts';
import { ApiError, apiClient } from '../src/utils/api.ts';
import payees, { savePayeeRule } from '../src/features/payees/store/payeeSlice.ts';

const input = { ruleId: 'r', originalPayeeId: 'p', payeeId: 'p', matchString: 'NEW', matchType: 'EXACT', categoryId: '' } as const;

const save = async (status: number) => {
  const requested: string[] = [];
  apiClient.get = (async (path: string) => {
    requested.push(path);
    return [];
  }) as never;
  apiClient.patch = (async () => {
    throw new ApiError('refused', status);
  }) as never;
  const store = configureStore({ reducer: { payees } });
  await assert.rejects(store.dispatch(savePayeeRule(input)).unwrap(), { message: 'refused' });
  return requested.sort();
};

await test('saving a rule deleted elsewhere fails with the reason and reloads the rules', async () => {
  assert.deepEqual(await save(404), ['payees', 'payees/rules', 'payees/stats']);
});

await test('another failure leaves the list alone', async () => {
  assert.deepEqual(await save(409), []);
});

finish();
