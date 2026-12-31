import { useMemo, useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronRight } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { IconTile } from '../../../components/IconTile';
import { layout } from '../../../components/layout';
import { Caret, Fold, Spin, Spinner } from '../../../components/Motion';
import { colors, spacing } from '../../../theme';
import { GROUPS, runIcon, TONE_COLORS } from '../icons';
import { STATE_LABELS, rowStatus, rowTitle } from '../jobText';
import { emailGroup, rowJobs, rowState, type EmailGroup, type JobRow } from '../jobTree';
import type { ListedRun } from '../runGroups';
import { runMeta, runTitle } from '../runText';
import { RunProgress } from './RunProgress';

export type ShowFilter = 'all' | EmailGroup;

// Same order and defaults as the web: the outcomes first, the rest folded away.
const SECTIONS: { group: EmailGroup; title: string; openByDefault: boolean }[] = [
  { group: 'attention', title: 'Needs attention', openByDefault: true },
  { group: 'created', title: 'Transactions created', openByDefault: true },
  { group: 'active', title: 'In progress', openByDefault: false },
  { group: 'skipped', title: 'No new transaction', openByDefault: false },
  { group: 'cancelled', title: 'Cancelled', openByDefault: false }
];

/** A statement's rows wait in Statements, so its sections say something else. */
const STATEMENT_SECTIONS: Partial<Record<EmailGroup, string>> = {
  created: 'Statements read',
  skipped: 'No transactions found'
};

/** The picture of how a row or a group stands; it turns while there's work going on. */
function GroupIcon({ group, failed, size = 16 }: { group: EmailGroup; failed?: boolean; size?: number }) {
  const { icon: Icon, tone } = GROUPS[group];
  const picture = <Icon size={size} color={failed ? colors.danger : TONE_COLORS[tone]} />;
  return group === 'active' ? <Spin>{picture}</Spin> : picture;
}

const statusColor = (row: JobRow) => (rowState(row) === 'failed' ? colors.danger : TONE_COLORS[GROUPS[emailGroup(row)].tone]);

/** What the row says of itself. Its section already says how a finished one ended. */
function RowItem({ row, divider, onPress }: { row: JobRow; divider: boolean; onPress: () => void }) {
  const group = emailGroup(row);
  const status = rowStatus(row);
  return (
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`${rowTitle(row)}, ${status}`}
        style={({ pressed }) => [styles.row, divider && layout.dividerTop, pressed && layout.pressed]}
        onPress={onPress}
      >
        <View style={layout.grow}>
          <AppText numberOfLines={1}>{rowTitle(row)}</AppText>
          {group === 'created' ? null : (
            <AppText variant="caption" numberOfLines={1} style={{ color: statusColor(row) }}>{status}</AppText>
          )}
        </View>
        <ChevronRight size={16} color={colors.faint} />
      </Pressable>
  );
}

function Section({
  group,
  title,
  rows,
  defaultOpen,
  onOpenRow
}: {
  group: EmailGroup;
  title: string;
  rows: JobRow[];
  defaultOpen: boolean;
  onOpenRow: (row: JobRow) => void;
}) {
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const open = userOpen ?? defaultOpen;
  return (
    <View style={layout.dividerTop}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        style={({ pressed }) => [styles.sectionHead, pressed && layout.pressed]}
        onPress={() => setUserOpen(!open)}
      >
        <GroupIcon group={group} />
        <AppText variant="caption" weight="medium" style={layout.grow}>{title}</AppText>
        <Caption tabular>{rows.length}</Caption>
        <Caret open={open} size={14} />
      </Pressable>
      <Fold open={open}>
        {rows.map((row, index) => (
          <RowItem key={row.jobs[0].id} row={row} divider={index > 0} onPress={() => onOpenRow(row)} />
        ))}
      </Fold>
    </View>
  );
}

/** The source's picture, with how it went in the corner. */
function RunTile({ run, group }: { run: ListedRun; group: EmailGroup }) {
  const Icon = runIcon(run);
  const failed = run.rows.some((row) => rowState(row) === 'failed');
  return (
    <View>
      <IconTile size={40} tone={group === 'active' ? 'primary' : 'neutral'}>
        <Icon size={19} color={group === 'active' ? colors.primary : colors.text} />
      </IconTile>
      {group === 'skipped' || group === 'cancelled' ? null : (
        <View style={styles.badge}>
          {group === 'active' ? <Spinner size={13} /> : <GroupIcon group={group} failed={failed} size={13} />}
        </View>
      )}
    </View>
  );
}

/** How a folded run ended, in pictures and counts. */
function Tally({ groups }: { groups: Record<EmailGroup, JobRow[]> }) {
  const counted = SECTIONS.filter(({ group }) => groups[group].length > 0);
  return (
    <View style={styles.tally} accessible accessibilityLabel={counted.map(({ group, title }) => `${title}: ${groups[group].length}`).join(', ')}>
      {counted.map(({ group }) => (
        <View key={group} style={layout.rowXs}>
          <GroupIcon group={group} size={13} />
          <Caption tabular>{groups[group].length}</Caption>
        </View>
      ))}
    </View>
  );
}

