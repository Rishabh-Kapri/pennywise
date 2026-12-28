import { useCanEdit } from '../../sharing/useCanEdit';
import { useCallback, useMemo, useState } from 'react';
import { Alert, Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { useNavigation, useRoute, type RouteProp } from '@react-navigation/native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { ChevronLeft, Ellipsis, Plus } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AmountSheet } from '../../../components/AmountKeypad';
import { AppText } from '../../../components/AppText';
import { SectionHead } from '../../../components/Blocks';
import { Screen } from '../../../components/Screen';
import type { RootNavigation, RootStackParamList } from '../../../navigation/types';
import { chartSeries, colors, spacing } from '../../../theme';
import { formatCurrency, shiftMonth } from '../../../utils/date';
import { useTransactionEditor } from '../../transactions/hooks/useTransactionEditor';
import { createDraft } from '../../transactions/transactionDraft';
import { CategoryActionsSheet } from '../components/CategoryActionsSheet';
import { GoalCard } from '../components/GoalCard';
import { fetchAllCategoryGroups, fetchInflowAmount, updateCategoryBudget } from '../store/categorySlice';
import { useCategoryHistory, useCategoryTransactions } from '../hooks/useCategoryMonth';
import { CategoryTitle } from '../components/CategoryTitle';
import { EditableText } from '../components/EditableText';
import { SpendingCard } from '../components/SpendingCard';
import { CategoryTransactions } from '../components/CategoryTransactions';
import { DescriptionSheet } from '../components/DescriptionSheet';

/**
 * One category for the budget's selected month: spent against assigned, what's
 * available, six months of spending, and the month's transactions.
 */
export function CategoryScreen() {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const navigation = useNavigation<RootNavigation>();
  const { id } = useRoute<RouteProp<RootStackParamList, 'Category'>>().params;
  const month = useAppSelector((state) => state.budgets.selectedMonth);
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const refreshing = useAppSelector((state) => state.categories.loading === 'pending');
  const [revision, setRevision] = useState(0);
  const [assigning, setAssigning] = useState(false);
  const [describing, setDescribing] = useState<'description' | 'note' | null>(null);
  const [actions, setActions] = useState(false);
  const insets = useSafeAreaInsets();

  const found = useMemo(() => {
    const visible = groups.filter((group) => !group.isSystem);
    for (const [index, group] of visible.entries()) {
      const category = group.categories.find((item) => item.id === id);
      if (category)
        return {
          group,
          category,
          color: chartSeries[index % chartSeries.length]
        };
    }
    return null;
  }, [groups, id]);

  const history = useCategoryHistory(id, month, revision);
  const transactions = useCategoryTransactions(id, month, revision);

  const refresh = useCallback(() => {
    dispatch(fetchAllCategoryGroups(month));
    dispatch(fetchInflowAmount());
    setRevision((current) => current + 1);
  }, [dispatch, month]);
  const { openDraft, editor } = useTransactionEditor(refresh);

  if (!found) {
    return (
      <Screen>
        <Header title="Category" onBack={() => navigation.goBack()} />
        <AppText muted>This category isn't in the current budget month.</AppText>
      </Screen>
    );
  }

  const { group, category, color } = found;
  const budgeted = category.budgeted?.[month] ?? 0;
  const spent = Math.max(-(category.activity?.[month] ?? 0), 0);
  const available = category.balance?.[month] ?? 0;

  const previous = history.find((point) => point.month === shiftMonth(month, -1))?.value ?? 0;
  const change = previous > 0 ? ((spent - previous) / previous) * 100 : null;

  return (
    <View style={layout.canvas}>
      <Screen
        style={layout.gapMd}
        refreshControl={<RefreshControl refreshing={refreshing} onRefresh={refresh} tintColor={colors.primary} />}
      >
        <Header title="Category" onBack={() => navigation.goBack()} onMore={canEdit ? () => setActions(true) : undefined} />

        <CategoryTitle category={category} groupName={group.name} color={color} month={month} change={change} />

        <EditableText
          label="Description"
          value={category.description}
          placeholder="Say what belongs here, so new transactions get filed under it correctly."
          onPress={() => setDescribing('description')}
        />

        <SpendingCard spent={spent} budgeted={budgeted} available={available} color={color} history={history} />

        <GoalCard
          category={category}
          month={month}
          onAssign={async (next) => {
            const result = await dispatch(updateCategoryBudget({ categoryId: id, month, budgeted: next }));
            if (updateCategoryBudget.rejected.match(result)) Alert.alert('Could not save assignment', result.error.message);
          }}
        />

        <EditableText
          label="Note"
          value={category.note}
          placeholder="A note for yourself: account numbers, due dates, reminders."
          onPress={() => setDescribing('note')}
        />

        <SectionHead
          title="Transactions"
          onViewAll={() =>
            navigation.navigate('Main', {
              screen: 'Transactions',
              params: { categoryId: id, categoryName: category.name, month }
            })
          }
        />
        <CategoryTransactions
          categoryId={id}
          transactions={transactions}
          month={month}
          onOpen={(txn) => openDraft(createDraft(txn))}
        />
      </Screen>

      {canEdit && <View style={[styles.ctaWrap, { bottom: Math.max(insets.bottom, spacing.md) + spacing.sm }]} pointerEvents="box-none">
        <Pressable
          accessibilityRole="button"
          style={({ pressed }) => [styles.cta, pressed && layout.pressed]}
          onPress={() => setAssigning(true)}
        >
          <Plus size={18} color={colors.onHero} />
          <AppText weight="semibold" style={layout.textOnHero}>
            {budgeted > 0 ? 'Change assigned' : 'Assign money'}
          </AppText>
        </Pressable>
      </View>}

      <AmountSheet
        visible={canEdit && assigning}
        title={`Assign to ${category.name}`}
        subtitle={`${formatCurrency(available)} available · type a sum like 1200+300`}
        initialValue={budgeted}
        onClose={() => setAssigning(false)}
        onSave={async (next) => {
          if (next !== budgeted) {
            const result = await dispatch(updateCategoryBudget({ categoryId: id, month, budgeted: next }));
            if (updateCategoryBudget.rejected.match(result)) {
              Alert.alert('Could not save assignment', result.error.message ?? 'Try again.');
              return;
            }
          }
          setAssigning(false);
        }}
      />

      {describing ? (
        <DescriptionSheet
          field={describing}
          categoryId={id}
          categoryName={category.name}
          initial={(describing === 'note' ? category.note : category.description) ?? ''}
          onClose={() => setDescribing(null)}
        />
      ) : null}

      {actions ? <CategoryActionsSheet category={category} month={month} onClose={() => setActions(false)} /> : null}

      {editor}
    </View>
  );
}

function Header({ title, onBack, onMore }: { title: string; onBack: () => void; onMore?: () => void }) {
  return (
    <View style={styles.header}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Go back"
        style={({ pressed }) => [styles.back, pressed && layout.pressed]}
        onPress={onBack}
      >
        <ChevronLeft size={20} color={colors.text} />
      </Pressable>
      <AppText weight="semibold" style={styles.headerTitle}>
        {title}
      </AppText>
      {onMore ? (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Category actions"
          style={({ pressed }) => [styles.back, pressed && layout.pressed]}
          onPress={onMore}
        >
          <Ellipsis size={20} color={colors.text} />
        </Pressable>
      ) : (
        <View style={styles.back} />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  header: {
    flexDirection: 'row',
    alignItems: 'center'
  },
  headerTitle: {
    flex: 1,
    textAlign: 'center'
  },
  back: {
    width: 38,
    height: 38,
    borderRadius: 19,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surface
  },
  ctaWrap: {
    position: 'absolute',
    left: spacing.lg,
    right: spacing.lg
  },
  cta: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    height: 52,
    borderRadius: 26,
    backgroundColor: colors.hero,
    borderWidth: StyleSheet.hairlineWidth,
    borderColor: colors.heroBorder,
    elevation: 10,
    shadowColor: colors.shadow,
    shadowOffset: { width: 0, height: 6 },
    shadowOpacity: 0.25,
    shadowRadius: 14
  }
});
