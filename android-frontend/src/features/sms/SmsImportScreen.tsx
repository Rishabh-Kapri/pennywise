import { memo, useCallback, useEffect, useMemo, useState } from 'react';
import { FlatList, Linking, Pressable, StyleSheet, TextInput, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { MessageSquare, Search, Square, SquareCheck, X } from 'lucide-react-native';
import { useAppSelector } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { EmptyState } from '../../components/EmptyState';
import { ChoiceChips, ErrorNote, PillButton } from '../../components/Form';
import { Screen } from '../../components/Screen';
import { StackHeader } from '../../components/StackHeader';
import type { RootStackParamList } from '../../navigation/types';
import { colors, radii, spacing } from '../../theme';
import { useHoldUpdates } from '../../utils/autoUpdate';
import { formatRelativeDay, todayKey } from '../../utils/date';
import { errorMessage } from '../../utils/errors';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { looksLikePayment, sendPicked, type InboxSms } from './smsImport';
import { readInbox, SMS_READ_LIMIT, type Inbox } from './smsInbox';

const PERIODS = [
  { value: '7', label: '7 days' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' }
] as const;
type Period = (typeof PERIODS)[number]['value'];

const KINDS = [
  { value: 'payments', label: 'Payments and bills' },
  { value: 'all', label: 'All messages' }
] as const;
type Kind = (typeof KINDS)[number]['value'];

const plural = (count: number) => `${count} message${count === 1 ? '' : 's'}`;

/** "Yesterday, 4:05 pm" in the phone's time. */
function when(receivedAt: string): string {
  const at = new Date(receivedAt);
  const hour = at.getHours();
  const time = `${hour % 12 || 12}:${String(at.getMinutes()).padStart(2, '0')} ${hour < 12 ? 'am' : 'pm'}`;
  return `${formatRelativeDay(todayKey(at))}, ${time}`;
}

const Row = memo(function Row({
  message,
  on,
  sent,
  disabled,
  onToggle
}: {
  message: InboxSms;
  on: boolean;
  sent: boolean;
  disabled: boolean;
  onToggle: (id: string) => void;
}) {
  return (
    <Pressable
      accessibilityRole="checkbox"
      accessibilityState={{ checked: on, disabled: disabled || sent }}
      disabled={disabled || sent}
      onPress={() => onToggle(message.id)}
      style={({ pressed }) => [styles.message, pressed && styles.pressed, sent && styles.sent]}
    >
      {on || sent ? (
        <SquareCheck size={20} color={sent ? colors.success : colors.primary} />
      ) : (
        <Square size={20} color={colors.faint} />
      )}
      <View style={styles.grow}>
        <View style={styles.messageTop}>
          <AppText weight="medium" numberOfLines={1} style={styles.grow}>
            {message.payload.sender}
          </AppText>
          <AppText variant="caption" muted>
            {sent ? 'Sent' : when(message.payload.receivedAt)}
          </AppText>
        </View>
        <AppText variant="caption" muted numberOfLines={on ? undefined : 3}>
          {message.payload.body}
        </AppText>
      </View>
    </Pressable>
  );
});

/** Settings → SMS → Import past messages: sends only the ones the user ticks. */
export function SmsImportScreen() {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const insets = useSafeAreaInsets();
  const budget = useAppSelector(selectSelectedBudget);
  const userId = useAppSelector((state) => state.auth.user?.id);
  const [days, setDays] = useState<Period>('30');
  const [kind, setKind] = useState<Kind>('payments');
  const [query, setQuery] = useState('');
  const [inbox, setInbox] = useState<Inbox | null>(null);
  const [loadError, setLoadError] = useState('');
  const [attempt, setAttempt] = useState(0);
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const [sent, setSent] = useState<ReadonlySet<string>>(new Set());
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const [result, setResult] = useState('');
  const [sendError, setSendError] = useState('');
  // A restart for an update would lose the ticks.
  useHoldUpdates();

  useEffect(() => {
    let current = true;
    setInbox(null);
    setLoadError('');
    readInbox(Number(days)).then(
      (read) => {
        if (!current) return;
        setInbox(read);
        // A shorter period drops the ticks it no longer shows.
        const ids = new Set(read.denied ? [] : read.messages.map((message) => message.id));
        setPicked((before) => new Set([...before].filter((id) => ids.has(id))));
      },
      (error: unknown) => current && setLoadError(errorMessage(error, "Couldn't read your messages."))
    );
    return () => {
      current = false;
    };
  }, [days, attempt]);

  const messages = useMemo(() => (inbox && !inbox.denied ? inbox.messages : []), [inbox]);
  const shown = useMemo(() => {
    const words = query.trim().toLowerCase();
    return messages.filter(
      ({ payload }) =>
        (kind === 'all' || looksLikePayment(payload.body)) &&
        (!words || payload.body.toLowerCase().includes(words) || payload.sender.toLowerCase().includes(words))
    );
  }, [messages, kind, query]);
  const open = shown.filter(({ id }) => !sent.has(id));
  const allPicked = open.length > 0 && open.every(({ id }) => picked.has(id));
  const hidden = picked.size - open.filter(({ id }) => picked.has(id)).length;

  const toggle = useCallback(
    (id: string) =>
      setPicked((before) => {
        const next = new Set(before);
        if (!next.delete(id)) next.add(id);
        return next;
      }),
    []
  );

  const toggleAll = () =>
    setPicked((before) => {
      const next = new Set(before);
      for (const { id } of open) {
        if (allPicked) next.delete(id);
        else next.add(id);
      }
      return next;
    });

  const send = async () => {
    if (!budget?.id || !userId) return;
    const chosen = messages.filter(({ id }) => picked.has(id));
    setResult('');
    setSendError('');
    setProgress({ done: 0, total: chosen.length });
    const outcome = await sendPicked(chosen, { userId, budgetId: budget.id }, (done) =>
      setProgress({ done, total: chosen.length })
    );
    setProgress(null);
    const done = new Set(outcome.sent);
    setSent((before) => new Set([...before, ...done]));
    setPicked((before) => new Set([...before].filter((id) => !done.has(id))));
    if (done.size > 0) {
      const had = outcome.duplicates;
      setResult(
        had === done.size
          ? `Pennywise already had ${done.size === 1 ? 'this message' : `all ${done.size} messages`}, so nothing was added twice.`
          : `Sent ${plural(done.size)}${had ? `, ${had} of which Pennywise already had` : ''}. New transactions appear as they're read.`
      );
    }
    if (outcome.error) {
      const left = chosen.length - done.size;
      setSendError(`${plural(left)} not sent, and still ticked. ${outcome.error}`);
    }
  };

  const sending = progress !== null;
  const canWrite = budget?.role === 'owner' || budget?.role === 'editor';

  const header = (
    <View style={styles.header}>
      <StackHeader title="Import past messages" subtitle={budget ? `Into ${budget.name}` : undefined} />
      <AppText variant="caption" muted>
        Only the messages you tick leave your phone. Messages from phone numbers are never listed or sent.
      </AppText>
      {/* A change of period reloads the list, so not while it's being sent. */}
      <View pointerEvents={sending ? 'none' : 'auto'} style={[styles.filters, sending && styles.sent]}>
        <ChoiceChips options={PERIODS} value={days} onChange={setDays} />
        <ChoiceChips options={KINDS} value={kind} onChange={setKind} />
      </View>
      <View style={styles.searchBox}>
        <Search size={17} color={colors.faint} />
        <TextInput
          value={query}
          onChangeText={setQuery}
          placeholder="Search sender or text"
          placeholderTextColor={colors.faint}
          accessibilityLabel="Search sender or text"
          autoCapitalize="none"
          autoCorrect={false}
          style={styles.searchInput}
        />
        {query ? (
          <Pressable hitSlop={8} accessibilityRole="button" accessibilityLabel="Clear search" onPress={() => setQuery('')}>
            <X size={16} color={colors.faint} />
          </Pressable>
        ) : null}
      </View>
      {result ? (
        <View style={styles.result}>
          <AppText variant="caption">{result}</AppText>
          <View style={styles.row}>
            <PillButton label="See progress" onPress={() => navigation.navigate('Jobs', { view: 'activity' })} />
          </View>
        </View>
      ) : null}
      {sendError ? <ErrorNote>{sendError}</ErrorNote> : null}
      {inbox && !inbox.denied && inbox.cut ? (
        <AppText variant="caption" muted>
          You have a lot of messages, so only the newest {SMS_READ_LIMIT} were checked.
        </AppText>
      ) : null}
      {open.length > 0 ? (
        <View style={styles.row}>
          <AppText variant="caption" muted style={styles.grow}>
            {plural(shown.length)}
          </AppText>
          <PillButton label={allPicked ? 'Clear these' : `Select all ${open.length}`} disabled={sending} onPress={toggleAll} />
        </View>
      ) : null}
    </View>
  );

  let empty;
  if (loadError) {
    empty = (
      <View style={styles.filters}>
        <ErrorNote>{loadError}</ErrorNote>
        <Button variant="secondary" onPress={() => setAttempt((n) => n + 1)}>
          Try again
        </Button>
      </View>
    );
  } else if (!inbox) {
    empty = (
      <AppText variant="caption" muted>
        Reading your messages…
      </AppText>
    );
  } else if (inbox.denied) {
    empty = (
      <View style={styles.filters}>
        <EmptyState
          icon={<MessageSquare size={24} color={colors.primary} />}
          title="Allow access to messages"
          body="Pennywise needs it to list your bank messages here. Nothing is sent until you choose."
        />
        <Button onPress={() => setAttempt((n) => n + 1)}>Allow access</Button>
        <Button variant="ghost" onPress={() => void Linking.openSettings()}>
          Open Android settings
        </Button>
      </View>
    );
  } else {
    empty = (
      <EmptyState
        icon={<MessageSquare size={24} color={colors.primary} />}
        title="No messages here"
        body={kind === 'payments' ? 'Try a longer period, or look through all messages.' : 'Try a longer period or another search.'}
      />
    );
  }

  return (
    <Screen scroll={false} style={styles.screen}>
      <FlatList
        data={shown}
        keyExtractor={(message) => message.id}
        renderItem={({ item }) => (
          <Row message={item} on={picked.has(item.id)} sent={sent.has(item.id)} disabled={sending} onToggle={toggle} />
        )}
        // An element, not a component, or the search box loses focus on each key.
        ListHeaderComponent={header}
        ListEmptyComponent={empty}
        ItemSeparatorComponent={Divider}
        keyboardShouldPersistTaps="handled"
        showsVerticalScrollIndicator={false}
        contentContainerStyle={styles.list}
      />
      {messages.length > 0 ? (
        <View style={[styles.footer, { paddingBottom: insets.bottom + spacing.md }]}>
          {hidden > 0 && !sending ? (
            <AppText variant="caption" muted style={styles.center}>
              Includes {hidden} not shown by this filter
            </AppText>
          ) : null}
          <Button disabled={sending || picked.size === 0 || !canWrite} onPress={() => void send()}>
            {progress
              ? `Sending ${Math.min(progress.done + 1, progress.total)} of ${progress.total}…`
              : !canWrite
                ? 'You can only view this budget'
                : picked.size === 0
                  ? 'Choose messages to import'
                  : `Import ${plural(picked.size)}`}
          </Button>
        </View>
      ) : null}
    </Screen>
  );
}

function Divider() {
  return <View style={styles.divider} />;
}

const styles = StyleSheet.create({
  screen: {
    paddingBottom: 0
  },
  grow: {
    flex: 1,
    minWidth: 0
  },
  header: {
    gap: spacing.md,
    paddingBottom: spacing.md
  },
  filters: {
    gap: spacing.md
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  searchBox: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 46,
    paddingHorizontal: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.surface
  },
  searchInput: {
    flex: 1,
    color: colors.text,
    fontSize: 15
  },
  result: {
    gap: spacing.sm,
    padding: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.successMuted
  },
  list: {
    paddingBottom: spacing.xl
  },
  message: {
    flexDirection: 'row',
    gap: spacing.md,
    paddingVertical: spacing.md
  },
  messageTop: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  },
  divider: {
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.border
  },
  footer: {
    gap: spacing.sm,
    paddingTop: spacing.md
  },
  center: {
    textAlign: 'center'
  },
  pressed: {
    opacity: 0.7
  },
  sent: {
    opacity: 0.55
  }
});
