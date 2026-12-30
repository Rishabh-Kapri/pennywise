import { useMemo, useState, type ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { Ban, ChevronDown, ChevronRight, CircleCheck, Inbox, LoaderCircle, TriangleAlert } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { colors, spacing } from '../../../theme';
import { STATE_LABELS, rowStatus, rowTitle } from '../jobText';
import { emailGroup, rowState, type EmailGroup, type JobRow } from '../jobTree';
import type { ListedRun } from '../runGroups';
import { runMeta, runTitle } from '../runText';

export type ShowFilter = 'all' | EmailGroup;
type Tone = 'danger' | 'primary' | 'muted' | 'success';

const GROUP_TONES: Record<EmailGroup, Tone> = {
  attention: 'danger',
  active: 'primary',
  created: 'success',
  skipped: 'muted',
  cancelled: 'muted'
};

const TONE_COLORS: Record<Tone, string> = {
  danger: colors.danger,
  primary: colors.primary,
  success: colors.success,
  muted: colors.faint
};

// Same order and defaults as the web: the outcomes first, the rest folded away.
const SECTIONS: { group: EmailGroup; title: string; Icon: typeof Inbox; openByDefault: boolean }[] = [
  { group: 'attention', title: 'Needs attention', Icon: TriangleAlert, openByDefault: true },
  { group: 'created', title: 'Transactions created', Icon: CircleCheck, openByDefault: true },
  { group: 'active', title: 'In progress', Icon: LoaderCircle, openByDefault: false },
  { group: 'skipped', title: 'No new transaction', Icon: Inbox, openByDefault: false },
  { group: 'cancelled', title: 'Cancelled', Icon: Ban, openByDefault: false }
];

/** A statement's rows wait in Statements, so its sections say something else. */
const STATEMENT_SECTIONS: Partial<Record<EmailGroup, string>> = {
  created: 'Statements read',
  skipped: 'No transactions found'
};

function RowItem({ row, divider, onPress }: { row: JobRow; divider: boolean; onPress: () => void }) {
  return (
    <Pressable
      accessibilityRole="button"
      style={({ pressed }) => [styles.row, divider && layout.dividerTop, pressed && layout.pressed]}
      onPress={onPress}
    >
      <AppText numberOfLines={1} style={layout.grow}>{rowTitle(row)}</AppText>
      <AppText variant="caption" weight="medium" tone={GROUP_TONES[emailGroup(row)]}>{rowStatus(row)}</AppText>
    </Pressable>
  );
}

function Section({
  group,
  title,
  icon,
  rows,
  defaultOpen,
  onOpenRow
}: {
  group: EmailGroup;
  title: string;
  icon: ReactNode;
  rows: JobRow[];
  defaultOpen: boolean;
  onOpenRow: (row: JobRow) => void;
}) {
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const open = userOpen ?? defaultOpen;
  const Caret = open ? ChevronDown : ChevronRight;
  return (
    <View style={layout.dividerTop}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        style={({ pressed }) => [styles.sectionHead, pressed && layout.pressed]}
        onPress={() => setUserOpen(!open)}
      >
        {icon}
        <AppText variant="caption" weight="medium" tone={GROUP_TONES[group]} style={layout.grow}>{title}</AppText>
        <Caption tabular>{rows.length}</Caption>
        <Caret size={14} color={colors.faint} />
      </Pressable>
      {open
        ? rows.map((row, index) => <RowItem key={row.jobs[0].id} row={row} divider={index > 0} onPress={() => onOpenRow(row)} />)
        : null}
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

  // A single message goes straight to its details.
  if (run.kind !== 'mailbox' && !run.startedAt && run.rows.length === 1) {
    const row = run.rows[0];
    return (
      <Pressable
        accessibilityRole="button"
        style={({ pressed }) => pressed && layout.pressed}
        onPress={() => onOpenRow(row)}
      >
        <Card style={layout.rowMd}>
          <View style={layout.grow}>
            <AppText weight="medium" numberOfLines={1}>{title}</AppText>
            <Caption numberOfLines={1}>{runMeta(run)}</Caption>
          </View>
          <AppText variant="caption" weight="medium" tone={GROUP_TONES[emailGroup(row)]}>
            {run.kind === 'other' ? STATE_LABELS[rowState(row)] : rowStatus(row)}
          </AppText>
        </Card>
      </Pressable>
    );
  }

  // A day's card can hold many emails; opened, it would push the other days off screen.
  const flagged = attention > 0 && !run.startedAt;
  // Receipts are read one at a time in the background, so a batch stays folded.
  const batch = run.kind === 'receipt' && run.rows.length > 1;
  const open = userOpen ?? ((run.active && !batch) || flagged || forceOpen || filtering);
  const Caret = open ? ChevronDown : ChevronRight;
  const Icon = run.active ? LoaderCircle : attention > 0 ? TriangleAlert : null;
  return (
    <Card>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        style={layout.rowMd}
        onPress={() => setUserOpen(!open)}
      >
        {Icon ? <Icon size={18} color={run.active ? colors.primary : colors.danger} /> : null}
        <View style={layout.grow}>
          <AppText weight="medium" numberOfLines={1}>{title}</AppText>
          <Caption numberOfLines={1}>{runMeta(run)}</Caption>
        </View>
        <Caret size={16} color={colors.faint} />
      </Pressable>
      {open ? (
        <View style={styles.sections}>
          {shownSections.map(({ group, title: sectionTitle, Icon: SectionIcon, openByDefault }) => (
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
              icon={<SectionIcon size={14} color={TONE_COLORS[GROUP_TONES[group]]} />}
              rows={visible(group)}
              defaultOpen={openByDefault || filtering || (batch && shownSections.length === 1)}
              onOpenRow={onOpenRow}
            />
          ))}
        </View>
      ) : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  sections: { marginTop: spacing.sm, gap: spacing.xs },
  sectionHead: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm, paddingVertical: spacing.md },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md, paddingVertical: spacing.md, paddingLeft: spacing.xl }
});
