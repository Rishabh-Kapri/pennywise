import { useCanEdit } from '../sharing/useCanEdit';
import { useState } from 'react';
import { Plus } from 'lucide-react-native';
import { useAppDispatch } from '../../app/hooks';
import { AppText, Caption } from '../../components/AppText';
import { CircleButton } from '../../components/Blocks';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { Screen } from '../../components/Screen';
import { StackHeader } from '../../components/StackHeader';
import { colors, spacing } from '../../theme';
import { formatCurrency } from '../../utils/date';
import { fetchAllTransactions } from '../transactions/store/transactionSlice';
import { ExpectedCard, ExpectedForm } from './ExpectedCard';
import { RefundNoticeCard } from './RefundNoticeCard';
import { isOpen, totalOwed, useExpectedPayments } from './useExpectedPayments';

/** Refunds, reimbursements and money lent, until they arrive. */
export function MoneyOwedScreen() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const h = useExpectedPayments(undefined, () => void dispatch(fetchAllTransactions({})));
  const [adding, setAdding] = useState(false);
  const [past, setPast] = useState(false);
  const open = h.list?.filter(isOpen) ?? [];
  const done = h.list?.filter((e) => !isOpen(e)) ?? [];
  return (
    <Screen style={{ gap: spacing.lg }}>
      <StackHeader
        title="Money owed to me"
        right={canEdit && (
          <CircleButton label="Add money owed" size={38} onPress={() => setAdding(true)}>
            <Plus size={18} color={colors.text} />
          </CircleButton>
        )}
      />
      <Card style={{ gap: spacing.xs }}>
        <AppText variant="heading" tabular>
          {formatCurrency(totalOwed(open))}
        </AppText>
        <Caption>Not counted in your balances or Ready to Assign until it arrives.</Caption>
      </Card>
      {canEdit && adding ? (
        <Card style={{ gap: spacing.md }}>
          <ExpectedForm busy={h.busy} onSave={h.create} onCancel={() => setAdding(false)} />
          <Caption>For a refund, open the purchase and choose “Expect money back”.</Caption>
        </Card>
      ) : null}
      {h.error ? (
        <Button variant="ghost" onPress={h.retry}>
          {h.error + ' Retry'}
        </Button>
      ) : null}
      {h.notices.map((n) => (
        <RefundNoticeCard key={n.id} n={n} h={h} />
      ))}
      {h.list && open.length === 0 && h.notices.length === 0 && !adding ? <AppText muted>Nobody owes you anything right now.</AppText> : null}
      {open.map((e) => (
        <ExpectedCard key={e.id} e={e} h={h} />
      ))}
      {done.length ? (
        <Button variant="ghost" onPress={() => setPast(!past)}>
          {past ? 'Hide finished' : `Show ${done.length} finished`}
        </Button>
      ) : null}
      {past ? done.map((e) => <ExpectedCard key={e.id} e={e} h={h} />) : null}
    </Screen>
  );
}
