import { EditOnly } from '../../sharing/EditOnly';
import { useState } from 'react';
import { PencilSimpleIcon } from '@phosphor-icons/react';
import { Button, Field, Input, Select } from '@/components/common';
import { formatBudgetAmount } from '@/utils/format';
import { changeShare, isDay, isMoney, today, type LoanLinks, type LoanPaymentEntry } from '../useLoanLinks';
import { Card } from '@/components/common/Card/Card';
import { day } from '../day';
import styles from './LoanOverview.module.css';

/** Loans that share one bank payment. Each loan's share is its own EMI on that date. */
export function LinkedLoans({ links: l }: { links: LoanLinks }) {
  const [draft, setDraft] = useState<{ ids: string[]; date: string }>();
  const [ending, setEnding] = useState<string>();
  const [entry, setEntry] = useState<LoanPaymentEntry>();
  const [all, setAll] = useState(false);
  const [amounts, setAmounts] = useState<Record<string, string>>({});
  if (!l.ready || (!l.plan && !l.choices.length && !l.payments.length)) return null;
  const extra = l.prepayable.find((p) => p.review && p.id === l.prepaying);
  const begin = () => {
    const ids = l.plan?.parts.map((p) => p.accountId) ?? [l.id, l.choices[0]];
    setDraft({ ids, date: l.plan?.effectiveOn ?? l.linkableFrom(ids) });
  };
  const share = (k: string) => (draft ? l.termOn(k, draft.date) : undefined);
  const shared = draft?.ids.reduce((sum, k) => sum + (share(k)?.amount ?? 0), 0) ?? 0;
  const canLink = !!draft && isDay(draft.date) && draft.ids.every(share) && draft.date >= l.linkableFrom(draft.ids);
  const suggested = (id: string) => l.reviews.find((r) => r.payments.some((p) => p.id === id))?.parts;
  const review = (p: LoanPaymentEntry) => {
    setEntry(p);
    setAmounts(
      Object.fromEntries(
        p.parts.map((x) => [
          x.accountId,
          String(p.review ? (suggested(p.id)?.find((y) => y.accountId === x.accountId)?.amount ?? 0) : x.amount),
        ]),
      ),
    );
  };
  const total = Object.values(amounts).reduce((sum, v) => sum + Math.round(Number(v) * 100), 0);
  const canEnd = !!ending && !!l.plan && isDay(ending) && ending >= l.plan.effectiveOn;
  const saveEnd = async () => {
    if (ending && (await l.unlink(ending))) setEnding(undefined);
  };
  const canSplit = !!entry && Object.values(amounts).every(isMoney) && total === Math.round(entry.total * 100);

  const quiet = !draft && !entry && !extra && ending === undefined;
  const loans = l.payments[0]?.parts.map((x) => x.accountId) ?? [];
  const recent = all ? l.payments : l.payments.slice(0, 6);
  return (
    <Card
      title="Combined EMI"
      actions={
        quiet && (
          <>
            {l.plan && (
              <EditOnly><Button size="sm" variant="ghost" onClick={() => setEnding(today())}>
                Stop combining
              </Button></EditOnly>
            )}
            {(l.plan || !!l.choices.length) && (
              <EditOnly><Button size="sm" variant="secondary" onClick={begin}>
                {l.plan ? 'Start earlier' : 'Link another loan'}
              </Button></EditOnly>
            )}
          </>
        )
      }
    >
      <p className={styles.muted}>
        {l.plan
          ? `One payment to ${l.name(l.source)} has covered these loans since ${day(l.plan.effectiveOn)}.`
          : `If one bank payment covers two loans, link them and record it once to ${l.name(l.id)}.`}
      </p>
      {ending !== undefined && (
        <div className={styles.box}>
          <div className={styles.fields}>
            <Field label="Paid separately from">
              {(id) => <Input id={id} type="date" value={ending} onChange={(e) => setEnding(e.target.value)} />}
            </Field>
          </div>
          <p className={styles.muted}>
            Earlier payments keep their split. From this day, a payment to {l.name(l.source)} counts only toward that
            loan. You can link them again later.
          </p>
          <div className={styles.formActions}>
            <Button size="sm" variant="primary" disabled={l.busy || !canEnd} onClick={() => void saveEnd()}>
              Unlink loans
            </Button>
            <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => setEnding(undefined)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
      {draft && (
        <div className={styles.box}>
          <div className={styles.fields}>
            {!l.plan && (
              <Field label="Second loan">
                {(id) => (
                  <Select
                    id={id}
                    value={draft.ids[1]}
                    onChange={(e) => {
                      const ids = [l.id, e.target.value];
                      setDraft({ ids, date: l.linkableFrom(ids) });
                    }}
                  >
                    {l.choices.map((k) => (
                      <option key={k} value={k}>
                        {l.name(k)}
                      </option>
                    ))}
                  </Select>
                )}
              </Field>
            )}
            <Field label="First combined payment">
              {(id) => (
                <Input
                  id={id}
                  type="date"
                  value={draft.date}
                  onChange={(e) => setDraft({ ...draft, date: e.target.value })}
                />
              )}
            </Field>
          </div>
          <p className={styles.muted}>
            {canLink
              ? `On that date: ${draft.ids.map((k) => `${l.name(k)} ${formatBudgetAmount(share(k)?.amount ?? 0)}`).join(' + ')} = ${formatBudgetAmount(shared)}. Change a share in that loan's rate and EMI history.`
              : `Choose a date on or after ${day(l.linkableFrom(draft.ids))}.`}
          </p>
          <div className={styles.formActions}>
            <Button
              size="sm"
              variant="primary"
              disabled={l.busy || !canLink}
              onClick={async () => {
                if (await l.link(draft.ids, draft.date)) setDraft(undefined);
              }}
            >
              {l.plan ? 'Save date' : 'Link loans'}
            </Button>
            <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => setDraft(undefined)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
      {entry && (
        <div className={styles.box}>
          <p>
            Split {formatBudgetAmount(entry.total)} on {day(entry.date)}
          </p>
          <div className={styles.fields}>
            {entry.parts.map((x) => (
              <Field key={x.accountId} label={`${l.name(x.accountId)} (₹)`}>
                {(id) => (
                  <Input
                    id={id}
                    inputMode="decimal"
                    value={amounts[x.accountId] ?? ''}
                    onChange={(e) => setAmounts(changeShare(entry, amounts, x.accountId, e.target.value))}
                  />
                )}
              </Field>
            ))}
          </div>
          <p className={canSplit ? styles.muted : styles.bad}>
            {canSplit
              ? 'Other payments stay unchanged.'
              : `The shares must add up to ${formatBudgetAmount(entry.total)}.`}
          </p>
          <div className={styles.formActions}>
            <Button
              size="sm"
              variant="primary"
              disabled={l.busy || !canSplit}
              onClick={async () => {
                const parts = entry.parts.map((x) => ({
                  accountId: x.accountId,
                  amount: Number(amounts[x.accountId]),
                }));
                if (await l.allocate(entry, parts)) setEntry(undefined);
              }}
            >
              Save this payment
            </Button>
            <Button size="sm" variant="ghost" disabled={l.busy} onClick={() => setEntry(undefined)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
      {(l.payments.length > 0 || l.plan) && (
        <div className={styles.scroll}>
          <table className={styles.table}>
            <thead>
              <tr>
                <th>Paid on</th>
                {(loans.length ? loans : (l.plan?.parts.map((x) => x.accountId) ?? [])).map((k) => (
                  <th key={k} className={`${styles.num} ${styles.wideOnly}`}>
                    {l.name(k)}
                  </th>
                ))}
                <th className={styles.num}>Total</th>
                <th aria-label="Actions" />
              </tr>
            </thead>
            <tbody>
              {l.plan && !l.payments.length && (
                <tr>
                  <td>
                    Every month
                    {l.plan.parts.map((x) => (
                      <span key={x.accountId} className={`${styles.sub} ${styles.narrowOnly}`}>
                        {l.name(x.accountId)} {formatBudgetAmount(x.amount)}
                      </span>
                    ))}
                  </td>
                  {l.plan.parts.map((x) => (
                    <td key={x.accountId} className={`${styles.num} ${styles.wideOnly}`}>
                      {formatBudgetAmount(x.amount)}
                    </td>
                  ))}
                  <td className={styles.num}>
                    {formatBudgetAmount(l.plan.parts.reduce((sum, x) => sum + x.amount, 0))}
                  </td>
                  <td />
                </tr>
              )}
              {recent.map((p) => (
                <tr key={p.id} aria-current={entry?.id === p.id || undefined}>
                  <td>
                    {day(p.date)}
                    {(p.review
                      ? ['Not split yet']
                      : p.parts.map((x) => `${l.name(x.accountId)} ${formatBudgetAmount(x.amount)}`)
                    ).map((line) => (
                      <span key={line} className={`${styles.sub} ${styles.narrowOnly}`}>
                        {line}
                      </span>
                    ))}
                  </td>
                  {p.review ? (
                    <td colSpan={loans.length} className={`${styles.pending} ${styles.wideOnly}`}>
                      Not split yet
                    </td>
                  ) : (
                    loans.map((k) => (
                      <td key={k} className={`${styles.num} ${styles.wideOnly}`}>
                        {formatBudgetAmount(p.parts.find((x) => x.accountId === k)?.amount ?? 0)}
                      </td>
                    ))
                  )}
                  <td className={styles.num}>{formatBudgetAmount(p.total)}</td>
                  <td className={styles.tools}>
                    <EditOnly><Button
                      size="sm"
                      variant="ghost"
                      iconOnly
                      aria-label={`Adjust ${day(p.date)}`}
                      disabled={!quiet}
                      onClick={() => review(p)}
                    >
                      <PencilSimpleIcon size={16} />
                    </Button></EditOnly>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {l.payments.length > 6 && (
        <div>
          <Button size="sm" variant="link" aria-expanded={all} onClick={() => setAll(!all)}>
            {all ? 'Show fewer' : `Show all ${l.payments.length} payments`}
          </Button>
        </div>
      )}
    </Card>
  );
}
