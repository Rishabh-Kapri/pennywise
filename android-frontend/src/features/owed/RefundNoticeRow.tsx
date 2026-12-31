import { useState } from 'react';
import { View } from 'react-native';
import { Check, Undo2 } from 'lucide-react-native';
import { Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { ChoiceChips } from '../../components/Form';
import { layout } from '../../components/layout';
import { colors } from '../../theme';
import { formatCurrency, formatDayMonthYear } from '../../utils/date';
import { readableDay } from '../../utils/day';
import { useCanEdit } from '../sharing/useCanEdit';
import type { ExpectedPayments, RefundNotice } from './useExpectedPayments';
import { WatchRow } from './WatchRow';

const NONE = 'none';

/** A refund a shop wrote about: which payment it's for, and whether to expect it. */
export function RefundNoticeRow({ n, h, index }: { n: RefundNotice; h: ExpectedPayments; index: number }) {
  const canEdit = useCanEdit();
  const [picked, setPicked] = useState(n.likely ?? '');
  // With nothing to choose from there is nothing to ask.
  const purchase = n.purchases.length ? picked : NONE;
  const text = [
    `${formatCurrency(n.amount)}, from a message on ${readableDay(n.receivedOn)}.`,
    n.dueDate && `Due by ${readableDay(n.dueDate)}.`,
    n.reference && `Ref ${n.reference}.`
  ]
    .filter(Boolean)
    .join(' ');
  return (
    <WatchRow
      index={index}
      icon={Undo2}
      title={`${n.party} says a refund is coming`}
      text={text}
      asks
      answer={
        canEdit ? (
          <>
            <Caption>
              {n.purchases.length
                ? 'Which payment is it for?'
                : `No payment to ${n.party} of at least this much was found. You can still expect it.`}
            </Caption>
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
            <View style={layout.wrap}>
              <Button size="sm" icon={Check} disabled={h.busy || !purchase} onPress={() => void h.acceptNotice(n, purchase === NONE ? '' : purchase)}>
                Expect it
              </Button>
              <Button size="sm" variant="secondary" style={{ backgroundColor: colors.surfaceTertiary }} disabled={h.busy} onPress={() => void h.dismissNotice(n)}>Dismiss</Button>
            </View>
          </>
        ) : undefined
      }
    />
  );
}
