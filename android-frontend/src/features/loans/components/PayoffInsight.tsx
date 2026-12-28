import { layout } from '../../../components/layout';
import { View } from 'react-native';
import { Lightbulb } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { formatCurrency } from '../../../utils/date';
import { colors } from '../../../theme';
import { formatPayoffDuration } from '../utils/payoffCalculator';
import type { LoanProgress } from '../useLoanProgress';

export function PayoffInsight({ progress, monthlyPayment }: { progress: LoanProgress; monthlyPayment: number }) {
  const { exact, projection } = progress;
  return (
    <Card style={layout.gapMd}>
      <View style={layout.rowSm}>
        <Lightbulb size={18} color={colors.warning} />
        <AppText variant="heading">Payoff insight</AppText>
      </View>
      {exact && projection.nextInterest > 0 && monthlyPayment > 0 ? (
        <AppText muted>
          Right now{' '}
          <AppText weight="semibold">{formatCurrency(projection.nextInterest)}</AppText> of each{' '}
          {formatCurrency(monthlyPayment)} payment (
          {Math.round(Math.min(projection.nextInterest / monthlyPayment, 1) * 100)}%) goes to interest.
          That share shrinks as the principal does, so extra payments early on save the most.
        </AppText>
      ) : null}
      <AppText muted>
        At <AppText weight="semibold">{formatCurrency(monthlyPayment)}</AppText> a month you'll be done in{' '}
        <AppText weight="semibold">{formatPayoffDuration(projection.months)}</AppText>
        {Number.isFinite(projection.totalInterest) ? (
          <>
            , paying <AppText weight="semibold">{formatCurrency(projection.totalInterest)}</AppText> more in
            interest.
          </>
        ) : (
          '.'
        )}
      </AppText>
    </Card>
  );
}
