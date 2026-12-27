import { useEffect, useState } from 'react';
import { FlatList, Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import type { BottomTabNavigationProp } from '@react-navigation/bottom-tabs';
import { ArrowRight, GitMerge, ListFilter, Plus, Users } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Segmented } from '../../../components/charts';
import { EmptyState } from '../../../components/EmptyState';
import { layout } from '../../../components/layout';
import { Screen } from '../../../components/Screen';
import { SearchField } from '../../../components/SearchField';
import { StackHeader } from '../../../components/StackHeader';
import type { AppTabParamList } from '../../../navigation/types';
import { colors, radii, spacing } from '../../../theme';
import { DuplicateGroups } from '../components/DuplicateGroups';
import { NewPayeeSheet } from '../components/NewPayeeSheet';
import { PayeeDetail } from '../components/PayeeDetail';
import { PayeeFilters } from '../components/PayeeFilters';
import { PayeeRow } from '../components/PayeeRow';
import { refreshPayeeData } from '../store/payeeSlice';
import { usePayeeList, type Filter, type Sort } from '../usePayeeList';

const SORTS = [
  { value: 'name', label: 'A–Z' },
  { value: 'used', label: 'Most used' },
  { value: 'recent', label: 'Recent' },
  { value: 'spend', label: 'Spend' }
] as const;

export function PayeesScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<BottomTabNavigationProp<AppTabParamList>>();
  const [query, setQuery] = useState('');
  const [filter, setFilter] = useState<Filter>('all');
  const [sort, setSort] = useState<Sort>('name');
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [showSort, setShowSort] = useState(false);
  const { payees, rows, rules, rulesByPayee, statsById, duplicateGroups, counts, loading } = usePayeeList(filter, sort, query);

  useEffect(() => {
    dispatch(refreshPayeeData());
  }, [dispatch]);

  const selected = payees.find((payee) => payee.id === selectedId) ?? null;

  return (
    <Screen scroll={false} style={layout.gapMd}>
      <StackHeader
        title="Payees"
        subtitle={`${counts.all} payees · ${rules.length} rules`}
        right={
          <View style={layout.rowSm}>
            <Pressable
              accessibilityLabel="Sort"
              style={({ pressed }) => [styles.roundButton, showSort && layout.tintPrimary, pressed && layout.pressed]}
              onPress={() => setShowSort((open) => !open)}
            >
              <ListFilter size={19} color={showSort ? colors.primary : colors.text} />
            </Pressable>
            <Pressable
              accessibilityLabel="Add payee"
              style={({ pressed }) => [styles.roundButton, styles.addButton, pressed && layout.pressed]}
              onPress={() => setCreating(true)}
            >
              <Plus size={22} color={colors.onPrimary} />
            </Pressable>
          </View>
        }
      />

      <SearchField
        value={query}
        onChangeText={setQuery}
        placeholder="Search payees and rule strings"
        style={styles.search}
      />

      {showSort ? <Segmented options={SORTS} value={sort} onChange={setSort} /> : null}

      <PayeeFilters filter={filter} counts={counts} onChange={setFilter} />

      {filter === 'duplicates' ? (
        <DuplicateGroups groups={duplicateGroups} payees={payees} statsById={statsById} onOpen={setSelectedId} />
      ) : (
        <FlatList
          data={rows}
          keyExtractor={(item) => item.id as string}
          renderItem={({ item }) => (
            <PayeeRow
              payee={item}
              stats={statsById[item.id as string]}
              onPress={() => setSelectedId(item.id as string)}
            />
          )}
          contentContainerStyle={styles.list}
          keyboardShouldPersistTaps="handled"
          refreshControl={
            <RefreshControl
              refreshing={loading === 'pending'}
              onRefresh={() => dispatch(refreshPayeeData())}
              tintColor={colors.primary}
            />
          }
          ListHeaderComponent={
            counts.duplicates && filter === 'all' && !query ? (
              <Pressable style={styles.banner} onPress={() => setFilter('duplicates')}>
                <GitMerge size={16} color={colors.primary} />
                <AppText variant="caption" weight="semibold" tone="primary" style={layout.grow}>
                  {duplicateGroups.length} possible duplicate {duplicateGroups.length === 1 ? 'group' : 'groups'}
                </AppText>
                <ArrowRight size={14} color={colors.primary} />
              </Pressable>
            ) : null
          }
          ListEmptyComponent={
            <EmptyState
              icon={<Users size={26} color={colors.primary} />}
              title={query ? 'No matches' : 'Nothing here'}
              body={query ? 'No payee or rule string matches the search.' : 'No payees in this view.'}
            />
          }
        />
      )}

      {selected ? (
        <PayeeDetail
          key={selected.id}
          payee={selected}
          stats={statsById[selected.id as string]}
          rules={rulesByPayee[selected.id as string] ?? []}
          allRules={rules}
          payees={payees}
          onClose={() => setSelectedId(null)}
          onViewTransactions={() => {
            setSelectedId(null);
            navigation.navigate('Transactions', { payeeId: selected.id, payeeName: selected.name });
          }}
        />
      ) : null}

      <NewPayeeSheet visible={creating} payees={payees} onClose={() => setCreating(false)} onOpen={setSelectedId} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  roundButton: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surface
  },
  addButton: {
    backgroundColor: colors.primary
  },
  search: {
    minHeight: 46
  },
  list: {
    gap: spacing.xs,
    paddingBottom: spacing.xxl
  },
  banner: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    borderRadius: radii.md,
    backgroundColor: colors.primaryMuted,
    padding: spacing.md,
    marginBottom: spacing.sm
  }
});
