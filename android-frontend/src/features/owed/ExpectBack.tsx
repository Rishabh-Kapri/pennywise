import { useCanEdit } from '../sharing/useCanEdit';
import { useState } from 'react';
import { View } from 'react-native';
import { useAppDispatch } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { spacing } from '../../theme';
import { formatCurrency } from '../../utils/date';
import { fetchAllTransactions } from '../transactions/store/transactionSlice';
import { ExpectedCard, ExpectedForm } from './ExpectedCard';
import { netCost, refundRoom, useExpectedPayments } from './useExpectedPayments';

/** In a transaction's details: money expected back for it, or what it settles. */
export function ExpectBack({ id, amount, payee }: { id: string; amount: number; payee: string }) {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const h = useExpectedPayments(id, () => void dispatch(fetchAllTransactions({})));
  const [adding, setAdding] = useState(false);
  const cost = -amount;
  const refundLimit = refundRoom(cost, id, h.list ?? []);
  const net = netCost(cost, h.list ?? []);
  if ((!canEdit || cost <= 0) && !h.list?.length) return null;
  return (
    <View style={{ gap: spacing.sm }}>
      {cost <= 0 ? <AppText muted>Settles</AppText> : null}
      {cost > 0 && net < cost ? (
        <AppText>
          {formatCurrency(net)} after {formatCurrency(cost - net)} back
        </AppText>
      ) : null}
      {canEdit && adding ? (
        <Card>
          <ExpectedForm
            from={{ party: payee, amount: refundLimit }}
            transactionId={id}
            max={cost}
            refundLimit={refundLimit}
            busy={h.busy}
            onSave={h.create}
            onCancel={() => setAdding(false)}
          />
        </Card>
      ) : null}
      {h.list?.map((e) => (
        <ExpectedCard key={e.id} e={e} h={h} inTransaction={cost > 0} />
      ))}
      {canEdit && cost > 0 && h.list && !adding ? (
        <Button variant="ghost" size="sm" onPress={() => setAdding(true)}>
          Expect money back
        </Button>
      ) : null}
      {h.error ? (
        <Button variant="ghost" size="sm" onPress={h.retry}>
          {h.error + ' Retry'}
        </Button>
      ) : null}
    </View>
  );
}
