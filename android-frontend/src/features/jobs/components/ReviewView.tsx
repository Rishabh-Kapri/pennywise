import { useCanEdit } from '../../sharing/useCanEdit';
import { useEffect, useState, type ReactNode } from 'react';
import { BackHandler, Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import Animated, { ZoomIn } from 'react-native-reanimated';
import { Check, ChevronRight, Mail, MailCheck, RefreshCw } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { Button } from '../../../components/Button';
import { IconTile } from '../../../components/IconTile';
import { Appear, Fold, useLingering } from '../../../components/Motion';
import { Screen } from '../../../components/Screen';
import { SkeletonList } from '../../../components/Skeleton';
import { StackHeader } from '../../../components/StackHeader';
import { colors, radii, spacing } from '../../../theme';
import { REASON_ICONS, SOURCE_ICONS } from '../icons';
import type { RerunOptions } from '../hooks/useRerunOptions';
import type { ReviewInbox } from '../hooks/useReviewInbox';
import { formatAgo } from '../jobText';
import { REASON_LABELS, reasonOf } from '../reviewForm';
import { groupByReason, messageAmount, messageTitle, type ReviewGroup } from '../reviewList';
import type { InboundMessage } from '../types';
import { BulkBar } from './BulkBar';


/** Room under the list for the bulk bar, on top of what Screen already leaves. */
const BULK_BAR_SPACE = 130;

/** Why it stopped when the group's name doesn't say enough, else where and when it came from. */
function detail(message: InboundMessage): string {
  const reason = reasonOf(message);
  if (
    (reason === 'step_failed' || reason === 'possible_duplicate' || reason === 'foreign_currency' ||
      reason === 'unverified_sender' || reason === 'other') &&
    message.reason
  )
    return message.reason;
  return [message.review?.entities?.account, formatAgo(message.reportedAt)].filter(Boolean).join(' · ');
}

function ReviewRow({
  message,
  divider,
  selected,
  onPress,
  onLongPress
}: {
  message: InboundMessage;
  divider: boolean;
  /** undefined when not selecting */
  selected?: boolean;
  onPress: () => void;
  onLongPress?: () => void;
}) {
  const Icon = SOURCE_ICONS[message.source] ?? Mail;
  const selecting = selected !== undefined;
  const amount = messageAmount(message);
  return (
    <Pressable
      accessibilityRole={selecting ? 'checkbox' : 'button'}
      accessibilityState={selecting ? { checked: selected } : undefined}
      style={({ pressed }) => [styles.row, divider && layout.dividerTop, pressed && layout.pressed]}
      onPress={onPress}
      onLongPress={onLongPress}
    >
      {selecting ? (
        <View style={[styles.tile, styles.box, selected && styles.boxOn]}>
          {selected ? (
            <Animated.View entering={ZoomIn.duration(160)}>
              <Check size={18} color={colors.onPrimary} />
            </Animated.View>
          ) : null}
        </View>
      ) : (
        <IconTile size={36} tone="neutral">
          <Icon size={17} color={colors.text} />
        </IconTile>
      )}
      <View style={layout.grow}>
        <AppText weight="medium" numberOfLines={1}>{messageTitle(message)}</AppText>
        <Caption numberOfLines={2}>{detail(message)}</Caption>
      </View>
      {amount ? <AppText weight="medium" tabular>{amount}</AppText> : null}
      {selecting ? null : <ChevronRight size={16} color={colors.faint} />}
    </Pressable>
  );
}

/** Every message waiting for a person, grouped by why it stopped. */
export function ReviewView({
  tabs,
  inbox,
  groups,
  options,
  onOpen
}: {
  tabs: ReactNode;
  inbox: ReviewInbox;
  groups: ReviewGroup[];
  options: RerunOptions;
  onOpen: (message: InboundMessage) => void;
}) {
  const { items, count, loaded, error, reload, settle } = inbox;
  const [refreshing, setRefreshing] = useState(false);
  /** null when not selecting */
  const [picked, setPicked] = useState<Set<string> | null>(null);
  const canEdit = useCanEdit();
  const selecting = canEdit && picked !== null;
  const chosen = picked ? groups.flatMap((group) => group.messages).filter((message) => picked.has(message.id)) : [];

  // A settled message folds away, and its group with the last one.
  const lingering = useLingering(items, (message) => message.id);
  const gone = new Set(lingering.filter((entry) => entry.gone).map((entry) => entry.item.id));
  const shownGroups = groupByReason(lingering.map((entry) => entry.item)).map(({ reason, messages }) => ({
    reason,
    messages,
    waiting: messages.filter((message) => !gone.has(message.id))
  }));

  // Back leaves selecting before it leaves the screen.
  useEffect(() => {
    if (!selecting) return;
    const subscription = BackHandler.addEventListener('hardwareBackPress', () => {
      setPicked(null);
      return true;
    });
    return () => subscription.remove();
  }, [selecting]);

  const refresh = async () => {
    setRefreshing(true);
    await reload();
    setRefreshing(false);
  };

  const toggle = (messages: InboundMessage[], on: boolean) =>
    setPicked((current) => {
      const next = new Set(current);
      for (const message of messages) {
        if (on) next.add(message.id);
        else next.delete(message.id);
      }
      return next;
    });

  const settled = (done: InboundMessage[]) => {
    settle(done);
    // Read now, not when the run began: the selection can change while it goes on.
    setPicked((current) => {
      if (!current) return null;
      const left = [...current].filter((id) => !done.some((message) => message.id === id));
      return left.length > 0 ? new Set(left) : null;
    });
    void reload();
  };

  return (
    <View style={layout.grow}>
      <Screen
        style={layout.gapLg}
        refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
      >
        <StackHeader
          title={selecting ? `${chosen.length} selected` : 'Jobs'}
          right={
            canEdit && items.length > 0 ? (
              <Pressable accessibilityRole="button" hitSlop={10} onPress={() => setPicked(selecting ? null : new Set())}>
                <AppText weight="semibold" tone="primary">{selecting ? 'Done' : 'Select'}</AppText>
              </Pressable>
            ) : undefined
          }
        />
        {selecting ? null : tabs}

        {error ? (
          <Card style={layout.gapMd}>
            <AppText variant="caption" tone="danger">{error}</AppText>
            <Button size="sm" variant="secondary" icon={RefreshCw} busy={refreshing} onPress={() => void refresh()}>Try again</Button>
          </Card>
        ) : null}
        {!loaded && !error ? <SkeletonList label="Loading messages to review" rows={4} together /> : null}
        {loaded && lingering.length === 0 ? (
          <EmptyState
            icon={<MailCheck color={colors.primary} size={24} />}
            title="All caught up"
            body="Messages the pipeline isn't sure about wait here for you."
          />
        ) : null}
        {count > items.length && items.length > 0 ? (
          <Caption>The newest {items.length} of {count}.</Caption>
        ) : null}

        {shownGroups.map(({ reason, messages, waiting }, index) => {
          const ReasonIcon = REASON_ICONS[reason];
          const all = waiting.every((message) => picked?.has(message.id));
          return (
            <Fold key={reason} open={waiting.length > 0}>
            <Appear index={index} style={layout.gapSm}>
              <View style={styles.groupHead}>
                <ReasonIcon size={16} color={colors.warning} />
                <AppText weight="medium" style={layout.grow}>{REASON_LABELS[reason]}</AppText>
                {selecting ? (
                  <Pressable accessibilityRole="button" hitSlop={10} onPress={() => toggle(waiting, !all)}>
                    <AppText variant="caption" weight="semibold" tone="primary">{all ? 'Clear group' : 'Select group'}</AppText>
                  </Pressable>
                ) : (
                  <Caption tabular>{waiting.length}</Caption>
                )}
              </View>
              <Card style={layout.padYXs}>
                {messages.map((message, row) => (
                  <Fold key={message.id} open={!gone.has(message.id)}>
                    <ReviewRow
                      message={message}
                      divider={row > 0}
                      selected={selecting ? picked.has(message.id) : undefined}
                      onPress={() => (selecting ? toggle([message], !picked.has(message.id)) : onOpen(message))}
                      onLongPress={canEdit ? () => toggle([message], true) : undefined}
                    />
                  </Fold>
                ))}
              </Card>
            </Appear>
            </Fold>
          );
        })}
        {selecting ? <View style={{ height: BULK_BAR_SPACE }} /> : null}
      </Screen>
      {selecting ? <BulkBar messages={chosen} options={options} onSettled={settled} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  groupHead: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm, paddingHorizontal: spacing.xs },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md, minHeight: 58, paddingVertical: 10 },
  tile: { width: 36, height: 36, borderRadius: radii.sm, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surfaceStrong },
  box: { backgroundColor: 'transparent', borderWidth: 1.5, borderColor: colors.faint },
  boxOn: { backgroundColor: colors.primary, borderColor: colors.primary }
});
