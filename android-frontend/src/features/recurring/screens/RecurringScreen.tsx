import { EditOnly } from '../../sharing/EditOnly';
import { useState } from 'react';
import { RefreshControl, View } from 'react-native';
import { Plus, Repeat } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { CircleButton } from '../../../components/Blocks';
import { Card } from '../../../components/Card';
import { EmptyState } from '../../../components/EmptyState';
import { ChoiceChips, ErrorNote, PillButton } from '../../../components/Form';
import { Screen } from '../../../components/Screen';
import { StackHeader } from '../../../components/StackHeader';
import { colors } from '../../../theme';
import { useRecurringRules } from '../hooks/useRecurringRules';
import { emptyForm, toForm, type RuleForm } from '../ruleForm';
import { RuleRow } from '../components/RuleRow';
import { RuleEditor } from '../components/RuleEditor';

/** Settings → Recurring: scheduled transactions the API creates when they come due. */
export function RecurringScreen() {
  const { rules, sorted, dueCount, today, loading, error, lastRun, filter, setFilter, running, runDue, refreshing, refresh } =
    useRecurringRules();
  const [editor, setEditor] = useState<{ form: RuleForm; id: string | null } | null>(null);

  return (
    <Screen
      style={layout.gapLg}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
    >
      <StackHeader
        title="Recurring"
        subtitle="Payments that repeat"
        right={
          <EditOnly><CircleButton label="New recurring transaction" size={38} onPress={() => setEditor({ form: emptyForm(), id: null })}>
            <Plus size={18} color={colors.text} />
          </CircleButton></EditOnly>
        }
      />

      <Card style={layout.rowMd}>
        <View style={layout.grow}>
          <AppText weight="medium">{dueCount > 0 ? `${dueCount} due now` : 'Nothing due'}</AppText>
          <Caption>
            {lastRun
              ? `Last run created ${lastRun.created} transaction${lastRun.created === 1 ? '' : 's'}${lastRun.skipped > 0 ? ` · ${lastRun.skipped} skipped` : ''}`
              : 'Due rules also run on their own every day.'}
          </Caption>
        </View>
        <EditOnly><PillButton label={running ? 'Running…' : 'Run due'} tone="primary" disabled={running} onPress={() => void runDue()} /></EditOnly>
      </Card>

      {lastRun?.failures?.map(({ ruleId, name, reason }) => (
        <ErrorNote key={ruleId}>{name} — {reason}</ErrorNote>
      ))}
      {error ? <ErrorNote>{error}</ErrorNote> : null}

      {rules.some((rule) => rule.subscription) ? (
        <ChoiceChips
          options={[
            { value: 'all', label: 'All' },
            { value: 'subscriptions', label: 'Subscriptions' }
          ]}
          value={filter}
          onChange={setFilter}
        />
      ) : null}

      {loading && rules.length === 0 ? (
        <Card>
          <Caption>Loading…</Caption>
        </Card>
      ) : rules.length === 0 ? (
        <EmptyState
          icon={<Repeat size={24} color={colors.primary} />}
          title="No recurring transactions"
          body="Create one for rent, salary or a subscription with the + button."
        />
      ) : (
        <Card style={layout.padYXs}>
          {sorted.map((rule, index) => (
            <RuleRow
              key={rule.id}
              rule={rule}
              today={today}
              divider={index > 0}
              onEdit={() => setEditor({ form: toForm(rule), id: rule.id })}
            />
          ))}
        </Card>
      )}

      {editor ? (
        <EditOnly><RuleEditor key={editor.id ?? 'new'} initial={editor.form} editingId={editor.id} onClose={() => setEditor(null)} /></EditOnly>
      ) : null}
    </Screen>
  );
}
