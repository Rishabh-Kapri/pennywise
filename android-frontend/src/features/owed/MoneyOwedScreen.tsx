import { useCanEdit } from '../sharing/useCanEdit';
import { useRef, useState } from 'react';
import { Pressable, View } from 'react-native';
import { HandCoins, Plus, RefreshCw } from 'lucide-react-native';
import { useAppDispatch } from '../../app/hooks';
import { AppText, Caption } from '../../components/AppText';
import { CircleButton } from '../../components/Blocks';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { EmptyState } from '../../components/EmptyState';
import { Caret, Fold, useLingering } from '../../components/Motion';
import { Screen } from '../../components/Screen';
import { SkeletonList } from '../../components/Skeleton';
import { layout } from '../../components/layout';
import { StackHeader } from '../../components/StackHeader';
import { colors, spacing } from '../../theme';
import { formatCurrency } from '../../utils/date';
import { fetchAllTransactions } from '../transactions/store/transactionSlice';
import { ExpectedForm } from './ExpectedForm';
import { ExpectedRow } from './ExpectedRow';
import { inPlace, isOpen } from './owedText';
import { RefundNoticeRow } from './RefundNoticeRow';
import { totalOwed, useExpectedPayments, type ExpectedPayment } from './useExpectedPayments';
import { WatchList } from './WatchRow';

/** Refunds, reimbursements and money lent, until they arrive. */
export function MoneyOwedScreen() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const h = useExpectedPayments(undefined, () => void dispatch(fetchAllTransactions({})));
  const [adding, setAdding] = useState(false);
  const [past, setPast] = useState(false);
  const places = useRef(new Map<string, number>());
  // One just answered stays where it was, so it can be undone.
  const shown = (e: ExpectedPayment) => isOpen(e) || Boolean(h.answers[e.id]);
  const open = inPlace(places.current, h.list?.filter(shown) ?? []);
  const done = h.list?.filter((e) => !shown(e)) ?? [];
  // An answered notice and a removed entry fold away.
  const notices = useLingering(h.notices, (n) => n.id);
  const rows = useLingering(open, (e) => e.id);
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
      <Fold open={canEdit && adding}>
        <Card style={{ gap: spacing.md }}>
          <ExpectedForm key={String(adding)} busy={h.busy} onSave={h.create} onCancel={() => setAdding(false)} />
          <Caption>For a refund, open the purchase and choose “Expect money back”.</Caption>
        </Card>
      </Fold>
      {h.error ? (
        <Card style={{ gap: spacing.md }}>
          <AppText variant="caption" tone="danger">{h.error}</AppText>
          <Button size="sm" variant="secondary" icon={RefreshCw} onPress={h.retry}>Try again</Button>
        </Card>
      ) : null}
      {!h.list && !h.error ? <SkeletonList label="Loading the money you expect" rows={3} together /> : null}
      {h.list && rows.length === 0 && notices.length === 0 && !adding ? (
        <EmptyState
          icon={<HandCoins color={colors.primary} size={24} />}
          title="Nobody owes you anything"
          body="Refunds, reimbursements and money you lend show here until they arrive."
        />
      ) : null}
      {notices.length + rows.length > 0 ? (
        <WatchList>
          {notices.map(({ item, gone }, i) => (
            <Fold key={item.id} open={!gone}>
              <RefundNoticeRow n={item} h={h} index={i} />
            </Fold>
          ))}
          {rows.map(({ item, gone }, i) => (
            <Fold key={item.id} open={!gone}>
              <ExpectedRow e={item} h={h} index={notices.length + i} />
            </Fold>
          ))}
        </WatchList>
      ) : null}
      {done.length > 0 ? (
        <View style={{ gap: spacing.md }}>
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ expanded: past }}
            style={({ pressed }) => [layout.rowSm, pressed && layout.pressed]}
            onPress={() => setPast(!past)}
          >
            <Caret open={past} size={14} />
            <Caption weight="medium">{done.length} finished</Caption>
          </Pressable>
          <Fold open={past}>
            <WatchList>
              {done.map((e, i) => (
                <ExpectedRow key={e.id} e={e} h={h} index={i} />
              ))}
            </WatchList>
          </Fold>
        </View>
      ) : null}
    </Screen>
  );
}
