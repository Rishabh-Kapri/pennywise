import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { CheckCircle2, Link2, ReceiptText, X } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { TextAction } from '../../jobs/components/ReviewParts';
import { billText, type Bill } from '../bill';
import type { Bills } from '../hooks/useBills';
import { FinishBillSheet } from './FinishBillSheet';

const ICONS = { waiting: ReceiptText, added: CheckCircle2, matched: Link2 };

/** Bills being read, waiting to be finished, or just added. */
export function BillList({ bills, onOpen }: { bills: Bills; onOpen: (transactionId: string) => void }) {
  const [finishing, setFinishing] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const open = bills.bills.find((bill) => bill.id === finishing && bill.status === 'waiting');
  if (!bills.bills.length) return null;

  const run = async (work: Promise<boolean>) => {
    setBusy(true);
    await work;
    setBusy(false);
  };

  const row = (bill: Bill, index: number) => {
    const { title, detail } = billText(bill);
    const Icon = bill.status === 'reading' ? null : ICONS[bill.status];
    return (
      <View key={bill.id} style={[styles.row, index > 0 && styles.divider]}>
        <View style={styles.top}>
          {Icon ? <Icon size={18} color={colors.muted} /> : <ActivityIndicator size="small" color={colors.primary} />}
          <View style={layout.growTight}>
            <AppText weight="medium">{title}</AppText>
            {detail ? <Caption>{detail}</Caption> : null}
          </View>
          {bill.transaction ? (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={`Clear ${title}`}
              hitSlop={10}
              disabled={busy}
              onPress={() => void run(bills.clear(bill.id))}
            >
              <X size={16} color={colors.faint} />
            </Pressable>
          ) : null}
        </View>
        {bill.status === 'reading' ? null : (
          <View style={styles.actions}>
            {bill.status === 'waiting' ? <TextAction onPress={() => setFinishing(bill.id)}>Finish</TextAction> : null}
            {bill.transaction ? <TextAction onPress={() => onOpen(bill.transaction!.id)}>View</TextAction> : null}
            {bill.status === 'matched' ? (
              <TextAction disabled={busy} onPress={() => void run(bills.separate(bill.id))}>Not this payment</TextAction>
            ) : null}
          </View>
        )}
      </View>
    );
  };

  return (
    <View style={styles.card}>
      {bills.bills.map(row)}
      {open ? <FinishBillSheet key={open.id} bill={open} bills={bills} onClose={() => setFinishing(null)} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  card: { paddingHorizontal: spacing.lg, borderRadius: radii.lg, backgroundColor: colors.surface },
  row: { paddingTop: spacing.md, paddingBottom: spacing.xs },
  divider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderLight },
  top: { flexDirection: 'row', alignItems: 'flex-start', gap: spacing.md, paddingBottom: spacing.xs },
  actions: { flexDirection: 'row' }
});
