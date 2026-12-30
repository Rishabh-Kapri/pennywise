import assert from 'node:assert/strict';
import { finish, test } from './harness.mts';
import { payablePayees } from '../src/features/payees/payeeUtils.ts';
import type { Account } from '../src/features/accounts/types.ts';

const account = (id: string, closed: boolean) => ({ id, closed }) as Account;

await test('a payment is not offered a transfer to a closed account', () => {
  const payees = [
    { id: 'shop', name: 'Corner shop' },
    { id: 'to-open', name: 'Transfer : Everyday wallet', transferAccountId: 'open' },
    { id: 'to-closed', name: 'Transfer : Retired wallet', transferAccountId: 'closed' },
  ];
  const offered = payablePayees(payees, [account('open', false), account('closed', true)]);
  assert.deepEqual(offered.map((payee) => payee.id), ['shop', 'to-open']);
});

finish();
