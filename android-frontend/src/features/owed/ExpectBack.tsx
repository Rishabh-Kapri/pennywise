import { useCanEdit } from '../sharing/useCanEdit';
import { useState } from 'react';
import { View } from 'react-native';
import { Undo2 } from 'lucide-react-native';
import { useAppDispatch } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { spacing } from '../../theme';
import { formatCurrency } from '../../utils/date';
import { fetchAllTransactions } from '../transactions/store/transactionSlice';
import { ExpectedForm } from './ExpectedForm';
import { ExpectedRow } from './ExpectedRow';
import { netCost, refundRoom, useExpectedPayments } from './useExpectedPayments';
import { WatchList } from './WatchRow';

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
      {h.list?.length ? (
        <WatchList>
          {h.list.map((e, index) => (
            <ExpectedRow key={e.id} e={e} h={h} index={index} inTransaction={cost > 0} />
          ))}
        </WatchList>
      ) : null}
      {canEdit && cost > 0 && h.list && !adding ? (
        <Button variant="ghost" size="sm" icon={Undo2} onPress={() => setAdding(true)}>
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
