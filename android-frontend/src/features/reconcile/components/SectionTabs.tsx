import { layout } from '../../../components/layout';
import { Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import type { StatementSectionReconciliation } from '../types';

export type Tab = 'missing' | 'matched' | 'ledgerOnly' | 'covered';

export function SectionTabs({
  section,
  tab,
  onChange
}: {
  section: StatementSectionReconciliation;
  tab: Tab;
  onChange: (tab: Tab) => void;
}) {
  const tabs: { id: Tab; label: string; count: number }[] = [
    { id: 'missing', label: 'Missing', count: section.missing.length },
    { id: 'matched', label: 'Matched', count: section.matched.length },
    { id: 'ledgerOnly', label: 'Not on statement', count: section.ledgerOnly.length },
    ...(section.covered.length ? [{ id: 'covered' as Tab, label: 'Covered by EMI', count: section.covered.length }] : [])
  ];

  return (
    <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.tabs}>
      {tabs.map((t) => {
        const active = tab === t.id;
        return (
          <Pressable key={t.id} style={[styles.tab, active && layout.tintPrimary]} onPress={() => onChange(t.id)}>
            <AppText variant="caption" weight="semibold" tone={active ? 'primary' : 'muted'}>
              {t.label}
            </AppText>
            <View style={[styles.count, t.id === 'missing' && t.count > 0 && layout.tintWarning]}>
              <AppText variant="caption" tabular style={styles.countText}>
                {t.count}
              </AppText>
            </View>
          </Pressable>
        );
      })}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  tabs: { gap: spacing.sm, paddingVertical: spacing.xs },
  tab: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    paddingHorizontal: spacing.md,
    height: 36,
    borderRadius: radii.full,
    backgroundColor: colors.surface
  },
  count: {
    minWidth: 22,
    paddingHorizontal: 6,
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong,
    alignItems: 'center'
  },
  countText: { fontSize: 12 }
});
