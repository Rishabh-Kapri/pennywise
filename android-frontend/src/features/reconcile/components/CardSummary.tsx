import { layout } from '../../../components/layout';
import { StyleSheet, View } from 'react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { spacing } from '../../../theme';
import { longDay, money } from '../statementIdentity';
import type { StatementSectionReconciliation } from '../types';
import { points } from './rowParts';

const CHARGE_LABEL: Record<string, string> = { tax: 'GST and taxes', interest: 'Interest', fee: 'Fees' };
const lineCount = (count: number) => `${count} line${count === 1 ? '' : 's'}`;

function SummaryLine({ label, value, tone }: { label: string; value: string; tone?: 'success' }) {
  return (
    <View style={layout.rowMd}>
      <Caption style={layout.grow}>{label}</Caption>
      <AppText variant="caption" tone={tone} tabular>
        {value}
      </AppText>
    </View>
  );
}

/** What a card statement says beyond its rows: dues, charges, cashback, reward points. */
export function CardSummary({ section }: { section: StatementSectionReconciliation }) {
  const tiles = [
    section.totalDue !== undefined && {
      label: 'Total due',
      value: money(section.totalDue)
    },
    section.minimumDue !== undefined && {
      label: 'Minimum due',
      value: money(section.minimumDue)
    },
    section.dueDate && { label: 'Pay by', value: longDay(section.dueDate) },
    section.creditLimit !== undefined && {
      label: 'Credit limit',
      value: money(section.creditLimit)
    }
  ].filter(Boolean) as { label: string; value: string }[];
  const charges = section.charges ?? [];
  const rewards = section.rewards;
  const rewardRows = rewards
    ? ([
        ['Opening', rewards.opening],
        ['Earned', rewards.earned],
        ['Redeemed', rewards.redeemed],
        ['Expired', rewards.expired],
        ['Closing', rewards.closing]
      ].filter(([, v]) => v !== undefined) as [string, number][])
    : [];

  if (!tiles.length && !charges.length && !section.cashback && !rewardRows.length && section.rewardPointsOnRows === undefined) {
    return null;
  }

  return (
    <View style={layout.gapSm}>
      {tiles.length ? (
        <View style={layout.wrap}>
          {tiles.map((t) => (
            <Card key={t.label} style={styles.tile}>
              <Caption>{t.label}</Caption>
              <AppText weight="semibold" tabular>
                {t.value}
              </AppText>
            </Card>
          ))}
        </View>
      ) : null}
      {charges.length || section.cashback ? (
        <Card style={styles.panel}>
          <AppText weight="semibold">
            {section.cashback && charges.length ? 'Charges and cashback' : section.cashback ? 'Cashback' : 'Charges'}
          </AppText>
          {charges.map((c) => (
            <SummaryLine
              key={c.kind}
              label={`${CHARGE_LABEL[c.kind] ?? c.kind} · ${lineCount(c.count)}`}
              value={money(c.amount)}
            />
          ))}
          {section.cashback ? (
            <SummaryLine
              label={`Cashback received · ${lineCount(section.cashback.count)}`}
              value={`+ ${money(section.cashback.amount)}`}
              tone="success"
            />
          ) : null}
        </Card>
      ) : null}
      {rewardRows.length || section.rewardPointsOnRows !== undefined ? (
        <Card style={styles.panel}>
          <AppText weight="semibold">Reward points</AppText>
          {rewardRows.map(([label, value]) => (
            <SummaryLine key={label} label={label} value={points(value)} />
          ))}
          {section.rewardPointsOnRows !== undefined ? (
            <SummaryLine label="On this statement's rows" value={points(section.rewardPointsOnRows)} />
          ) : null}
        </Card>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  tile: { flexGrow: 1, flexBasis: '45%', padding: spacing.md, gap: 2 },
  panel: { padding: spacing.md, gap: spacing.sm }
});