export function RunCard({
  run,
  show,
  query,
  forceOpen,
  onOpenRow
}: {
  run: ListedRun;
  show: ShowFilter;
  query: string;
  forceOpen: boolean;
  onOpenRow: (row: JobRow) => void;
}) {
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const groups = useMemo(() => {
    const byGroup: Record<EmailGroup, JobRow[]> = { attention: [], active: [], created: [], skipped: [], cancelled: [] };
    for (const row of run.rows) byGroup[emailGroup(row)].push(row);
    return byGroup;
  }, [run.rows]);

  const needle = query.trim().toLowerCase();
  const visible = (group: EmailGroup): JobRow[] => {
    if (show !== 'all' && show !== group) return [];
    if (!needle) return groups[group];
    return groups[group].filter((row) => rowTitle(row).toLowerCase().includes(needle));
  };
  const shownSections = SECTIONS.filter(({ group }) => visible(group).length > 0);
  const filtering = show !== 'all' || needle !== '';
  if (filtering && shownSections.length === 0) return null;

  const attention = groups.attention.length;
  const created = groups.created.length;
  const title = runTitle(run, attention, created);

  const lead: EmailGroup =
    run.active ? 'active' : SECTIONS.find(({ group }) => groups[group].length > 0)?.group ?? 'skipped';

  // A single message goes straight to its details.
  if (run.kind !== 'mailbox' && !run.startedAt && run.rows.length === 1) {
    const row = run.rows[0];
    return (
      <Pressable accessibilityRole="button" style={({ pressed }) => pressed && layout.pressed} onPress={() => onOpenRow(row)}>
        <Card style={layout.gapMd}>
          <View style={layout.rowMd}>
            <RunTile run={run} group={lead} />
            <View style={layout.grow}>
              <AppText weight="medium" numberOfLines={1}>{title}</AppText>
              <Caption numberOfLines={1}>
                <AppText variant="caption" style={{ color: statusColor(row) }}>
                  {run.kind === 'other' ? STATE_LABELS[rowState(row)] : rowStatus(row)}
                </AppText>
                {` · ${runMeta(run)}`}
              </Caption>
            </View>
            <ChevronRight size={16} color={colors.faint} />
          </View>
          {run.active ? <RunProgress run={run} current={row} /> : null}
        </Card>
      </Pressable>
    );
  }

  // A day's card can hold many emails; opened, it would push the other days off screen.
  const flagged = attention > 0 && !run.startedAt;
  // Receipts are read one at a time in the background, so a batch stays folded.
  const batch = run.kind === 'receipt' && run.rows.length > 1;
  const open = userOpen ?? ((run.active && !batch) || flagged || forceOpen || filtering);
  const current = groups.active.find((row) => rowJobs(row).some((job) => job.status === 'running')) ?? groups.active[0];
  return (
    <Card style={styles.card}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        style={({ pressed }) => [layout.rowMd, pressed && layout.pressed]}
        onPress={() => setUserOpen(!open)}
      >
        <RunTile run={run} group={lead} />
        <View style={layout.grow}>
          <AppText weight="medium" numberOfLines={1}>{title}</AppText>
          <Caption numberOfLines={1}>{runMeta(run)}</Caption>
        </View>
        <Caret open={open} />
      </Pressable>
      {run.active ? (
        <View style={styles.progress}>
          <RunProgress run={run} current={current} />
        </View>
      ) : null}
      <Fold open={!open && shownSections.length > 0}>
        <Tally groups={groups} />
      </Fold>
      <Fold open={open}>
        <View style={styles.sections}>
          {shownSections.map(({ group, title: sectionTitle, openByDefault }) => (
            <Section
              key={group}
              group={group}
              title={
                batch && group === 'skipped'
                  ? 'Receipts read'
                  : run.kind === 'statement'
                    ? (STATEMENT_SECTIONS[group] ?? sectionTitle)
                    : sectionTitle
              }
              rows={visible(group)}
              defaultOpen={openByDefault || filtering || (batch && shownSections.length === 1)}
              onOpenRow={onOpenRow}
            />
          ))}
        </View>
      </Fold>
    </Card>
  );
}

const styles = StyleSheet.create({
  card: { paddingBottom: spacing.md },
  badge: { position: 'absolute', right: -5, bottom: -5, width: 20, height: 20, borderRadius: 10, alignItems: 'center', justifyContent: 'center', backgroundColor: colors.surface },
  progress: { marginTop: spacing.md },
  // Under the title, past the tile.
  tally: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.md, paddingTop: spacing.sm, paddingLeft: 52 },
  sections: { marginTop: spacing.md },
  sectionHead: { flexDirection: 'row', alignItems: 'center', gap: 10, minHeight: 46 },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md, minHeight: 48, paddingVertical: spacing.sm, paddingLeft: 26 }
});
