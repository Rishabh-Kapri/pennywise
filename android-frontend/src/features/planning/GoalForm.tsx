import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { Check } from 'lucide-react-native';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { ChoiceChips, PillButton, TextField } from '../../components/Form';
import { colors } from '../../theme';
import { formatCurrency, getCurrentMonthKey, getSelectedMonthInHumanFormat } from '../../utils/date';
import { DateField } from '../loans/screens/DateField';
import { KINDS, draftBaseline, draftInput, draftOf, newDraft, type Goal, type GoalInput, type GoalOptions } from './goals';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

function CategoryChecks({
  options,
  chosen,
  value,
  onToggle
}: {
  options: GoalOptions['categories'];
  chosen: string[];
  value: (c: GoalOptions['categories'][number]) => string;
  onToggle: (id: string) => void;
}) {
  return (
    <View>
      {options.map((c) => {
        const on = chosen.includes(c.id);
        return (
          <Pressable key={c.id} accessibilityRole="checkbox" accessibilityState={{ checked: on }} style={styles.checkRow} onPress={() => onToggle(c.id)}>
            <View style={styles.checkMark}>{on ? <Check size={16} color={colors.primary} /> : null}</View>
            <AppText style={styles.grow}>{c.name}</AppText>
            <AppText variant="caption" muted tabular>
              {value(c)}
            </AppText>
          </Pressable>
        );
      })}
    </View>
  );
}

/** Sets a goal up, asking only what changes its target. */
export function GoalForm({ from, busy, onSave, onCancel }: { from?: Goal; busy: boolean; onSave: (g: GoalInput) => Promise<boolean>; onCancel: () => void }) {
  const { data: options, error } = useResource<GoalOptions>('planning/goals/options');
  const [d, setD] = useState(() => (from ? draftOf(from) : newDraft('emergency')));
  const set = (change: Partial<typeof d>) => setD({ ...d, ...change });
  if (!options) return <AppText muted>{error || 'Loading…'}</AppText>;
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
    <View style={styles.block}>
      {from ? null : <ChoiceChips options={KINDS} value={d.kind} onChange={(kind) => setD({ ...newDraft(kind), name: d.name })} />}
      <TextField label="Name" maxLength={100} value={d.name} onChangeText={(name) => set({ name })} />
      {d.kind === 'emergency' ? (
        <>
          <TextField label="Months to cover" keyboardType="number-pad" value={d.months} onChangeText={(months) => set({ months })} />
          <ChoiceChips
            options={[
              { value: 'usual', label: `Usual spending · ${formatCurrency(usual)}` },
              { value: 'essentials', label: 'Only essentials' }
            ]}
            value={d.scope}
            onChange={(scope) => set({ scope })}
          />
          {d.scope === 'essentials' ? (
            <CategoryChecks
              options={options.categories.filter((c) => c.usual > 0 || d.expenses.includes(c.id))}
              chosen={d.expenses}
              value={(c) => `${formatCurrency(c.usual)} a month`}
              onToggle={(id) => set({ expenses: d.expenses.includes(id) ? d.expenses.filter((x) => x !== id) : [...d.expenses, id] })}
            />
          ) : null}
          <AppText variant="caption" muted>
            {formatCurrency(baseline)} a month over the last three months
            {options.loanPayments > 0 ? `, including ${formatCurrency(options.loanPayments)} of loan payments` : ''}. {d.months || 0} months is{' '}
            {formatCurrency(baseline * (Number(d.months) || 0))}.
          </AppText>
        </>
      ) : null}
      {d.kind === 'loan' ? (
        options.loans.length ? (
          <ChoiceChips options={options.loans.map((l) => ({ value: l.id, label: l.name }))} value={d.loanId} onChange={(loanId) => set({ loanId })} />
        ) : (
          <AppText muted>There’s no loan with its rate and EMI yet.</AppText>
        )
      ) : null}
      {loan ? (
        <AppText variant="caption" muted>
          {formatCurrency(loan.balance)} left.{' '}
          {loan.payoff ? `With the EMI alone it ends in ${getSelectedMonthInHumanFormat(loan.payoff)}.` : 'The EMI doesn’t cover its interest.'}
        </AppText>
      ) : null}
      <DateField
        label={d.kind === 'loan' ? 'Paid off by (the month counts)' : 'By (optional, the month counts)'}
        value={d.deadline ? `${d.deadline}-01` : ''}
        onChange={(day) => day.slice(0, 7) >= getCurrentMonthKey() && set({ deadline: day.slice(0, 7) })}
      />
      {d.deadline && d.kind !== 'loan' ? <PillButton label="No date" onPress={() => set({ deadline: '' })} /> : null}
      <View>
        <AppText>{d.kind === 'loan' ? 'Where the extra payments are set aside' : d.kind === 'spend' ? 'What it’s made of' : 'Where the money is kept'}</AppText>
        <AppText variant="caption" muted>
          {d.kind === 'spend'
            ? 'Choose the categories and how much each needs.'
            : d.kind === 'loan'
              ? 'One category. The loan’s own category works too.'
              : 'What these categories hold already counts.'}
        </AppText>
      </View>
      <CategoryChecks
        options={options.categories}
        chosen={Object.keys(d.funds)}
        value={(c) => `${formatCurrency(c.available)} available`}
        onToggle={(id) => (d.kind === 'loan' ? set({ funds: id in d.funds ? {} : { [id]: '' } }) : toggle(id))}
      />
      {d.kind === 'spend'
        ? options.categories
            .filter((c) => c.id in d.funds)
            .map((c) => (
              <TextField
                key={c.id}
                label={`${c.name} ₹`}
                keyboardType="decimal-pad"
                value={d.funds[c.id]}
                onChangeText={(v) => set({ funds: { ...d.funds, [c.id]: v } })}
              />
            ))
        : null}
      <View style={styles.row}>
        <Button size="sm" disabled={busy || !input} onPress={() => input && void onSave(input).then((ok) => ok && onCancel())}>
          Save goal
        </Button>
        <Button size="sm" variant="ghost" onPress={onCancel}>
          Cancel
        </Button>
      </View>
    </View>
  );
}
