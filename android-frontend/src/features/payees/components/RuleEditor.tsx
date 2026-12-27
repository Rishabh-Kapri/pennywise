import { useState } from 'react';
import { Pressable, StyleSheet, TextInput, View } from 'react-native';
import { ChevronRight } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Segmented } from '../../../components/charts';
import { colors, radii, spacing } from '../../../theme';
import { hasWildcard, testRules } from '../payeeUtils';
import type { PayeeRuleInput } from '../store/payeeSlice';
import type { PayeeMatchType, PayeeRule } from '../types';

export function RuleEditor({
  payeeId,
  rule,
  allRules,
  onSave,
  onCancel,
  onPickCategory,
  categoryId,
  categoryName,
  saving
}: {
  payeeId: string;
  rule?: PayeeRule;
  allRules: PayeeRule[];
  onSave: (input: PayeeRuleInput) => void;
  onCancel: () => void;
  onPickCategory: () => void;
  categoryId: string;
  categoryName?: string;
  saving: boolean;
}) {
  const [matchString, setMatchString] = useState(rule?.matchString ?? '');
  const [matchType, setMatchType] = useState<PayeeMatchType>(rule?.matchType ?? 'EXACT');
  const [sample, setSample] = useState('');
  const trimmed = matchString.trim();
  // match strings are unique per budget; saving one that exists moves it here
  const clash = allRules.find((other) => other.matchString === trimmed && other.id !== rule?.id && other.payeeId !== payeeId);
  const result = sample.trim()
    ? testRules(
        [
          ...allRules.filter((other) => other.id !== rule?.id),
          { ...(rule ?? { id: '__draft__', budgetId: '' }), payeeId, matchString: trimmed, matchType, categoryId } as PayeeRule
        ],
        sample.trim()
      )
    : null;

  return (
    <View style={styles.editor}>
      <TextInput
        value={matchString}
        onChangeText={setMatchString}
        placeholder="Merchant or UPI handle from the bank email"
        placeholderTextColor={colors.faint}
        autoCapitalize="none"
        autoCorrect={false}
        style={layout.input}
      />
      <Segmented
        options={[
          { value: 'EXACT', label: 'Exact' },
          { value: 'PATTERN', label: 'Pattern' }
        ]}
        value={matchType}
        onChange={setMatchType}
      />
      <AppText variant="caption" tone="faint">
        {matchType === 'EXACT'
          ? 'Matches the whole string, case-sensitive.'
          : hasWildcard(trimmed)
            ? 'Case-insensitive. % is any run of characters, _ is one character.'
            : 'No % or _ yet, so this is just a case-insensitive exact match.'}
      </AppText>
      <Pressable style={styles.selectRow} onPress={onPickCategory}>
        <Caption>Category</Caption>
        <AppText weight="medium" numberOfLines={1} style={[layout.grow, styles.right, !categoryId && layout.textWarning]}>
          {categoryName ?? 'None (pipeline skips the rule)'}
        </AppText>
        <ChevronRight size={16} color={colors.faint} />
      </Pressable>
      {clash ? (
        <AppText variant="caption" tone="danger">
          “{clash.matchString}” belongs to {clash.payeeName ?? 'another payee'}; saving moves it here.
        </AppText>
      ) : null}
      <TextInput
        value={sample}
        onChangeText={setSample}
        placeholder="Test: paste a bank string"
        placeholderTextColor={colors.faint}
        autoCapitalize="none"
        autoCorrect={false}
        style={layout.input}
      />
      {result ? (
        <AppText variant="caption" tone={result.winner?.payeeId === payeeId ? 'success' : result.winner ? 'danger' : 'default'}>
          {result.winner
            ? result.winner.payeeId === payeeId
              ? `Matches${result.winner.matchString === trimmed ? ' this rule' : ` “${result.winner.matchString}”`}.`
              : `Another payee's rule wins: “${result.winner.matchString}” (${result.winner.payeeName ?? 'other payee'}).`
            : 'No rule matches.'}
        </AppText>
      ) : null}
      <View style={layout.columns}>
        <Button size="sm" variant="secondary" onPress={onCancel} style={layout.grow}>
          Cancel
        </Button>
        <Button
          size="sm"
          style={layout.grow}
          disabled={!trimmed || saving}
          onPress={() =>
            onSave({
              ruleId: rule?.id,
              originalPayeeId: rule?.payeeId,
              originalMatchString: rule?.matchString,
              payeeId,
              matchString: trimmed,
              matchType,
              categoryId
            })
          }
        >
          {saving ? 'Saving…' : rule ? 'Save rule' : 'Add rule'}
        </Button>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  right: {
    textAlign: 'right'
  },
  editor: {
    gap: spacing.sm,
    borderRadius: radii.md,
    borderWidth: 1,
    borderColor: colors.primary,
    padding: spacing.md
  },
  selectRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 46,
    borderRadius: radii.md,
    paddingHorizontal: spacing.md,
    backgroundColor: colors.surfaceStrong
  }
});
