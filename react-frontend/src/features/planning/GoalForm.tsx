import { useState } from 'react';
import { Button, Field, Input, MonthSelect, Options, Segmented, Select, Textarea } from '@/components/common';
import { getCurrentMonthKey, getSelectedMonthInHumanFormat } from '@/utils/date.utils';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { KINDS, draftBaseline, draftInput, draftOf, newDraft, type Goal, type GoalInput, type GoalOptions } from './goals';
import { useResource } from './useResource';
import styles from './Plan.module.css';

type Check = { id: string; name: string; note: string; disabled?: boolean };

function Checks({ options, chosen, onChange }: { options: Check[]; chosen: string[]; onChange: (ids: string[]) => void }) {
  return (
    <div className={styles.checks}>
      {options.map((o) => (
        <label key={o.id} className={styles.check}>
          <input
            type="checkbox"
            checked={chosen.includes(o.id)}
            disabled={o.disabled}
            onChange={() => onChange(chosen.includes(o.id) ? chosen.filter((x) => x !== o.id) : [...chosen, o.id])}
          />
          <span className={o.disabled ? styles.muted : undefined}>
            {o.name} <span className={styles.muted}>· {o.note}</span>
          </span>
        </label>
      ))}
    </div>
  );
}

/** Sets a goal up, asking only what changes its target. */
export function GoalForm({
  from,
  busy,
  onSave,
  onCancel,
}: {
  from?: Goal;
  busy: boolean;
  onSave: (g: GoalInput) => Promise<boolean>;
  onCancel: () => void;
}) {
  const { data: options, error } = useResource<GoalOptions>('planning/goals/options');
  const [d, setD] = useState(() => (from ? draftOf(from) : newDraft('emergency')));
  const set = (change: Partial<typeof d>) => setD({ ...d, ...change });
  if (!options) return <p className={styles.muted}>{error || 'Loading…'}</p>;
  const input = draftInput(d, from?.startMonth);
  const baseline = draftBaseline(d, options);
  const usual = draftBaseline({ ...d, scope: 'usual' }, options);
  const loan = options.loans.find((l) => l.id === d.loanId);
  const taken = (o: { goalId?: string }) => !!o.goalId && o.goalId !== from?.id;
  const addFund = (id: string) => id && set({ funds: d.kind === 'loan' ? { [id]: '' } : { ...d.funds, [id]: '' } });
  const dropFund = (id: string) => set({ funds: Object.fromEntries(Object.entries(d.funds).filter(([key]) => key !== id)) });
  const inBudget = options.accounts.some((a) => a.inBudget && d.accounts.includes(a.id));
  const byAmount = d.kind === 'spend' || (d.kind === 'emergency' && d.measure === 'amount');
  return (
    <form
      className={styles.block}
      onSubmit={(e) => {
        e.preventDefault();
        if (input) void onSave(input).then((ok) => ok && onCancel());
      }}
    >
      {!from && (
        <div className={styles.scrollX}>
          <Segmented size="md" label="Kind of goal" options={KINDS} value={d.kind} onChange={(kind) => setD({ ...newDraft(kind), name: d.name, description: d.description })} />
        </div>
      )}
      <Field label="Name">{(id) => <Input id={id} maxLength={100} value={d.name} onChange={(e) => set({ name: e.target.value })} />}</Field>
      <Field label="Description (optional)">
        {(id) => <Textarea id={id} rows={2} maxLength={500} value={d.description} onChange={(e) => set({ description: e.target.value })} />}
      </Field>
      {d.kind === 'emergency' && (
        <div className={styles.scrollX}>
          <Segmented
            label="How much"
            options={[
              { value: 'amount', label: 'An amount' },
              { value: 'months', label: 'Months of expenses' },
            ]}
            value={d.measure}
            onChange={(measure) => set({ measure })}
          />
        </div>
      )}
      <div className={styles.form}>
        {byAmount && (
          <Field label="Amount ₹">
            {(id) => <Input id={id} inputMode="decimal" value={d.amount} onChange={(e) => set({ amount: e.target.value })} />}
          </Field>
        )}
        {d.kind === 'emergency' && !byAmount && (
          <Field label="Months to cover">
            {(id) => <Input id={id} inputMode="numeric" value={d.months} onChange={(e) => set({ months: e.target.value })} />}
          </Field>
        )}
        {d.kind === 'loan' && (
          <Field label="Loan">
            {(id) => (
              <Select id={id} value={d.loanId} onChange={(e) => set({ loanId: e.target.value })}>
                <option value="">Choose a loan</option>
                <Options items={options.loans} />
              </Select>
            )}
          </Field>
        )}
        <Field label={d.kind === 'loan' ? 'Paid off by' : 'By (optional)'}>
          {(id) => <MonthSelect id={id} label="By" min={getCurrentMonthKey()} value={d.deadline} onChange={(deadline) => set({ deadline })} />}
        </Field>
      </div>
      {d.kind === 'emergency' && byAmount && usual > 0 && (
        <p className={styles.muted}>Your usual spending is {formatCurrency(usual)} a month, so six months is {formatCurrency(usual * 6)}.</p>
      )}
      {d.kind === 'emergency' && !byAmount && (
        <>
          <div className={styles.scrollX}>
            <Segmented
              label="Expenses to cover"
              options={[
                { value: 'usual', label: `Usual spending · ${formatCurrency(usual)} a month` },
                { value: 'essentials', label: 'Only essentials' },
              ]}
              value={d.scope}
              onChange={(scope) => set({ scope })}
            />
          </div>
          {d.scope === 'essentials' && (
            <Checks
              options={options.categories.filter((c) => c.usual > 0 || d.expenses.includes(c.id)).map((c) => ({ id: c.id, name: c.name, note: `${formatCurrency(c.usual)} a month` }))}
              chosen={d.expenses}
              onChange={(expenses) => set({ expenses })}
            />
          )}
          <p className={styles.muted}>
            {formatCurrency(baseline)} a month over the last three months
            {options.loanPayments > 0 ? `, including ${formatCurrency(options.loanPayments)} of loan payments` : ''}. {d.months || 0} months is{' '}
            {formatCurrency(baseline * (Number(d.months) || 0))}.
          </p>
        </>
      )}
      {loan && (
        <p className={styles.muted}>
          {formatCurrency(loan.balance)} left.{' '}
          {loan.payoff ? `With the EMI alone it ends in ${getSelectedMonthInHumanFormat(loan.payoff)}.` : 'The EMI doesn’t cover its interest.'}
        </p>
      )}
      {d.kind !== 'loan' && (
        <div role="group" aria-label="Where the money is" className={styles.block}>
          <div>
            <p className={styles.name}>Where the money is</p>
            <p className={styles.muted}>All of an account’s balance counts, and an account belongs to one goal.</p>
          </div>
          <Checks
            options={options.accounts.map((a) => ({
              id: a.id,
              name: a.name,
              note: taken(a) ? `used by ${a.goal}` : formatSignedCurrency(a.balance),
              disabled: taken(a),
            }))}
            chosen={d.accounts}
            onChange={(accounts) => set({ accounts })}
          />
        </div>
      )}
      <div className={styles.block}>
        <Field label={d.kind === 'loan' ? 'Extra payments are set aside in (optional)' : 'Money for it is set aside in (optional)'}>
          {(id) => (
            <Select id={id} value="" onChange={(e) => addFund(e.target.value)}>
              <option value="">Add a category</option>
              <Options items={options.categories.filter((c) => !(c.id in d.funds) && !taken(c))} />
            </Select>
          )}
        </Field>
        {options.categories
          .filter((c) => c.id in d.funds)
          .map((c) => (
            <div key={c.id} className={styles.row}>
              <span>
                {c.name} <span className={styles.muted}>· {formatSignedCurrency(c.available)} available</span>
              </span>
              <Button size="sm" variant="ghost" aria-label={`Remove ${c.name}`} onClick={() => dropFund(c.id)}>
                Remove
              </Button>
            </div>
          ))}
        {inBudget && Object.keys(d.funds).length > 0 && (
          <p className={styles.muted}>One of the accounts is part of your budget, so what these categories hold is already in its balance and isn’t added again.</p>
        )}
      </div>
      <div className={styles.actions}>
        <Button type="submit" variant="primary" disabled={busy || !input}>
          Save goal
        </Button>
        <Button variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
