import { ActivityIndicator, Pressable, StyleSheet } from 'react-native';
import { ArrowLeftRight } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { InitialAvatar } from '../../../components/InitialAvatar';
import { colors, radii } from '../../../theme';
import { formatCurrency, formatMonthName, formatRelativeDay, todayKey } from '../../../utils/date';
import { amountIn } from '../../transactions/amount';
import { TransactionLine } from '../../transactions/components/TransactionLine';
import type { Transaction } from '../../transactions/types';

interface Props {
  categoryId: string;
  transactions: Transaction[] | null;
  month: string;
  onOpen: (txn: Transaction) => void;
}

export function CategoryTransactions({ categoryId, transactions, month, onOpen }: Props) {
  const row = (txn: Transaction) => {
    const { net, whole } = amountIn(txn, [categoryId]);
    const transfer = Boolean(txn.transferAccountId);
    const name = txn.payeeName || 'Unknown payee';
    const review = txn.status === 'UNAPPROVED';
    const detail = [txn.accountName, whole !== undefined && `part of ${formatCurrency(Math.abs(whole))}`, txn.note];
    return (
      <Pressable
        key={txn.id}
        style={({ pressed }) => [styles.row, pressed && layout.pressed]}
        onPress={() => onOpen(txn)}
      >
        <TransactionLine
          icon={transfer ? <ArrowLeftRight size={18} color={colors.muted} /> : <InitialAvatar name={name} size={32} />}
          radius={12}
          name={name}
          detail={detail.filter(Boolean).join(' · ')}
          net={net}
          transfer={transfer}
        >
          <AppText variant="caption" tone={review ? 'primary' : 'faint'}>
            {review ? 'Needs review' : formatRelativeDay(txn.date, todayKey())}
          </AppText>
        </TransactionLine>
      </Pressable>
    );
  };

  return (
    <Card style={styles.card}>
      {transactions?.map(row) ?? <ActivityIndicator color={colors.primary} />}
      {transactions?.length === 0 ? (
        <AppText variant="caption" tone="faint">
          Nothing in {formatMonthName(month)} yet.
        </AppText>
      ) : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: 10
  },
  row: {
    borderRadius: radii.md,
    borderWidth: 1,
    borderColor: colors.border
  }
});
