import assert from 'node:assert/strict';
import { configureStore } from '@reduxjs/toolkit';
import { test, finish } from './harness.mts';
import { apiClient } from '../src/utils/api.ts';
import accounts from '../src/features/accounts/store/accountSlice.ts';
import { refreshAfterUndo } from '../src/features/budget/refreshAfterUndo.ts';

await test('undo reloads account balances and transactions with the budget', async () => {
  const requested: string[] = [];
  apiClient.get = (async (path: string) => {
    requested.push(path.split('?')[0]);
    return path === 'accounts' ? [{ id: 'a', name: 'Checking', balance: 750 }] : [];
  }) as never;
  const store = configureStore({ reducer: { accounts } });

  refreshAfterUndo(store.dispatch as never, '2026-12');
  await new Promise((resolve) => setTimeout(resolve, 0));

  assert.deepEqual(requested.sort(), ['accounts', 'categories/inflow', 'category-groups', 'transactions/normalized']);
  assert.equal(store.getState().accounts.allAccounts[0].balance, 750);
});

finish();
