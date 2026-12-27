import { useState, type ReactNode } from 'react';
import { CaretRight } from '@phosphor-icons/react';
import { AnimatePresence, motion } from 'framer-motion';
import { emailGroup, isParked, rowJobs, rowState, type EmailGroup, type JobRow } from '../jobTree';
import { rowStatus, rowSubtitle, rowTitle } from '../rowText';
import { EASE_OUT, FOLD } from './motion';
import { RollingCount } from './RollingCount';
import { RowActions } from './RowActions';
import { RowDetails } from './RowDetails';
import { RowCost } from './UsageReceipt';
import parts from './JobParts.module.css';
import styles from './RunSection.module.css';

function EmailRow({ row, open, onToggle }: { row: JobRow; open: boolean; onToggle: () => void }) {
  const group = emailGroup(row);
  const full = group === 'attention';
  const statusClass = rowState(row) === 'failed' ? 'failed' : group;
  return (
    <motion.div
      layout="position"
      initial={{ opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.25, ease: EASE_OUT }}
      className={`${styles.email} ${open ? styles.emailOpen : ''}`}
    >
      <button type="button" className={styles.emailRow} aria-expanded={open} onClick={onToggle}>
        <span className={styles.emailText}>
          <span className={styles.emailTitle}>{rowTitle(row)}</span>
          {full && <span className={styles.emailMeta}>{rowSubtitle(row)}</span>}
        </span>
        <RowCost jobs={rowJobs(row)} />
        {(full || group === 'active') && (
          <span className={`${styles.status} ${styles[`status_${statusClass}`]}`}>{rowStatus(row)}</span>
        )}
        <CaretRight size={16} className={`${parts.caret} ${open ? parts.caretOpen : ''}`} />
      </button>
      {full && !isParked(row) && <RowActions row={row} />}
      {open && <RowDetails row={row} />}
    </motion.div>
  );
}

export interface RowListProps {
  openRowId: string | null;
  onToggle: (id: string) => void;
}

/** The rows of a run that ended up alike, under one heading that folds. */
export function Section({
  group,
  title,
  icon,
  rows,
  defaultOpen,
  ...props
}: RowListProps & {
  group: EmailGroup;
  title: string;
  icon: ReactNode;
  rows: JobRow[];
  defaultOpen: boolean;
}) {
  const [userOpen, setUserOpen] = useState<boolean | null>(null);
  const hasOpenRow = rows.some((row) => row.jobs[0].id === props.openRowId);
  const open = userOpen ?? (defaultOpen || hasOpenRow);

  return (
    <motion.section
      layout="position"
      transition={{ duration: 0.25, ease: EASE_OUT }}
      className={`${styles.section} ${styles[`tone_${group}`]}`}
    >
      <button type="button" className={styles.sectionHeader} aria-expanded={open} onClick={() => setUserOpen(!open)}>
        <span className={`${styles.sectionIcon} ${group === 'active' ? styles.spinChild : ''}`}>{icon}</span>
        <span className={styles.sectionTitle}>{title}</span>
        <span className={styles.sectionCount}>
          <RollingCount value={rows.length} />
        </span>
        <CaretRight size={16} className={`${parts.caret} ${open ? parts.caretOpen : ''}`} />
      </button>
      <AnimatePresence initial={false}>
        {open && (
          <motion.div className={styles.sectionBody} {...FOLD}>
            <AnimatePresence initial={false}>
              {rows.map((row) => (
                <EmailRow
                  key={row.jobs[0].id}
                  row={row}
                  open={props.openRowId === row.jobs[0].id}
                  onToggle={() => props.onToggle(row.jobs[0].id)}
                />
              ))}
            </AnimatePresence>
          </motion.div>
        )}
      </AnimatePresence>
    </motion.section>
  );
}
