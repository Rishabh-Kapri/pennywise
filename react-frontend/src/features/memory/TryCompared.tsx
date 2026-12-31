import type { ReactNode } from 'react';
import { rupees } from '@/features/transactions/split';
import { dayText, scoreText, type Compared, type Comparison, type Difference, type StatementRow } from './tryOut';
import styles from './TryItOut.module.css';

const way = ({ direction }: StatementRow) => (direction === 'credit' ? 'in' : 'out');
const day = ({ date }: StatementRow) => (/^\d{4}-\d{2}-\d{2}$/.test(date) ? dayText(date) : date || 'no date');

const FIELDS: Record<Difference['wrong'][number], [string, (row: StatementRow) => string]> = {
  date: ['Date', day],
  amount: ['Amount', (row) => rupees(row.amount)],
  direction: ['Money', way],
  balance: ['Balance', (row) => (row.balance === undefined ? 'none' : rupees(row.balance))],
  points: ['Reward points', (row) => (row.rewardPoints ? row.rewardPoints.toLocaleString('en-IN') : 'none')],
};

function Row({ row, children }: { row: StatementRow; children?: ReactNode }) {
  return (
    <li>
      <span className={styles.alikeText}>
        <span>{row.description || 'No description'}</span>
        <span className={styles.muted}>{day(row)}</span>
        {children}
      </span>
      <span className={styles.score}>
        {rupees(row.amount)} {way(row)}
      </span>
    </li>
  );
}

function Rows({ title, about, count, children }: { title: string; about: string; count: number; children: ReactNode }) {
  if (count === 0) return null;
  return (
    <section className={styles.name} aria-label={title}>
      <span>
        {title}: {count}
      </span>
      <span className={styles.muted}>{about}</span>
      <ul className={styles.items}>{children}</ul>
    </section>
  );
}

/** Two files of different periods look like many missing rows, so say so. */
function periods({ bankFrom, bankTo, readFrom, readTo, missing, extra }: Comparison): string {
  if (!bankFrom || !bankTo || !readFrom || !readTo || missing.length + extra.length === 0) return '';
  if (bankFrom === readFrom && bankTo === readTo) return '';
  return `The CSV has rows from ${dayText(bankFrom)} to ${dayText(bankTo)}, and the reading from ${dayText(readFrom)} to ${dayText(readTo)}. If the two files cover different days, that explains some of these.`;
}

function Reading({ title, result }: { title?: string; result: Comparison }) {
  const note = periods(result);
  return (
    <div className={styles.stepBody}>
      <p>{[title, scoreText(result)].filter(Boolean).join(': ')}.</p>
      {result.pointsUnread && (
        <p className={styles.muted}>
          The CSV has reward points on {result.pointsUnread} rows, but none were read. The PDF may not print them on its rows, so they aren't counted as wrong.
        </p>
      )}
      {note && <p className={styles.muted}>{note}</p>}
      <Rows title="Read wrong" about="What the bank's CSV has, then what was read." count={result.wrong.length}>
        {result.wrong.map(({ bank, read, wrong }, index) => (
          <Row key={index} row={bank}>
            {wrong.map((field) => {
              const [label, show] = FIELDS[field];
              return (
                <span key={field}>
                  {label}: {show(bank)}, read as <mark className={styles.wrong}>{show(read)}</mark>
                </span>
              );
            })}
          </Row>
        ))}
      </Rows>
      <Rows title="Missing" about="In the bank's CSV, but not read." count={result.missing.length}>
        {result.missing.map((row, index) => <Row key={index} row={row} />)}
      </Rows>
      <Rows title="Not in the CSV" about="Read, but the bank has no such row. It may be made up, or read twice." count={result.extra.length}>
        {result.extra.map((row, index) => <Row key={index} row={row} />)}
      </Rows>
    </div>
  );
}

/** Each reading of a statement beside the bank's own CSV of it. */
export function ComparedView({ compared: { first, again } }: { compared: Compared }) {
  return (
    <>
      <Reading title={again && 'First reading'} result={first} />
      {again && <Reading title="Second reading" result={again} />}
    </>
  );
}
