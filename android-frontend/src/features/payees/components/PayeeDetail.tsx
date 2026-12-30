import { useState } from 'react';
import { Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { GitMerge, ReceiptText, Trash2, X } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { InitialAvatar } from '../../../components/InitialAvatar';
import { layout } from '../../../components/layout';
import { PickerOverlay } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, spacing } from '../../../theme';
import type { Payee, PayeeRule, PayeeStats } from '../types';
import { useCategoryNames } from '../useCategoryNames';
import { useIsOrdinaryPayee } from '../useIsOrdinaryPayee';
import { usePayeeActions } from '../usePayeeActions';
import { PayeeName } from './PayeeName';
import { PayeeRules } from './PayeeRules';
import { PayeeStatGrid } from './PayeeStatGrid';

export function PayeeDetail({
  payee,
  stats,
  rules,
  allRules,
  payees,
  onClose,
  onViewTransactions
}: {
  payee: Payee;
  stats?: PayeeStats;
  rules: PayeeRule[];
  allRules: PayeeRule[];
  payees: Payee[];
  onClose: () => void;
  onViewTransactions: () => void;
}) {
  const { names, options } = useCategoryNames();
  const count = stats?.transactionCount ?? 0;
  const actions = usePayeeActions(payee, count, rules.length, onClose);
  const [ruleCategory, setRuleCategory] = useState('');
  const [overlay, setOverlay] = useState<'category' | 'merge' | null>(null);
  const isOrdinaryPayee = useIsOrdinaryPayee();
  const isOrdinary = isOrdinaryPayee(payee);
  const isTransfer = Boolean(payee.transferAccountId);

  const mergeOptions = payees
    .filter((other) => other.id && other.id !== payee.id && isOrdinaryPayee(other))
    .sort((a, b) => a.name.localeCompare(b.name))
    .map((other) => ({ id: other.id as string, label: other.name }));

  return (
    <Modal
      visible
      transparent
      statusBarTranslucent
      navigationBarTranslucent
      animationType="slide"
      onRequestClose={() => (overlay ? setOverlay(null) : onClose())}
    >
      <SheetOverlay onClose={onClose} size="tall">
        <ScrollView contentContainerStyle={styles.detail} keyboardShouldPersistTaps="handled" showsVerticalScrollIndicator={false}>
          <View style={layout.rowMd}>
            <InitialAvatar name={payee.name} size={52} />
            <View style={layout.grow}>
              <PayeeName name={payee.name} editable={!isTransfer} onRename={actions.rename} />
              <Caption>
                {isTransfer
                  ? 'Transfer payee; it belongs to an account.'
                  : isOrdinary
                    ? 'Payee'
                    : "Marks your accounts' opening balances, so reports keep them out of income. It can't be merged, deleted or given rules."}
              </Caption>
            </View>
            <Pressable style={layout.iconButtonMd} onPress={onClose} accessibilityLabel="Close">
              <X size={18} color={colors.muted} />
            </Pressable>
          </View>

          <PayeeStatGrid stats={stats} topCategory={stats?.topCategoryId ? names[stats.topCategoryId] : undefined} />

          <View style={layout.rowSm}>
            <Button size="sm" variant="secondary" style={layout.grow} disabled={!count} onPress={onViewTransactions}>
              <View style={layout.rowSm}>
                <ReceiptText size={15} color={colors.text} />
                <AppText variant="caption" weight="semibold">
                  Transactions
                </AppText>
              </View>
            </Button>
            {isOrdinary ? (
              <>
                <Button size="sm" variant="secondary" style={layout.grow} onPress={() => setOverlay('merge')}>
                  <View style={layout.rowSm}>
                    <GitMerge size={15} color={colors.text} />
                    <AppText variant="caption" weight="semibold">
                      Merge into…
                    </AppText>
                  </View>
                </Button>
                <Pressable
                  style={[layout.iconButton, layout.tintDanger]}
                  onPress={actions.confirmDelete}
                  accessibilityLabel="Delete payee"
                >
                  <Trash2 size={17} color={colors.danger} />
                </Pressable>
              </>
            ) : null}
          </View>

          {isOrdinary ? (
            <PayeeRules
              payeeId={payee.id as string}
              rules={rules}
              allRules={allRules}
              categoryNames={names}
              defaultCategoryId={stats?.topCategoryId ?? ''}
              categoryId={ruleCategory}
              onCategoryChange={setRuleCategory}
              onPickCategory={() => setOverlay('category')}
              onSave={actions.saveRule}
              onDelete={actions.confirmDeleteRule}
              saving={actions.saving}
            />
          ) : null}
        </ScrollView>
      </SheetOverlay>

      {overlay === 'category' ? (
        <PickerOverlay
          title="Rule category"
          options={options}
          selectedId={ruleCategory || null}
          clearLabel="No category"
          searchPlaceholder="Search categories"
          onSelect={(id) => {
            setRuleCategory(id ?? '');
            setOverlay(null);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'merge' ? (
        <PickerOverlay
          title={`Merge ${payee.name} into`}
          options={mergeOptions}
          searchPlaceholder="Search payees"
          autoFocusSearch
          onSelect={(id) => {
            setOverlay(null);
            const target = payees.find((other) => other.id === id);
            if (id && target) actions.confirmMerge(target);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
  detail: {
    gap: spacing.lg,
    paddingBottom: spacing.xl
  }
});
