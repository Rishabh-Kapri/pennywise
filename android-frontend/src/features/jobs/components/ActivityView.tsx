import { useMemo, useState, type ReactNode } from 'react';
import { Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import Animated, { FadeIn } from 'react-native-reanimated';
import { ChevronLeft, ChevronRight, CircleCheck, ListChecks, ListFilter, RefreshCw, SearchX, type LucideIcon } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { Appear, Fold } from '../../../components/Motion';
import { Screen } from '../../../components/Screen';
import { SearchField } from '../../../components/SearchField';
import { SkeletonList } from '../../../components/Skeleton';
import { StackHeader } from '../../../components/StackHeader';
import { colors, radii, spacing } from '../../../theme';
import { useTransactionEditor } from '../../transactions/hooks/useTransactionEditor';
import { PAGE_SIZE, useJobList } from '../hooks/useJobList';
import { GROUPS } from '../icons';
import { buildRun, emailGroup, type JobRow, type JobRun } from '../jobTree';
import { mergeBySource, splitByDay } from '../runGroups';
import { messageOfRow } from '../reviewList';
import type { InboundMessage } from '../types';
import { JobDetailSheet } from './JobDetailSheet';
import { RunCard, type ShowFilter } from './RunCard';
import { FailingNow } from './FailingNow';
import { dayLabel } from '../runText';

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

const SHOW_OPTIONS: { value: ShowFilter; label: string; icon: LucideIcon }[] = [
  { value: 'all', label: 'All', icon: ListFilter },
  { value: 'attention', label: 'Needs attention', icon: GROUPS.attention.icon },
  { value: 'active', label: 'In progress', icon: GROUPS.active.icon },
  { value: 'created', label: 'Created', icon: GROUPS.created.icon },
  { value: 'skipped', label: 'No new transaction', icon: GROUPS.skipped.icon }
];

function Pager({ offset, total, onOffset }: { offset: number; total: number; onOffset: (offset: number) => void }) {
  const newer = Math.max(0, offset - PAGE_SIZE);
  const older = offset + PAGE_SIZE;

  return (
    <View style={styles.pager}>
      <Button size="sm" variant="secondary" icon={ChevronLeft} disabled={offset === 0} onPress={() => onOffset(newer)}>Newer</Button>
      <Caption>{offset + 1}–{Math.min(older, total)} of {total}</Caption>
      <Button size="sm" variant="secondary" icon={ChevronRight} disabled={older >= total} onPress={() => onOffset(older)}>Older</Button>
    </View>
  );
}

/** The job queue for this budget, email by email. */
export function ActivityView({
  tabs,
  waiting,
  onOpenMessage
}: {
  tabs: ReactNode;
  /** messages parked for a person; their rows open the review form */
  waiting: InboundMessage[];
  onOpenMessage: (message: InboundMessage) => void;
}) {
  const [search, setSearch] = useState('');
  const [show, setShow] = useState<ShowFilter>('all');
  const [openRow, setOpenRow] = useState<JobRow | null>(null);

  const { openById, editor } = useTransactionEditor(() => reload());

  const trimmed = search.trim();
  const jobId = UUID_PATTERN.test(trimmed) ? trimmed : '';

  const { list, error, errorCode, offset, setOffset, filterByError, refreshing, refresh, reload } = useJobList(jobId);

  const open = (row: JobRow) => {
    const message = messageOfRow(row, waiting);
    if (message) onOpenMessage(message);
    else setOpenRow(row);
  };

  const allRuns = useMemo(() => (list?.trees ?? []).flatMap((tree) => buildRun(tree) ?? []), [list?.trees]);
  const isEmptySync = (run: JobRun) => run.kind === 'mailbox' && run.rows.length === 0 && !run.active;
  const filtering = show !== 'all' || trimmed !== '' || errorCode !== '';
  // Filters look for particular emails, so matches stay under their own run.
  const runs = useMemo(() => {
    const shown = allRuns.filter((run) => !isEmptySync(run));
    return filtering ? shown : mergeBySource(shown);
  }, [allRuns, filtering]);
  const days = useMemo(() => splitByDay(runs), [runs]);
  const anyAttention = runs.some((run) => run.rows.some((row) => emailGroup(row) === 'attention'));
  const total = list?.total ?? 0;
  const failures = list?.failures ?? [];

  return (
    <Screen
      style={layout.gapLg}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
    >
      <StackHeader title="Jobs" />
      {tabs}

      {list && !list.enabled ? (
        <EmptyState icon={<ListChecks color={colors.faint} size={24} />} title="The job queue is off" body="This server isn't running jobs." />
      ) : (
        <>
          <SearchField
            accessibilityLabel="Search by subject or job ID"
            placeholder="Search subject or paste a job ID"
            value={search}
            autoCapitalize="none"
            autoCorrect={false}
            onChangeText={(value) => {
              setOffset(0);
              setSearch(value);
            }}
          />

          <View style={layout.wrap}>
            {SHOW_OPTIONS.map((option) => (
              <Pressable
                key={option.value}
                accessibilityRole="button"
                accessibilityState={{ selected: show === option.value }}
                style={[styles.chip, show === option.value && layout.tintPrimary]}
                onPress={() => setShow(option.value)}
              >
                <option.icon size={14} color={show === option.value ? colors.primary : colors.muted} />
                <AppText variant="caption" weight="medium" tone={show === option.value ? 'primary' : 'muted'}>{option.label}</AppText>
              </Pressable>
            ))}
          </View>

          <Fold open={failures.length > 0}>
            <FailingNow failures={failures} errorCode={errorCode} onFilter={filterByError} />
          </Fold>

          {errorCode ? (
            <View style={layout.rowMd}>
              <Caption style={layout.grow}>Only showing jobs failing with {errorCode}</Caption>
              <Pressable accessibilityRole="button" onPress={() => filterByError('')}>
                <AppText variant="caption" tone="primary" weight="medium">Show all jobs</AppText>
              </Pressable>
            </View>
          ) : null}

          {error ? (
            <Card style={layout.gapMd}>
              <AppText variant="caption" tone="danger">{error}</AppText>
              <Button size="sm" variant="secondary" icon={RefreshCw} busy={refreshing} onPress={() => void refresh()}>Try again</Button>
            </Card>
          ) : !list ? (
            <SkeletonList label="Loading jobs" rows={5} />
          ) : runs.length === 0 ? (
            <EmptyState
              icon={filtering ? <SearchX color={colors.primary} size={24} /> : <ListChecks color={colors.primary} size={24} />}
              title={filtering ? 'Nothing matches' : 'No jobs yet'}
              body={filtering ? 'Try another word or filter.' : 'Bank emails, texts and statements show here as they’re read.'}
            />
          ) : !anyAttention && !filtering && offset === 0 ? (
            <Animated.View entering={FadeIn} style={layout.rowSm}>
              <CircleCheck size={16} color={colors.success} />
              <AppText variant="caption" tone="success">Nothing needs attention.</AppText>
            </Animated.View>
          ) : null}

          {days.map((day, dayIndex) => (
            <View key={day.key} style={layout.gapSm}>
              <Caption weight="medium" style={styles.day}>{dayLabel(day.date)}</Caption>
              {day.runs.map((run, index) => (
                <Appear key={run.id} index={dayIndex + index}>
                  <RunCard run={run} show={show} query={jobId ? '' : search} forceOpen={jobId !== '' || errorCode !== ''} onOpenRow={open} />
                </Appear>
              ))}
            </View>
          ))}

          {total > PAGE_SIZE ? <Pager offset={offset} total={total} onOffset={setOffset} /> : null}
        </>
      )}

      {openRow ? <JobDetailSheet key={openRow.jobs[0].id} row={openRow} onClose={() => setOpenRow(null)} onChanged={reload} onOpenTransaction={openById} /> : null}
      {editor}
    </Screen>
  );
}

const styles = StyleSheet.create({
  day: { marginLeft: spacing.xs },
  chip: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: spacing.md, paddingVertical: spacing.sm, borderRadius: radii.full, backgroundColor: colors.surface },
  pager: { flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }
});
