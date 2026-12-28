import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { ChoiceChips } from '../../components/Form';
import { spacing } from '../../theme';
import { formatCurrency, formatDayMonthYear } from '../../utils/date';
import { EditOnly } from '../sharing/EditOnly';
import type { ExpectedPayments, RefundNotice } from './useExpectedPayments';

const NONE = 'none';

/** A refund a shop wrote about: which payment it's for, and whether to expect it. */
export function RefundNoticeCard({ n, h }: { n: RefundNotice; h: ExpectedPayments }) {
  const [picked, setPicked] = useState(n.likely ?? '');
  // With nothing to choose from there is nothing to ask.
  const purchase = n.purchases.length ? picked : NONE;
  return (
    <Card style={styles.block}>
      <View style={styles.row}>
        <AppText weight="medium" style={styles.grow}>
          {n.party} says money is coming back
        </AppText>
        <AppText tabular>{formatCurrency(n.amount)}</AppText>
      </View>
      <AppText variant="caption" muted>
        From a message on {formatDayMonthYear(n.receivedOn)}
        {n.reference ? ` · Ref ${n.reference}` : ''}
        {n.dueDate ? ` · Expected by ${formatDayMonthYear(n.dueDate)}` : ''}
      </AppText>
      <EditOnly>
        <AppText variant="caption" muted>
          {n.purchases.length
            ? 'Which payment is it for?'
            : `No payment to ${n.party} of at least this much was found. You can still expect it.`}
        </AppText>
        {n.purchases.length ? (
          <ChoiceChips
            options={[
              ...n.purchases.map((p) => ({
                value: p.id,
                label: `${formatCurrency(-p.amount)} to ${p.payee || p.account} on ${formatDayMonthYear(p.date)}`
              })),
              { value: NONE, label: 'None of these' }
            ]}
            value={picked}
            onChange={setPicked}
          />
        ) : null}
        <Button size="sm" disabled={h.busy || !purchase} onPress={() => void h.acceptNotice(n, purchase === NONE ? '' : purchase)}>
          Expect it
        </Button>
        <Button size="sm" variant="ghost" disabled={h.busy} onPress={() => void h.dismissNotice(n)}>
          Dismiss
        </Button>
      </EditOnly>
    </Card>
  );
}

const styles = StyleSheet.create({
  block: { gap: spacing.md },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  grow: { flex: 1, minWidth: 0 }
});
