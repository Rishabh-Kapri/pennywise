import { useMemo, useState } from 'react';
import { FlatList, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { useAppSelector } from '../../app/hooks';
import { AppText, Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { ChoiceChips, ErrorNote, PillButton } from '../../components/Form';
import { layout } from '../../components/layout';
import { Screen } from '../../components/Screen';
import { SearchField } from '../../components/SearchField';
import { StackHeader } from '../../components/StackHeader';
import type { RootNavigation } from '../../navigation/types';
import { colors, radii, spacing } from '../../theme';
import { useHoldUpdates } from '../../utils/autoUpdate';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { InboxEmptyState } from './InboxEmptyState';
import { InboxMessageRow } from './InboxMessageRow';
import { looksLikePayment } from './smsImport';
import { SMS_READ_LIMIT } from './smsInbox';
import { plural, useSmsImport } from './useSmsImport';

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

/** Settings → SMS → Import past messages: sends only the ones the user ticks. */
export function SmsImportScreen() {
  const navigation = useNavigation<RootNavigation>();
  const insets = useSafeAreaInsets();
  const budget = useAppSelector(selectSelectedBudget);
  const [days, setDays] = useState<Period>('30');
  const [kind, setKind] = useState<Kind>('payments');
  const [query, setQuery] = useState('');
  const { inbox, messages, loadError, reload, picked, sent, toggle, setAll, progress, result, sendError, send } =
    useSmsImport(Number(days));
  // A restart for an update would lose the ticks.
  useHoldUpdates();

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

  const toggleAll = () => setAll(open.map(({ id }) => id), !allPicked);
  const sending = progress !== null;
  const canWrite = budget?.role === 'owner' || budget?.role === 'editor';

  const header = (
    <View style={styles.header}>
      <StackHeader title="Import past messages" subtitle={budget ? `Into ${budget.name}` : undefined} />
      <Caption>
        Only the messages you tick leave your phone. Messages from phone numbers are never listed or sent.
      </Caption>
      {/* A change of period reloads the list, so not while it's being sent. */}
      <View pointerEvents={sending ? 'none' : 'auto'} style={[layout.gapMd, sending && styles.sent]}>
        <ChoiceChips options={PERIODS} value={days} onChange={setDays} />
        <ChoiceChips options={KINDS} value={kind} onChange={setKind} />
      </View>
      <SearchField
        value={query}
        onChangeText={setQuery}
        placeholder="Search sender or text"
        accessibilityLabel="Search sender or text"
        autoCapitalize="none"
        autoCorrect={false}
        style={styles.searchBox}
      />
      {result ? (
        <View style={styles.result}>
          <AppText variant="caption">{result}</AppText>
          <View style={layout.rowMd}>
            <PillButton label="See progress" onPress={() => navigation.navigate('Jobs', { view: 'activity' })} />
          </View>
        </View>
      ) : null}
      {sendError ? <ErrorNote>{sendError}</ErrorNote> : null}
      {inbox && !inbox.denied && inbox.cut ? (
        <Caption>You have a lot of messages, so only the newest {SMS_READ_LIMIT} were checked.</Caption>
      ) : null}
      {open.length > 0 ? (
        <View style={layout.rowMd}>
          <Caption style={layout.grow}>{plural(shown.length)}</Caption>
          <PillButton label={allPicked ? 'Clear these' : `Select all ${open.length}`} disabled={sending} onPress={toggleAll} />
        </View>
      ) : null}
    </View>
  );

  return (
    <Screen scroll={false} style={styles.screen}>
      <FlatList
        data={shown}
        keyExtractor={(message) => message.id}
        renderItem={({ item }) => (
          <InboxMessageRow
            message={item}
            on={picked.has(item.id)}
            sent={sent.has(item.id)}
            disabled={sending}
            onToggle={toggle}
          />
        )}
        // An element, not a component, or the search box loses focus on each key.
        ListHeaderComponent={header}
        ListEmptyComponent={
          <InboxEmptyState
            inbox={inbox}
            error={loadError}
            hint={kind === 'payments' ? 'Try a longer period, or look through all messages.' : 'Try a longer period or another search.'}
            onReload={reload}
          />
        }
        ItemSeparatorComponent={Divider}
        keyboardShouldPersistTaps="handled"
        showsVerticalScrollIndicator={false}
        contentContainerStyle={styles.list}
      />
      {messages.length > 0 ? (
        <View style={[styles.footer, { paddingBottom: insets.bottom + spacing.md }]}>
          {hidden > 0 && !sending ? (
            <Caption style={layout.textCenter}>Includes {hidden} not shown by this filter</Caption>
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
  header: {
    gap: spacing.md,
    paddingBottom: spacing.md
  },
  searchBox: {
    minHeight: 46,
    paddingHorizontal: spacing.md,
    borderRadius: radii.md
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
  divider: {
    height: StyleSheet.hairlineWidth,
    backgroundColor: colors.border
  },
  footer: {
    gap: spacing.sm,
    paddingTop: spacing.md
  },
  sent: {
    opacity: 0.55
  }
});
