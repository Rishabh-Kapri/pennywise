import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ArrowRight, Pencil, Trash2, TriangleAlert } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { layout } from '../../../components/layout';
import { colors, radii, spacing } from '../../../theme';
import type { PayeeRuleInput } from '../store/payeeSlice';
import type { PayeeRule } from '../types';
import { RuleEditor } from './RuleEditor';

function RuleCard({
  rule,
  categoryName,
  onEdit,
  onDelete
}: {
  rule: PayeeRule;
  categoryName: string;
  onEdit: () => void;
  onDelete: () => void;
}) {
  return (
    <View style={styles.card}>
      <View style={layout.grow}>
        <View style={layout.rowSm}>
          <View style={[styles.typeBadge, rule.matchType === 'PATTERN' && styles.typePattern]}>
            <AppText variant="caption" weight="semibold" style={styles.typeText}>
              {rule.matchType === 'PATTERN' ? 'Pattern' : 'Exact'}
            </AppText>
          </View>
          <AppText weight="medium" numberOfLines={1} style={[layout.shrink, styles.mono]}>
            {rule.matchString}
          </AppText>
        </View>
        <View style={layout.rowSm}>
          <ArrowRight size={12} color={colors.faint} />
          <AppText variant="caption" tone={rule.categoryId ? 'default' : 'danger'} numberOfLines={1}>
            {categoryName}
          </AppText>
        </View>
      </View>
      <Pressable style={layout.iconButtonMd} onPress={onEdit} accessibilityLabel="Edit rule">
        <Pencil size={15} color={colors.muted} />
      </Pressable>
      <Pressable style={layout.iconButtonMd} onPress={onDelete} accessibilityLabel="Delete rule">
        <Trash2 size={15} color={colors.danger} />
      </Pressable>
    </View>
  );
}

/** The strings that send a bank message to this payee. The category picker belongs to the sheet around it. */
export function PayeeRules({
  payeeId,
  rules,
  allRules,
  categoryNames,
  defaultCategoryId,
  categoryId,
  onCategoryChange,
  onPickCategory,
  onSave,
  onDelete,
  saving
}: {
  payeeId: string;
  rules: PayeeRule[];
  allRules: PayeeRule[];
  categoryNames: Record<string, string>;
  defaultCategoryId: string;
  categoryId: string;
  onCategoryChange: (categoryId: string) => void;
  onPickCategory: () => void;
  onSave: (input: PayeeRuleInput) => Promise<boolean>;
  onDelete: (rule: PayeeRule) => void;
  saving: boolean;
}) {
  const [editing, setEditing] = useState<string | null>(null);
  const inactive = rules.filter((rule) => !rule.categoryId).length;

  const startEdit = (rule?: PayeeRule) => {
    setEditing(rule?.id ?? 'new');
    onCategoryChange(rule?.categoryId ?? defaultCategoryId);
  };

  const save = async (input: PayeeRuleInput) => {
    if (await onSave(input)) setEditing(null);
  };

  const renderEditor = (rule?: PayeeRule) => (
    <RuleEditor
      key={rule?.id ?? 'new'}
      payeeId={payeeId}
      rule={rule}
      allRules={allRules}
      categoryId={categoryId}
      categoryName={categoryId ? categoryNames[categoryId] : undefined}
      onPickCategory={onPickCategory}
      onSave={(input) => void save(input)}
      onCancel={() => setEditing(null)}
      saving={saving}
    />
  );

  return (
    <View style={layout.gapMd}>
      <View style={layout.rowSm}>
        <AppText variant="heading" style={layout.grow}>
          Rules · {rules.length}
        </AppText>
        {editing !== 'new' ? (
          <Button size="sm" onPress={() => startEdit()}>
            Add rule
          </Button>
        ) : null}
      </View>
      <Caption>
        When a bank email's merchant or UPI handle matches, the transaction gets this payee and category without AI.
      </Caption>
      {inactive ? (
        <View style={layout.notice}>
          <TriangleAlert size={14} color={colors.warning} />
          <AppText variant="caption" style={[layout.grow, layout.textWarning]}>
            {inactive === 1 ? '1 rule has' : `${inactive} rules have`} no category, so the pipeline skips{' '}
            {inactive === 1 ? 'it' : 'them'}.
          </AppText>
        </View>
      ) : null}
      {editing === 'new' ? renderEditor() : null}
      {rules.map((rule) =>
        editing === rule.id ? (
          renderEditor(rule)
        ) : (
          <RuleCard
            key={rule.id}
            rule={rule}
            categoryName={
              rule.categoryId ? rule.categoryName ?? categoryNames[rule.categoryId] ?? 'Category' : 'No category'
            }
            onEdit={() => startEdit(rule)}
            onDelete={() => onDelete(rule)}
          />
        )
      )}
      {!rules.length && editing !== 'new' ? (
        <AppText variant="caption" tone="faint">
          No rules yet. Add the merchant name or UPI handle from this payee's bank emails.
        </AppText>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  card: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    padding: spacing.md
  },
  typeBadge: {
    borderRadius: radii.sm,
    paddingHorizontal: 6,
    paddingVertical: 1,
    backgroundColor: colors.primaryMuted
  },
  typePattern: {
    backgroundColor: 'rgba(144, 133, 233, 0.18)'
  },
  typeText: {
    fontSize: 11,
    color: colors.text
  },
  mono: {
    fontFamily: 'monospace'
  }
});
