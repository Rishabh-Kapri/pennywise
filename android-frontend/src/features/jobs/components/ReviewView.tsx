import { useCanEdit } from '../../sharing/useCanEdit';
import { useEffect, useState, type ReactNode } from 'react';
import { BackHandler, Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { Check, Code, Inbox, Mail, MessageSquareText } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import { colors, spacing } from '../../../theme';
import type { RerunOptions } from '../hooks/useRerunOptions';
import type { ReviewInbox } from '../hooks/useReviewInbox';
import { formatAgo } from '../jobText';
import { REASON_LABELS, reasonOf } from '../reviewForm';
import { messageAmount, messageTitle, type ReviewGroup } from '../reviewList';
import type { InboundMessage } from '../types';
import { BulkBar } from './BulkBar';

const SOURCE_ICONS: Record<string, typeof Mail> = { email: Mail, sms: MessageSquareText, api: Code };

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
      style={({ pressed }) => [styles.row, divider && styles.divider, pressed && styles.pressed]}
      onPress={onPress}
      onLongPress={onLongPress}
    >
      {selecting ? (
        <View style={[styles.tile, styles.box, selected && styles.boxOn]}>
          {selected ? <Check size={18} color={colors.onPrimary} /> : null}
        </View>
      ) : (
        <View style={styles.tile}>
          <Icon size={16} color={colors.muted} />
        </View>
      )}
      <View style={styles.flex}>
        <AppText weight="medium" numberOfLines={1}>{messageTitle(message)}</AppText>
        <AppText variant="caption" muted numberOfLines={2}>{detail(message)}</AppText>
      </View>
      {amount ? <AppText weight="semibold" tabular>{amount}</AppText> : null}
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
    <View style={styles.flex}>
      <Screen
        style={styles.screen}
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
          <Pressable accessibilityRole="button" onPress={() => void refresh()}>
            <Card>
              <AppText variant="caption" tone="danger">{error}. Tap to try again.</AppText>
            </Card>
          </Pressable>
        ) : null}
        {!loaded && !error ? <AppText variant="caption" muted>Loading…</AppText> : null}
        {loaded && items.length === 0 ? (
          <EmptyState
            icon={<Inbox color={colors.faint} size={24} />}
            title="Nothing to review"
            body="Messages the pipeline isn't sure about wait here for you."
          />
        ) : null}
        {count > items.length && items.length > 0 ? (
          <AppText variant="caption" muted>The newest {items.length} of {count}.</AppText>
        ) : null}

        {groups.map(({ reason, messages }) => {
          const all = messages.every((message) => picked?.has(message.id));
          return (
            <View key={reason} style={styles.group}>
              <View style={styles.groupHead}>
                <AppText weight="semibold" style={styles.flex}>{REASON_LABELS[reason]}</AppText>
                {selecting ? (
                  <Pressable accessibilityRole="button" hitSlop={10} onPress={() => toggle(messages, !all)}>
                    <AppText variant="caption" weight="semibold" tone="primary">{all ? 'Clear group' : 'Select group'}</AppText>
                  </Pressable>
                ) : (
                  <AppText variant="caption" muted tabular>{messages.length}</AppText>
                )}
              </View>
              <Card style={styles.card}>
                {messages.map((message, index) => (
                  <ReviewRow
                    key={message.id}
                    message={message}
                    divider={index > 0}
                    selected={selecting ? picked.has(message.id) : undefined}
                    onPress={() => (selecting ? toggle([message], !picked.has(message.id)) : onOpen(message))}
                    onLongPress={canEdit ? () => toggle([message], true) : undefined}
                  />
                ))}
              </Card>
            </View>
          );
        })}
        {selecting ? <View style={{ height: BULK_BAR_SPACE }} /> : null}
      </Screen>
      {selecting ? <BulkBar messages={chosen} options={options} onSettled={settled} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, minWidth: 0 },
  screen: { gap: spacing.md },
  pressed: { opacity: 0.7 },
  group: { gap: spacing.sm },
  groupHead: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm, paddingHorizontal: spacing.xs },
  card: { paddingVertical: spacing.xs },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md, paddingVertical: 10 },
  divider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border },
  tile: { width: 34, height: 34, borderRadius: 11, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surfaceStrong },
  box: { backgroundColor: 'transparent', borderWidth: 1.5, borderColor: colors.faint },
  boxOn: { backgroundColor: colors.primary, borderColor: colors.primary }
});
