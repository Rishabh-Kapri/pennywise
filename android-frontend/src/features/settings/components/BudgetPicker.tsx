import { Pressable, StyleSheet, View } from 'react-native';
import { Check } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { Card } from '../../../components/Card';
import { AppText, Caption } from '../../../components/AppText';
import {
  selectAllBudgets,
  selectSelectedBudget,
  setSelectedBudget,
  updateBudgetSelection
} from '../../budget/store/budgetSlice';
import { colors, spacing } from '../../../theme';

export function BudgetPicker() {
  const dispatch = useAppDispatch();
  const budgets = useAppSelector(selectAllBudgets);
  const selectedBudget = useAppSelector(selectSelectedBudget);

  const chooseBudget = (budgetId?: string) => {
    const budget = budgets.find((item) => item.id === budgetId);
    if (!budget) return;
    dispatch(setSelectedBudget(budget));
    dispatch(updateBudgetSelection({ budget, isSelected: true }));
  };

  return (
    <Card style={layout.padYXs}>
      {budgets.map((budget, index) => {
        const selected = budget.id === selectedBudget?.id;
        return (
          <Pressable
            key={budget.id ?? budget.name}
            onPress={() => chooseBudget(budget.id)}
            android_ripple={{ color: colors.surfaceStrong }}
            style={({ pressed }) => [styles.budgetRow, index > 0 && layout.dividerTop, pressed && layout.pressed]}
          >
            <View style={styles.budgetMain}>
              <AppText weight="medium">{budget.name}</AppText>
              <Caption>{selected ? 'Selected budget' : 'Tap to switch'}</Caption>
            </View>
            {selected ? (
              <View style={styles.selectedBadge}>
                <Check size={13} color={colors.primary} />
              </View>
            ) : null}
          </Pressable>
        );
      })}
    </Card>
  );
}

const styles = StyleSheet.create({
  budgetRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
    paddingVertical: spacing.md
  },
  budgetMain: {
    flex: 1,
    gap: 1
  },
  selectedBadge: {
    width: 26,
    height: 26,
    borderRadius: 13,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.primaryMuted
  }
});
