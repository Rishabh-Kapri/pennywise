import { useMemo, useState, type ReactNode } from 'react';
import { CheckSquare, CircleNotch, LinkSimple, Square } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { attempt } from '@/utils';
import { formatDecimal } from '@/utils/format';
import { shortDay, signedText } from '../rowText';
import { signedAmount, type StatementLedgerTxn, type StatementRow } from '../types/reconcile.types';
import styles from './LinkPanel.module.css';
import parts from './StatementParts.module.css';
import table from './StatementTable.module.css';

const cents = (v: number) => Math.round(v * 100) / 100;

const dayNumber = (date: string) => Date.parse(`${date.slice(0, 10)}T00:00:00Z`) / 86_400_000;

interface LinkOption {
  id: string;
  date: string;
  title: string;
  detail?: string | false | null;
  amount: number;
  /** Under the amount, while it isn't picked. */
  hint?: string | false;
}

/** A list to tick entries in and link them, with what's still left to add up. */
function LinkPanel({
  title,
  emptyText,
  options,
  left,
  leftText,
  picked,
  onPick,
  onLink,
  onCancel,
  compact,
  children,
}: {
  title: string;
  /** Shown instead of the list. */
  emptyText?: string | false;
  options: LinkOption[];
  left: number;
  leftText: string;
  picked: string[];
  onPick: (ids: string[]) => void;
  onLink: (ids: string[]) => Promise<void>;
  onCancel: () => void;
  /** Keeps the list short, for the bar pinned under the rows it links. */
  compact?: boolean;
  /** Above the list. */
  children?: ReactNode;
}) {
  const [busy, setBusy] = useState(false);
  const toggle = (id: string) => onPick(picked.includes(id) ? picked.filter((x) => x !== id) : [...picked, id]);
  const link = async () => {
    setBusy(true);
    if (!(await attempt("Couldn't link them", () => onLink(picked)))) setBusy(false);
  };

  return (
    <div className={`${styles.linkPanel} ${compact ? styles.compact : ''}`}>
      <div className={styles.linkPanelHeader}>
        <strong>{title}</strong>
        <Button variant="link" onClick={onCancel}>
          Cancel
        </Button>
      </div>
      {emptyText ? (
        <p className={parts.muted}>{emptyText}</p>
      ) : (
        <>
          {children}
          <ul className={styles.linkList}>
            {options.map((option) => {
              const on = picked.includes(option.id);
              return (
                <li key={option.id}>
                  <button
                    type="button"
                    role="checkbox"
                    aria-checked={on}
                    className={`${styles.linkOption} ${on ? styles.linkOptionOn : ''}`}
                    disabled={busy}
                    onClick={() => toggle(option.id)}
                  >
                    {on ? <CheckSquare size={18} weight="fill" /> : <Square size={18} />}
                    <span className={table.dateCell}>{shortDay(option.date)}</span>
                    <span className={styles.linkPayee}>
                      {option.title}
                      {option.detail && <small>{option.detail}</small>}
                    </span>
                    <span className={styles.linkAmount}>
                      <span className={option.amount < 0 ? parts.outflow : parts.inflow}>{signedText(option.amount)}</span>
                      {!on && option.hint && <small>{option.hint}</small>}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
          <div className={styles.linkFooter}>
            <span className={parts.muted}>
              {picked.length === 0
                ? 'Pick one or more.'
                : `${picked.length} picked · ${left === 0 ? 'adds up exactly' : `${formatDecimal(Math.abs(left))} ${leftText}`}`}
            </span>
            <Button variant="secondary" disabled={busy || picked.length === 0} onClick={() => void link()}>
              {busy ? <CircleNotch size={16} className={parts.spin} /> : <LinkSimple size={16} />}
              Link {picked.length > 1 ? picked.length : ''}
            </Button>
          </div>
        </>
      )}
    </div>
  );
}

/**
 * The account's transactions that aren't on the statement, to pair with
 * statement rows by hand: the same amount first, then the nearest dates. Several can be
 * picked: one payment made in parts, or a row that bundles several. With
 * several rows (EMI lines one payment paid) they're compared in total. What's
 * left after them can be booked as a difference after linking.
 */
export function LinkCandidates({
  rows,
  candidates,
  linked = 0,
  compact,
  onLink,
  onCancel,
}: {
  rows: StatementRow[];
  candidates: StatementLedgerTxn[];
  /** what the row's linked transactions already add up to */
  linked?: number;
  compact?: boolean;
  onLink: (transactionIds: string[]) => Promise<void>;
  onCancel: () => void;
}) {
  const [picked, setPicked] = useState<string[]>([]);
  const [query, setQuery] = useState('');
  const total = rows.reduce((sum, r) => sum + signedAmount(r), 0);
  // a long list is scanned top down: what most likely pays for the row first
  const sorted = useMemo(() => {
    const want = cents(total - linked);
    const at = dayNumber(rows[0]?.date ?? '');
    const score = (t: StatementLedgerTxn) => [cents(t.amount) === want ? 0 : 1, Math.abs(dayNumber(t.date) - at) || 0];
    return [...candidates].sort((a, b) => {
      const [x, y] = [score(a), score(b)];
      return x[0] - y[0] || x[1] - y[1];
    });
  }, [candidates, rows, total, linked]);
  const needle = query.trim().toLowerCase();
  const shown = needle
    ? sorted.filter((t) =>
        [t.payeeName, t.note, t.categoryName, formatDecimal(Math.abs(t.amount)), String(Math.abs(t.amount))]
          .filter(Boolean)
          .some((v) => v!.toLowerCase().includes(needle)),
      )
    : sorted;
  const left = cents(
    total - linked - candidates.filter((t) => picked.includes(t.id)).reduce((sum, t) => sum + t.amount, 0),
  );

  return (
    <LinkPanel
      title={
        rows.length > 1
          ? `Link ${rows.length} rows (${signedText(total)}) to transactions`
          : `Link ${signedText(total)} on ${shortDay(rows[0].date)} to transactions that aren't on the statement`
      }
      emptyText={
        sorted.length === 0 && "Every transaction in this account for the statement's period is already matched."
      }
      options={shown.map((t) => {
        const apart = cents(left - t.amount);
        return {
          id: t.id,
          date: t.date,
          title: t.payeeName || t.note || 'Transaction',
          detail: t.categoryName,
          amount: t.amount,
          hint: apart !== 0 && `${formatDecimal(Math.abs(apart))} apart`,
        };
      })}
      left={left}
      leftText={`${left > 0 ? 'short' : 'over'}; you can book the difference after linking`}
      picked={picked}
      onPick={setPicked}
      onLink={onLink}
      onCancel={onCancel}
      compact={compact}
    >
      {sorted.length > 6 && (
        <input
          className={styles.linkSearch}
          type="search"
          value={query}
          placeholder="Search payee, category or amount"
          aria-label="Search transactions to link"
          onChange={(e) => setQuery(e.target.value)}
        />
      )}
      {shown.length === 0 && <p className={parts.muted}>Nothing matches “{query.trim()}”.</p>}
    </LinkPanel>
  );
}

/**
 * From the ledger's side: statement rows to link one transaction to. Several
 * rows can share it: EMI lines one payment paid, or charges paid together.
 */
export function RowPicker({
  txn,
  rows,
  onLink,
  onCancel,
}: {
  txn: StatementLedgerTxn;
  /** rows still without a transaction: missing ones and EMI lines set aside */
  rows: StatementRow[];
  onLink: (rowIds: string[]) => Promise<void>;
  onCancel: () => void;
}) {
  const [picked, setPicked] = useState<string[]>([]);
  const sorted = [...rows].sort((a, b) => a.date.localeCompare(b.date));
  const left = cents(
    txn.amount - rows.filter((r) => picked.includes(r.id)).reduce((sum, r) => sum + signedAmount(r), 0),
  );

  return (
    <LinkPanel
      title="Statement rows this transaction pays for"
      emptyText={sorted.length === 0 && 'Every row on this statement already has a transaction.'}
      options={sorted.map((r) => ({
        id: r.id,
        date: r.date,
        title: r.description,
        detail: r.emi && `EMI${r.emi.number && r.emi.of ? ` ${r.emi.number} of ${r.emi.of}` : ''}`,
        amount: signedAmount(r),
      }))}
      left={left}
      leftText={left < 0 ? 'more on the statement' : 'more in Pennywise'}
      picked={picked}
      onPick={setPicked}
      onLink={onLink}
      onCancel={onCancel}
    />
  );
}
