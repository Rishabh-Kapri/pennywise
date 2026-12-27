import { layout } from '../../../components/layout';
import { useState, type ComponentProps } from 'react';
import { ActivityIndicator, Alert, Pressable, StyleSheet, TextInput, View } from 'react-native';
import { Link2, Unlink } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { colors, spacing } from '../../../theme';
import { money, shortDay, signedMoney } from '../statementIdentity';
import { signedAmount, type StatementDifferenceRequest, type StatementMatch, type StatementRow } from '../types';
import { errorText } from '../../../utils/errors';
import { CategoryButton, type CategoryTarget } from './CategoryButton';
import { Amount, Badge, Empty, NotEMIUndo, PageButton, PointsBadge, rowStyles } from './rowParts';

function MatchedRow({
  match,
  busy,
  categoryName,
  onPickCategory,
  onLinkMore,
  onUnlink,
  onSetEMI,
  onAddDifference,
  onShowPage
}: {
  match: StatementMatch;
  busy: boolean;
  categoryName: Record<string, string>;
  onPickCategory: (target: CategoryTarget) => void;
  /** `linked` is what the row's transactions already add up to */
  onLinkMore: (linked: number) => void;
  onUnlink: () => void;
  onSetEMI: (rowId: string, emi: boolean | null) => Promise<void>;
  onAddDifference: (rowId: string, body: StatementDifferenceRequest) => Promise<void>;
  onShowPage?: (page: number) => void;
}) {
  const { row, transaction, others, linked, difference, dateDiffDays } = match;
  return (
    <Card style={rowStyles.rowCard}>
      <View style={rowStyles.rowTop}>
        <View style={layout.grow}>
          <AppText weight="medium" numberOfLines={2}>
            {row.description}
          </AppText>
          <Caption numberOfLines={2}>
            {shortDay(row.date)} · {transaction.payeeName || transaction.note || 'Transaction'}
            {others?.map((o) => ` + ${o.payeeName || 'Transaction'} ${money(o.amount)}`).join('')}
          </Caption>
          <View style={rowStyles.badges}>
            <PageButton row={row} onShowPage={onShowPage} />
            <PointsBadge row={row} />
            <NotEMIUndo row={row} onSetEMI={onSetEMI} />
            {linked ? <Badge>linked by you</Badge> : null}
            {dateDiffDays > 0 ? (
              <Badge>{`${dateDiffDays} day${dateDiffDays === 1 ? '' : 's'} apart`}</Badge>
            ) : null}
            {transaction.status === 'UNAPPROVED' ? <Badge>unapproved</Badge> : null}
            {match.kind === 'amount_differs' && !linked ? (
              <Badge tone="warning">{`Pennywise has ${money(transaction.amount)}`}</Badge>
            ) : null}
          </View>
        </View>
        <View style={rowStyles.amountCol}>
          <Amount value={signedAmount(row)} strong />
          {linked && difference ? (
            <Pressable
              accessibilityLabel={`Link more transactions to ${row.description}`}
              hitSlop={8}
              disabled={busy}
              onPress={() =>
                onLinkMore([transaction, ...(others ?? [])].reduce((sum, t) => sum + t.amount, 0))
              }
            >
              <Link2 size={17} color={colors.primary} />
            </Pressable>
          ) : null}
          {linked ? (
            <Pressable
              accessibilityLabel={`Unlink ${row.description}`}
              hitSlop={8}
              disabled={busy}
              onPress={onUnlink}
            >
              <Unlink size={17} color={colors.muted} />
            </Pressable>
          ) : null}
        </View>
      </View>
      {linked && difference ? (
        <DifferenceForm
          difference={difference}
          categoryName={categoryName}
          onPickCategory={onPickCategory}
          onAdd={(body) => onAddDifference(row.id, body)}
        />
      ) : null}
    </Card>
  );
}

export function MatchedRows({
  matches,
  onLinkMore,
  onUnlink,
  ...rest
}: {
  matches: StatementMatch[];
  onLinkMore: (row: StatementRow, linked: number) => void;
  onUnlink: (row: StatementRow) => void;
} & Omit<ComponentProps<typeof MatchedRow>, 'match' | 'onLinkMore' | 'onUnlink'>) {
  if (matches.length === 0)
    return <Empty title="Nothing matched yet" body="No statement row lines up with a transaction in this account." />;
  return (
    <View style={layout.gapSm}>
      {matches.map((match) => (
        <MatchedRow
          key={match.row.id}
          match={match}
          onLinkMore={(linked) => onLinkMore(match.row, linked)}
          onUnlink={() => onUnlink(match.row)}
          {...rest}
        />
      ))}
    </View>
  );
}

/** Books what a linked row's transactions are short of it, as its own unapproved transaction. */
function DifferenceForm({
  difference,
  categoryName,
  onPickCategory,
  onAdd
}: {
  difference: number;
  categoryName: Record<string, string>;
  onPickCategory: (target: CategoryTarget) => void;
  onAdd: (body: StatementDifferenceRequest) => Promise<void>;
}) {
  const [payeeName, setPayeeName] = useState('');
  const [categoryId, setCategoryId] = useState('');
  const [busy, setBusy] = useState(false);

  const add = async () => {
    setBusy(true);
    try {
      await onAdd({
        payeeName: payeeName.trim(),
        categoryId: categoryId || undefined
      });
    } catch (err) {
      Alert.alert("Couldn't add the difference", errorText(err, String(err)));
      setBusy(false);
    }
  };

  return (
    <View style={styles.difference}>
      <AppText variant="caption">
        {difference > 0 ? 'Statement has' : 'Pennywise has'}{' '}
        <AppText variant="caption" weight="semibold" tabular>
          {money(Math.abs(difference))}
        </AppText>{' '}
        more. Add it as its own transaction:
      </AppText>
      <View style={layout.rowSm}>
        <TextInput
          value={payeeName}
          onChangeText={setPayeeName}
          placeholder="Payee, e.g. CRED"
          placeholderTextColor={colors.faint}
          style={[rowStyles.input, layout.grow]}
        />
        <CategoryButton
          categoryId={categoryId}
          categoryName={categoryName}
          placeholder="Category"
          onPress={() => onPickCategory({ current: categoryId, onSelect: setCategoryId })}
        />
      </View>
      <Button size="sm" variant="secondary" disabled={busy || !payeeName.trim()} onPress={() => void add()}>
        {busy ? <ActivityIndicator color={colors.text} /> : `Add ${signedMoney(difference)}`}
      </Button>
    </View>
  );
}

const styles = StyleSheet.create({
  difference: {
    gap: spacing.sm,
    paddingTop: spacing.sm,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  }
});
