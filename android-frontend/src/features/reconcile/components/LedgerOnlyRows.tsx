import { layout } from '../../../components/layout';
import { View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { shortDay } from '../statementIdentity';
import type { StatementLedgerTxn } from '../types';
import { Amount, Empty, rowStyles } from './rowParts';

/** The account's transactions for the period that the statement doesn't have. */
export function LedgerOnlyRows({ transactions, accountName }: { transactions: StatementLedgerTxn[]; accountName?: string }) {
  if (transactions.length === 0)
    return <Empty title="Nothing extra" body="Every transaction in this period appears on the statement." />;
  return (
    <View style={layout.gapSm}>
      <Caption>
        In {accountName ?? 'this account'} for the statement's period but not on the statement. Each could be a duplicate, a
        pending charge, or filed under the wrong account.
      </Caption>
      {transactions.map((t) => (
        <LedgerRow key={t.id} txn={t} />
      ))}
    </View>
  );
}

function LedgerRow({ txn }: { txn: StatementLedgerTxn }) {
  return (
    <Card style={rowStyles.rowCard}>
      <View style={rowStyles.rowTop}>
        <View style={layout.grow}>
          <AppText weight="medium" numberOfLines={1}>
            {txn.payeeName || txn.note || 'Transaction'}
          </AppText>
          <Caption numberOfLines={1}>
            {shortDay(txn.date)}
            {txn.categoryName ? ` · ${txn.categoryName}` : ''}
            {txn.status === 'UNAPPROVED' ? ' · unapproved' : ''}
          </Caption>
        </View>
        <Amount value={txn.amount} />
      </View>
    </Card>
  );
}
