import { useState } from 'react';
import { Button, Field, Input, Segmented, Select } from '@/components/common';
import { getCurrentMonthKey, getSelectedMonthInHumanFormat } from '@/utils/date.utils';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { KINDS, draftBaseline, draftInput, draftOf, newDraft, type Goal, type GoalInput, type GoalOptions } from './goals';
import { useResource } from './useResource';
import styles from './Plan.module.css';

function CategoryChecks({
  options,
  chosen,
  value,
  onToggle,
}: {
  options: GoalOptions['categories'];
  chosen: string[];
  value: (c: GoalOptions['categories'][number]) => string;
  onToggle: (id: string) => void;
}) {
  return (
    <div className={styles.checks}>
      {options.map((c) => (
        <label key={c.id} className={styles.check}>
          <input type="checkbox" checked={chosen.includes(c.id)} onChange={() => onToggle(c.id)} />
          <span>
            {c.name} <span className={styles.muted}>· {value(c)}</span>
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
  const toggle = (id: string) => {
    const funds = { ...d.funds };
    if (id in funds) delete funds[id];
    else funds[id] = '';
    set({ funds });
  };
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
          <Segmented size="md" label="Kind of goal" options={KINDS} value={d.kind} onChange={(kind) => setD({ ...newDraft(kind), name: d.name })} />
        </div>
      )}
      <div className={styles.form}>
        <Field label="Name">{(id) => <Input id={id} maxLength={100} value={d.name} onChange={(e) => set({ name: e.target.value })} />}</Field>
        {d.kind === 'emergency' && (
          <Field label="Months to cover">
            {(id) => <Input id={id} inputMode="numeric" value={d.months} onChange={(e) => set({ months: e.target.value })} />}
          </Field>
        )}
        {d.kind === 'loan' && (
          <Field label="Loan">
            {(id) => (
              <Select id={id} value={d.loanId} onChange={(e) => set({ loanId: e.target.value })}>
                <option value="">Choose a loan</option>
                {options.loans.map((l) => (
                  <option key={l.id} value={l.id}>
                    {l.name}
                  </option>
                ))}
              </Select>
            )}
          </Field>
        )}
        <Field label={d.kind === 'loan' ? 'Paid off by' : 'By (optional)'}>
          {(id) => <Input id={id} type="month" min={getCurrentMonthKey()} value={d.deadline} onChange={(e) => set({ deadline: e.target.value })} />}
        </Field>
      </div>
      {d.kind === 'emergency' && (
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
            <CategoryChecks
              options={options.categories.filter((c) => c.usual > 0 || d.expenses.includes(c.id))}
              chosen={d.expenses}
              value={(c) => `${formatCurrency(c.usual)} a month`}
              onToggle={(id) => set({ expenses: d.expenses.includes(id) ? d.expenses.filter((x) => x !== id) : [...d.expenses, id] })}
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
      <div>
        <p className={styles.name}>
          {d.kind === 'loan' ? 'Where the extra payments are set aside' : d.kind === 'spend' ? 'What it’s made of' : 'Where the money is kept'}
        </p>
        <p className={styles.muted}>
          {d.kind === 'spend'
            ? 'Choose the categories and how much each needs.'
            : d.kind === 'loan'
              ? 'One category. The loan’s own category works too.'
              : 'What these categories hold already counts.'}
        </p>
      </div>
      <CategoryChecks
        options={options.categories}
        chosen={Object.keys(d.funds)}
        value={(c) => `${formatSignedCurrency(c.available)} available`}
        onToggle={(id) => (d.kind === 'loan' ? set({ funds: id in d.funds ? {} : { [id]: '' } }) : toggle(id))}
      />
      {d.kind === 'spend' && Object.keys(d.funds).length > 0 && (
        <div className={styles.form}>
          {options.categories
            .filter((c) => c.id in d.funds)
            .map((c) => (
              <Field key={c.id} label={`${c.name} ₹`}>
                {(id) => (
                  <Input id={id} inputMode="decimal" value={d.funds[c.id]} onChange={(e) => set({ funds: { ...d.funds, [c.id]: e.target.value } })} />
                )}
              </Field>
            ))}
        </div>
      )}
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
