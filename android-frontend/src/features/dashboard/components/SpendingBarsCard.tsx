import { useAppSelector } from '../../../app/hooks';
import { Card } from '../../../components/Card';
import { PillBars } from '../../../components/Blocks';
import { selectMonthlySpending } from '../store/dashboardSlice';

export function SpendingBarsCard() {
  const months = useAppSelector(selectMonthlySpending);
  if (months.length < 2) return null;
  return (
    <Card>
      <PillBars title="Spending analytics" points={months.map((m) => ({ month: m.month, value: m.spending }))} />
    </Card>
  );
}
