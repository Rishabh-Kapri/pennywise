import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { Check } from 'lucide-react-native';
import { AppText, Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { ChoiceChips, PillButton, TextField } from '../../components/Form';
import { colors } from '../../theme';
import { formatCurrency, formatSignedCurrency, getCurrentMonthKey, getSelectedMonthInHumanFormat } from '../../utils/date';
import { DateField } from '../../components/DateField';
import { PickerField, PickerModal } from '../../components/Picker';
import { KINDS, draftBaseline, draftInput, draftOf, newDraft, type Goal, type GoalInput, type GoalOptions } from './goals';
import { layout } from '../../components/layout';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

type CheckOption = { id: string; name: string; note: string; disabled?: boolean };

function Checks({ options, chosen, onChange }: { options: CheckOption[]; chosen: string[]; onChange: (ids: string[]) => void }) {
  return (
    <View>
      {options.map((o) => {
        const on = chosen.includes(o.id);
        return (
          <Pressable
            key={o.id}
            accessibilityRole="checkbox"
            accessibilityState={{ checked: on, disabled: o.disabled }}
            disabled={o.disabled}
            style={styles.checkRow}
            onPress={() => onChange(on ? chosen.filter((x) => x !== o.id) : [...chosen, o.id])}
          >
            <View style={styles.checkMark}>{on ? <Check size={16} color={colors.primary} /> : null}</View>
            <AppText muted={o.disabled} style={layout.grow}>
              {o.name}
            </AppText>
            <Caption tabular>{o.note}</Caption>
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
  const [picking, setPicking] = useState(false);
  const set = (change: Partial<typeof d>) => setD({ ...d, ...change });
  if (!options) return <AppText muted>{error || 'Loading…'}</AppText>;
  const input = draftInput(d, from?.startMonth);
  const baseline = draftBaseline(d, options);
  const usual = draftBaseline({ ...d, scope: 'usual' }, options);
  const loan = options.loans.find((l) => l.id === d.loanId);
  const taken = (o: { goalId?: string }) => !!o.goalId && o.goalId !== from?.id;
  const inBudget = options.accounts.some((a) => a.inBudget && d.accounts.includes(a.id));
  const byAmount = d.kind === 'spend' || (d.kind === 'emergency' && d.measure === 'amount');
  const funds = options.categories.filter((c) => c.id in d.funds);
  return (
    <View style={layout.gapMd}>
      {from ? null : (
        <ChoiceChips options={KINDS} value={d.kind} onChange={(kind) => setD({ ...newDraft(kind), name: d.name, description: d.description })} />
      )}
      <TextField label="Name" maxLength={100} value={d.name} onChangeText={(name) => set({ name })} />
      <TextField label="Description (optional)" multiline maxLength={500} value={d.description} onChangeText={(description) => set({ description })} />
      {d.kind === 'emergency' ? (
        <ChoiceChips
          options={[
            { value: 'amount', label: 'An amount' },
            { value: 'months', label: 'Months of expenses' }
          ]}
          value={d.measure}
          onChange={(measure) => set({ measure })}
        />
      ) : null}
      {byAmount ? <TextField label="Amount ₹" keyboardType="decimal-pad" value={d.amount} onChangeText={(v) => set({ amount: v })} /> : null}
      {d.kind === 'emergency' && byAmount && usual > 0 ? (
        <Caption>
          Your usual spending is {formatCurrency(usual)} a month, so six months is {formatCurrency(usual * 6)}.
        </Caption>
      ) : null}
      {d.kind === 'emergency' && !byAmount ? (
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
            <Checks
              options={options.categories
                .filter((c) => c.usual > 0 || d.expenses.includes(c.id))
                .map((c) => ({ id: c.id, name: c.name, note: `${formatCurrency(c.usual)} a month` }))}
              chosen={d.expenses}
              onChange={(expenses) => set({ expenses })}
            />
          ) : null}
          <Caption>
            {formatCurrency(baseline)} a month over the last three months
            {options.loanPayments > 0 ? `, including ${formatCurrency(options.loanPayments)} of loan payments` : ''}. {d.months || 0} months is{' '}
            {formatCurrency(baseline * (Number(d.months) || 0))}.
          </Caption>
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
        <Caption>
          {formatCurrency(loan.balance)} left.{' '}
          {loan.payoff ? `With the EMI alone it ends in ${getSelectedMonthInHumanFormat(loan.payoff)}.` : 'The EMI doesn’t cover its interest.'}
        </Caption>
      ) : null}
      <DateField
        label={d.kind === 'loan' ? 'Paid off by (the month counts)' : 'By (optional, the month counts)'}
        value={d.deadline ? `${d.deadline}-01` : ''}
        onChange={(day) => day.slice(0, 7) >= getCurrentMonthKey() && set({ deadline: day.slice(0, 7) })}
      />
      {d.deadline && d.kind !== 'loan' ? <PillButton label="No date" onPress={() => set({ deadline: '' })} /> : null}
      {d.kind === 'loan' ? null : (
        <View>
          <AppText>Where the money is</AppText>
          <Caption>All of an account’s balance counts, and an account belongs to one goal.</Caption>
          <Checks
            options={options.accounts.map((a) => ({
              id: a.id,
              name: a.name,
              note: taken(a) ? `used by ${a.goal}` : formatSignedCurrency(a.balance),
              disabled: taken(a)
            }))}
            chosen={d.accounts}
            onChange={(accounts) => set({ accounts })}
          />
        </View>
      )}
      <PickerField
        label={d.kind === 'loan' ? 'Extra payments are set aside in (optional)' : 'Money for it is set aside in (optional)'}
        value={funds.map((c) => c.name).join(', ')}
        placeholder="Choose a category"
        onPress={() => setPicking(true)}
      />
      {inBudget && funds.length ? (
        <Caption>One of the accounts is part of your budget, so what these categories hold is already in its balance and isn’t added again.</Caption>
      ) : null}
      <PickerModal
        visible={picking}
        title="Set aside in"
        options={options.categories
          .filter((c) => !taken(c))
          .map((c) => ({ id: c.id, label: c.name, sublabel: `${formatSignedCurrency(c.available)} available`, group: c.group }))}
        selectedIds={Object.keys(d.funds)}
        onSelect={(id) => {
          if (!id) return;
          const rest = Object.fromEntries(Object.entries(d.funds).filter(([key]) => key !== id));
          set({ funds: id in d.funds ? rest : d.kind === 'loan' ? { [id]: '' } : { ...rest, [id]: '' } });
        }}
        onClose={() => setPicking(false)}
      />
      <View style={layout.rowSm}>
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
