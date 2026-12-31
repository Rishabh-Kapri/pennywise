import { useMemo, useState, type ReactNode } from 'react';
import {
  CaretRight,
  ChatCenteredText,
  CheckCircle,
  CircleNotch,
  Code,
  EnvelopeSimple,
  FileText,
  ListChecks,
  Prohibit,
  Receipt,
  Tray,
  Warning,
  type Icon,
} from '@phosphor-icons/react';
import { AnimatePresence, motion } from 'framer-motion';
import type { ShowFilter } from '../activityFilters';
import { emailGroup, isParked, rowJobs, rowState, type EmailGroup, type JobRow } from '../jobTree';
import { rowTitle } from '../rowText';
import type { ListedRun } from '../runGroups';
import { runMeta, runTime, runTitle } from '../runText';
import { FOLD } from './motion';
import { RowActions } from './RowActions';
import { RowDetails } from './RowDetails';
import { RunProgress } from './RunProgress';
import { Section, type RowListProps } from './RunSection';
import parts from './JobParts.module.css';
import styles from './RunView.module.css';

const SECTIONS: { group: EmailGroup; title: string; icon: ReactNode; openByDefault: boolean }[] = [
  { group: 'attention', title: 'Needs attention', icon: <Warning size={16} weight="fill" />, openByDefault: true },
  {
    group: 'created',
    title: 'Transactions created',
    icon: <CheckCircle size={16} weight="fill" />,
    openByDefault: true,
  },
  { group: 'active', title: 'In progress', icon: <CircleNotch size={16} />, openByDefault: false },
  { group: 'skipped', title: 'No new transaction', icon: <Tray size={16} />, openByDefault: false },
  { group: 'cancelled', title: 'Cancelled', icon: <Prohibit size={16} />, openByDefault: false },
];

const SOURCE_ICONS: Record<string, Icon> = { sms: ChatCenteredText, api: Code };

function runIcon(run: ListedRun): Icon {
  if (run.kind === 'statement') return FileText;
  if (run.kind === 'receipt') return Receipt;
  if (run.kind === 'other') return ListChecks;
  return (run.kind === 'message' && SOURCE_ICONS[run.root.source ?? '']) || EnvelopeSimple;
}

/** How a run of several went, in pictures and counts. */
function Tally({ groups }: { groups: Record<EmailGroup, JobRow[]> }) {
  return SECTIONS.filter(({ group }) => groups[group].length > 0).map(({ group, title, icon }) => (
    <span key={group} className={styles.count} data-group={group} title={title}>
      {icon}
      {groups[group].length}
      <span className={styles.srOnly}> {title.toLowerCase()}</span>
    </span>
  ));
}

/** One sync, import, statement or batch of messages, with everything it handled. */
export function RunView({
  run,
  show,
  query,
  forceOpen,
  ...props
}: RowListProps & {
  run: ListedRun;
  show: ShowFilter;
  query: string;
  forceOpen: boolean;
}) {
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const [followedId, setFollowedId] = useState<string | null>(null);

  const groups = useMemo(() => {
    const byGroup: Record<EmailGroup, JobRow[]> = {
      attention: [],
      active: [],
      created: [],
      skipped: [],
      cancelled: [],
    };
    for (const row of run.rows) byGroup[emailGroup(row)].push(row);
    return byGroup;
  }, [run.rows]);

  const needle = query.trim().toLowerCase();
  const visible = (group: EmailGroup): JobRow[] => {
    if (show !== 'all' && show !== group) return [];
    if (!needle) return groups[group];
    return groups[group].filter((row) => rowTitle(row).toLowerCase().includes(needle));
  };
  const shownRows = (Object.keys(groups) as EmailGroup[]).flatMap(visible);
  const filtering = show !== 'all' || needle !== '';
  if (filtering && shownRows.length === 0) return null;

  const hasOpenRow = shownRows.some((row) => row.jobs[0].id === props.openRowId);
  // A day's row can hold many emails; opened, it would push the other days off screen.
  const flagged = groups.attention.length > 0 && !run.startedAt;
  // Receipts are read one at a time in the background, so a batch stays folded.
  const batch = run.kind === 'receipt' && run.rows.length > 1;
  const open = userOpen ?? ((run.active && !batch) || flagged || forceOpen || filtering || hasOpenRow);
  // Several rows run at once, and each reports on its own. Stay on one row
  // until it finishes, or the steps on show would jump between them.
  const current =
    groups.active.find((row) => row.jobs[0].id === followedId) ??
    groups.active.find((row) => rowJobs(row).some((job) => job.status === 'running')) ??
    groups.active[0] ??
    null;
  const currentId = current?.jobs[0].id ?? null;
  if (currentId !== followedId) setFollowedId(currentId);

  const shownSections = SECTIONS.filter(({ group }) => visible(group).length > 0);
  const renderSection = ({ group, title, icon, openByDefault }: (typeof SECTIONS)[number]) => (
    <Section
      key={group}
      group={group}
      title={
        batch && group === 'skipped'
          ? 'Receipts read'
          : run.kind !== 'statement'
          ? title
          : group === 'created'
            ? 'Statements read'
            : group === 'skipped'
              ? 'No transactions found'
              : title
      }
      icon={icon}
      rows={visible(group)}
      defaultOpen={openByDefault || filtering || (batch && shownSections.length === 1)}
      {...props}
    />
  );

  const attention = groups.attention.length > 0;
  const failed = groups.attention.some((row) => rowState(row) === 'failed');
  // One message, statement or bill opens right on its details.
  const only = run.kind !== 'mailbox' && !run.startedAt && run.rows.length === 1 ? run.rows[0] : null;
  const RunIcon = runIcon(run);
  const meta = runMeta(run);

  return (
    <section className={styles.run} data-asks={attention || undefined}>
      <button type="button" className={styles.runHeader} aria-expanded={open} onClick={() => setUserOpen(!open)}>
        <span className={styles.runIcon} data-tone={failed ? 'failed' : attention ? 'attention' : undefined}>
          {run.active ? <CircleNotch size={20} className={parts.spin} /> : <RunIcon size={20} />}
        </span>
        <span className={styles.runText}>
          <span className={styles.runTitle}>{runTitle(run, groups.attention.length, groups.created.length)}</span>{' '}
          {meta && <span className={styles.runMeta}>{meta}</span>}
        </span>
        <span className={styles.runAside}>
          {/* Receipts that were all read have said so in the title. */}
          {!only && !run.active && !(batch && !attention) && <Tally groups={groups} />}
          <span className={styles.runTime}>{runTime(run)}</span>
        </span>
        <CaretRight size={16} className={`${parts.caret} ${open ? parts.caretOpen : ''}`} />
      </button>

      <AnimatePresence initial={false}>
        {run.active && run.kind === 'mailbox' && (
          <div key="progress" className={styles.runInset}>
            <RunProgress run={run} current={current} />
          </div>
        )}
      </AnimatePresence>

      <AnimatePresence initial={false}>
        {open && (
          <motion.div className={styles.runBodyWrap} {...FOLD}>
            {only ? (
              <div className={styles.runOnly}>
                {attention && !isParked(only) && <RowActions row={only} />}
                <RowDetails row={only} />
              </div>
            ) : (
              <div className={styles.runBody}>{shownSections.map(renderSection)}</div>
            )}
          </motion.div>
        )}
      </AnimatePresence>
    </section>
  );
}
