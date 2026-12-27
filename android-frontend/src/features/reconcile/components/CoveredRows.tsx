import { layout } from '../../../components/layout';
import { Pressable, View } from 'react-native';
import { Link2 } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { colors } from '../../../theme';
import { shortDay } from '../statementIdentity';
import { signedAmount, type StatementRow } from '../types';
import { Amount, PageButton, PointsBadge, rowStyles } from './rowParts';

/** Rows left out of Missing because they're instalments of a purchase already in the budget. */
export function CoveredRows({
  rows,
  busy,
  onNotEMI,
  onLink,
  onShowPage
}: {
  rows: StatementRow[];
  busy: boolean;
  onNotEMI: (row: StatementRow) => void;
  onLink: (row: StatementRow) => void;
  onShowPage?: (page: number) => void;
}) {
  return (
    <View style={layout.gapSm}>
      <Caption>
        EMI instalments on this statement. They pay off purchases already in your budget, so they aren't missing. If one isn't
        an instalment, tap Not an EMI and it's matched like any purchase. If you track an EMI as its own transaction, link the
        row to it.
      </Caption>
      {rows.map((row) => (
        <Card key={row.id} style={rowStyles.rowCard}>
          <View style={rowStyles.rowTop}>
            <View style={layout.grow}>
              <AppText weight="medium" numberOfLines={2}>
                {row.description}
              </AppText>
              <Caption>{shortDay(row.date)}</Caption>
              <View style={rowStyles.badges}>
                <PageButton row={row} onShowPage={onShowPage} />
                <PointsBadge row={row} />
              </View>
            </View>
            <View style={rowStyles.amountCol}>
              <Amount value={signedAmount(row)} />
              <Button
                size="sm"
                variant="secondary"
                disabled={busy}
                onPress={() => onNotEMI(row)}
              >
                Not an EMI
              </Button>
              <Pressable
                accessibilityLabel={`Link ${row.description} to a transaction`}
                hitSlop={8}
                disabled={busy}
                onPress={() => onLink(row)}
              >
                <Link2 size={18} color={colors.primary} />
              </Pressable>
            </View>
          </View>
        </Card>
      ))}
    </View>
  );
}
