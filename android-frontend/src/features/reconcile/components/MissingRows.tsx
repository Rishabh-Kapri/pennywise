import { layout } from '../../../components/layout';
import type { MissingDrafts, RowDraft } from '../useMissingDrafts';
import { ActivityIndicator, Pressable, StyleSheet, TextInput, View } from 'react-native';
import { Check, Link2 } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { colors, radii } from '../../../theme';
import { shortDay } from '../statementIdentity';
import { signedAmount, type StatementRow } from '../types';
import { CategoryButton, type CategoryTarget } from './CategoryButton';
import { Amount, Empty, NotEMIUndo, PageButton, PointsBadge, rowStyles } from './rowParts';

function MissingRow({
  row,
  draft,
  onChange,
  categoryName,
  onPickCategory,
  onLink,
  onSetEMI,
  onShowPage
}: {
  row: StatementRow;
  draft: RowDraft;
  onChange: (patch: Partial<RowDraft>) => void;
  categoryName: Record<string, string>;
  onPickCategory: (target: CategoryTarget) => void;
  onLink: () => void;
  onSetEMI: (rowId: string, emi: boolean | null) => Promise<void>;
  onShowPage?: (page: number) => void;
}) {
  return (
    <Card style={[rowStyles.rowCard, draft.selected && layout.tintPrimary]}>
      <View style={rowStyles.rowTop}>
        <Pressable
          accessibilityRole="checkbox"
          accessibilityState={{ checked: draft.selected }}
          accessibilityLabel={`Select ${row.description}`}
          hitSlop={8}
          style={[styles.check, draft.selected && styles.checkOn]}
          onPress={() => onChange({ selected: !draft.selected })}
        >
          {draft.selected ? <Check size={14} color={colors.onPrimary} /> : null}
        </Pressable>
        <View style={layout.grow}>
          <AppText weight="medium" numberOfLines={2}>
            {row.description}
          </AppText>
          <Caption>
            {shortDay(row.date)}
            {row.reference ? ` · Ref ${row.reference}` : ''}
            {row.chargeKind ? ` · ${row.chargeKind}` : ''}
            {row.directionCorrected ? ' · direction fixed' : ''}
          </Caption>
          <View style={rowStyles.badges}>
            <PageButton row={row} onShowPage={onShowPage} />
            <PointsBadge row={row} />
            <NotEMIUndo row={row} onSetEMI={onSetEMI} />
          </View>
        </View>
        <Amount value={signedAmount(row)} strong />
      </View>
      <View style={layout.rowSm}>
        <TextInput
          value={draft.payeeName}
          onChangeText={(payeeName) => onChange({ payeeName })}
          placeholder="Payee"
          placeholderTextColor={colors.faint}
          style={[rowStyles.input, layout.grow]}
        />
        <CategoryButton
          categoryId={draft.categoryId}
          categoryName={categoryName}
          placeholder="Uncategorized"
          onPress={() => onPickCategory({ current: draft.categoryId, onSelect: (categoryId) => onChange({ categoryId }) })}
        />
        <Pressable
          accessibilityLabel={`Link ${row.description} to a transaction`}
          style={({ pressed }) => [styles.iconButton, pressed && rowStyles.pressed]}
          onPress={onLink}
        >
          <Link2 size={18} color={colors.primary} />
        </Pressable>
      </View>
    </Card>
  );
}

/** Rows on the statement that aren't in Pennywise, to add or to link by hand. */
export function MissingRows({
  rows,
  drafts,
  busy,
  categoryName,
  onPickCategory,
  onAdd,
  onLink,
  onSetEMI,
  onShowPage
}: {
  rows: StatementRow[];
  drafts: MissingDrafts;
  busy: boolean;
  categoryName: Record<string, string>;
  onPickCategory: (target: CategoryTarget) => void;
  /** add the ticked rows */
  onAdd: () => void;
  onLink: (row: StatementRow) => void;
  onSetEMI: (rowId: string, emi: boolean | null) => Promise<void>;
  onShowPage?: (page: number) => void;
}) {
  const count = drafts.selected.length;
  if (rows.length === 0) return <Empty title="Nothing missing" body="Every row on the statement is in Pennywise." />;
  return (
    <View style={layout.gapSm}>
      <Caption>
        On the statement but not in Pennywise. Tick the ones to add; they're created unapproved. Or link one to a
        transaction that's already there.
      </Caption>
      {count > 0 ? (
        <Button disabled={busy} onPress={onAdd}>
          {busy ? (
            <ActivityIndicator color={colors.onPrimary} />
          ) : count > 1 ? (
            `Add ${count} transactions`
          ) : (
            'Add transaction'
          )}
        </Button>
      ) : null}
      {rows.map((row) => (
        <MissingRow
          key={row.id}
          row={row}
          draft={drafts.draftFor(row)}
          onChange={(patch) => drafts.update(row, patch)}
          categoryName={categoryName}
          onPickCategory={onPickCategory}
          onLink={() => onLink(row)}
          onSetEMI={onSetEMI}
          onShowPage={onShowPage}
        />
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  check: {
    width: 22,
    height: 22,
    marginTop: 2,
    borderRadius: 6,
    borderWidth: 1.5,
    borderColor: colors.faint,
    alignItems: 'center',
    justifyContent: 'center'
  },
  checkOn: { backgroundColor: colors.primary, borderColor: colors.primary },
  iconButton: {
    width: 42,
    height: 42,
    borderRadius: radii.sm,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.primaryMuted
  }
});
