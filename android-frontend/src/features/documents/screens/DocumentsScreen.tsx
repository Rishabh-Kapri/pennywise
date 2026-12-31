import { useState } from 'react';
import { ActivityIndicator, FlatList, Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { ChevronLeft, Files, LayoutGrid, List } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { EmptyState } from '../../../components/EmptyState';
import { SearchField } from '../../../components/SearchField';
import { Screen } from '../../../components/Screen';
import { colors, radii, spacing } from '../../../theme';
import { useDocumentLibrary } from '../hooks/useDocumentLibrary';
import { useDocumentFilters } from '../hooks/useDocumentFilters';
import { DocumentViewer } from '../components/DocumentViewer';
import type { DocumentListItem } from '../types';
import { DocumentFilterChips } from '../components/DocumentFilterChips';
import { DocumentRow } from '../components/DocumentRow';
import { DocumentTile } from '../components/DocumentTile';
import { EmailedReceiptsCard } from '../components/EmailedReceiptsCard';
import { ReceiptAutomationCard } from '../components/ReceiptAutomationCard';
import { useCanEdit } from '../../sharing/useCanEdit';
import { DocumentDetail } from '../components/DocumentDetail';

/** Every receipt in the budget with what was read off it, searchable and filterable. */
export function DocumentsScreen() {
  const navigation = useNavigation();
  const { filters, searchInput, setSearchInput, period, hasActiveFilters, applyKind, applyPeriod, clear } =
    useDocumentFilters();
  const canEdit = useCanEdit();
  const [grid, setGrid] = useState(false);
  const [selected, setSelected] = useState<DocumentListItem | null>(null);
  const [viewing, setViewing] = useState<DocumentListItem | null>(null);

  const {
    documents,
    thumbnails,
    total,
    hasMore,
    isLoading,
    isLoadingMore,
    isRefreshing,
    error,
    loadMore,
    refresh,
    remove,
    read,
    pending
  } = useDocumentLibrary(filters);

  return (
    <Screen scroll={false} style={layout.gapMd}>
      <View style={layout.rowMd}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Go back"
          style={({ pressed }) => [layout.iconButton, pressed && layout.pressed]}
          onPress={() => navigation.goBack()}
        >
          <ChevronLeft size={20} color={colors.text} />
        </Pressable>
        <View style={styles.headerText}>
          <AppText variant="title">Documents</AppText>
          <Caption>{isLoading ? 'Loading receipts…' : `${total} ${total === 1 ? 'receipt' : 'receipts'}`}</Caption>
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={grid ? 'Show details' : 'Show as a grid'}
          style={({ pressed }) => [layout.iconButton, pressed && layout.pressed]}
          onPress={() => setGrid((now) => !now)}
        >
          {grid ? <List size={18} color={colors.text} /> : <LayoutGrid size={18} color={colors.text} />}
        </Pressable>
      </View>

      <SearchField
        value={searchInput}
        onChangeText={setSearchInput}
        placeholder="Search by payee, item or file name"
        inputStyle={styles.searchInput}
      />

      <DocumentFilterChips kind={filters.kind} period={period} onKind={applyKind} onPeriod={applyPeriod} />

      {error ? (
        <AppText variant="caption" tone="danger" style={styles.error}>
          {error}
        </AppText>
      ) : null}

      {isLoading ? (
        <View style={styles.loading}>
          <ActivityIndicator color={colors.primary} />
        </View>
      ) : (
        <FlatList
          key={grid ? 'grid' : 'list'}
          data={documents}
          numColumns={grid ? 2 : 1}
          keyExtractor={(item) => item.id}
          columnWrapperStyle={grid ? layout.gapMd : undefined}
          ListHeaderComponent={
            <View style={layout.gapMd}>
              <ReceiptAutomationCard pending={pending} onQueued={refresh} />
              <EmailedReceiptsCard onAttached={refresh} />
            </View>
          }
          contentContainerStyle={styles.listContent}
          showsVerticalScrollIndicator={false}
          refreshControl={
            <RefreshControl refreshing={isRefreshing} onRefresh={refresh} tintColor={colors.primary} />
          }
          ListEmptyComponent={
            <EmptyState
              icon={<Files size={26} color={colors.primary} />}
              title={hasActiveFilters ? 'No matches' : 'No receipts yet'}
              body={
                hasActiveFilters
                  ? 'Nothing matches these filters. Try clearing them.'
                  : 'Scan a bill from any transaction and it will show up here.'
              }
            />
          }
          ListFooterComponent={
            isLoadingMore ? (
              <View style={styles.footerLoading}>
                <ActivityIndicator color={colors.primary} />
              </View>
            ) : null
          }
          onEndReachedThreshold={0.4}
          onEndReached={() => {
            if (hasMore) loadMore();
          }}
          renderItem={({ item }) =>
            grid ? (
              <DocumentTile doc={item} thumbnail={thumbnails[item.id]} onPress={() => setSelected(item)} />
            ) : (
              <DocumentRow
                doc={item}
                thumbnail={thumbnails[item.id]}
                canEdit={canEdit}
                onPress={() => setSelected(item)}
                onRead={(pick) => void read(item, pick)}
              />
            )
          }
        />
      )}

      {hasActiveFilters && documents.length === 0 && !isLoading ? (
        <Pressable style={({ pressed }) => [styles.clearButton, pressed && layout.pressed]} onPress={clear}>
          <AppText variant="caption" weight="semibold" tone="primary">
            Clear filters
          </AppText>
        </Pressable>
      ) : null}

      {selected ? (
        <DocumentDetail
          doc={selected}
          thumbnail={thumbnails[selected.id]}
          onClose={() => setSelected(null)}
          onDelete={() => void remove(selected.id)}
          onView={() => setViewing(selected)}
        />
      ) : null}

      {viewing ? (
        <DocumentViewer
          doc={viewing}
          title={viewing.payeeName || viewing.fileName}
          onClose={() => setViewing(null)}
        />
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  headerText: {
    flex: 1,
    gap: 1
  },
  searchInput: {
    fontSize: 14,
    paddingVertical: 0
  },
  listContent: {
    paddingBottom: spacing.xxl,
    gap: spacing.md
  },
  loading: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center'
  },
  footerLoading: {
    paddingVertical: spacing.lg,
    alignItems: 'center'
  },
  error: {
    paddingHorizontal: spacing.xs
  },
  clearButton: {
    alignSelf: 'center',
    paddingHorizontal: spacing.xl,
    paddingVertical: spacing.md,
    borderRadius: radii.full,
    backgroundColor: colors.primaryMuted,
    marginBottom: spacing.lg
  }
});
