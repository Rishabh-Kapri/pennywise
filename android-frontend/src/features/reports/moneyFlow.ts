import { chartColors } from '../../theme';
import { formatCurrency } from '../../utils/date';
import { formatPercent, shareOfIncome, type CashFlowSummary } from './cashFlow';

export type FlowItem = { key: string; label: string; value: number; color: string; hint?: string };

/** Where the period's money came from and went, on one scale so the two bars compare. */
export function moneyFlow(summary: CashFlowSummary) {
  const sources: FlowItem[] = [
    { key: 'income', label: 'Earned income', value: summary.income, color: chartColors.income },
    {
      key: 'withdrawn',
      label: 'Taken out of investments',
      hint: 'Sold funds, stocks, FDs and other asset accounts',
      value: summary.withdrawn,
      color: chartColors.invested
    },
    { key: 'borrowed', label: 'Borrowed', value: summary.borrowed, color: chartColors.debt },
    {
      key: 'cash',
      label: 'From account balances',
      hint: 'Spent out of money you already had',
      value: Math.max(-summary.cashChange, 0),
      color: chartColors.cash
    }
  ];
  const uses: FlowItem[] = [
    { key: 'spending', label: 'Spending', value: summary.spending, color: chartColors.spending },
    { key: 'oneOff', label: 'One-off spending', value: summary.oneOff, color: chartColors.oneOff },
    {
      key: 'invested',
      label: 'Saved & invested',
      hint: summary.savedInGroups > 0 ? `Includes ${formatCurrency(summary.savedInGroups)} from saving groups` : undefined,
      value: summary.invested,
      color: chartColors.invested
    },
    { key: 'debt', label: 'Debt payments', value: summary.debtPaid, color: chartColors.debt },
    { key: 'kept', label: 'Kept in accounts', value: Math.max(summary.cashChange, 0), color: chartColors.cash }
  ];
  const scale = Math.max(
    sources.reduce((sum, s) => sum + Math.max(s.value, 0), 0),
    uses.reduce((sum, s) => sum + Math.max(s.value, 0), 0),
    1
  );
  return { sources, uses, scale };
}

export function insight(summary: CashFlowSummary): string {
  const totalSpent = summary.spending + summary.oneOff;
  if (summary.income <= 0) {
    return totalSpent > 0
      ? `No earned income was recorded, and ${formatCurrency(totalSpent)} was spent.`
      : 'Nothing was earned or spent in this period.';
  }
  const parts: string[] = [];
  const share = formatPercent(shareOfIncome(totalSpent, summary.income));
  if (totalSpent <= summary.income) {
    parts.push(
      `You spent ${share} of what you earned and kept ${formatPercent(shareOfIncome(summary.income - totalSpent, summary.income))}.`
    );
  } else {
    const funders = [
      summary.withdrawn > 0 && `${formatCurrency(summary.withdrawn)} taken out of investments`,
      summary.borrowed > 0 && `${formatCurrency(summary.borrowed)} borrowed`
    ].filter(Boolean);
    parts.push(
      `You spent ${share} of what you earned, ${formatCurrency(totalSpent - summary.income)} more than came in` +
        (funders.length > 0 ? `, covered by ${funders.join(' and ')}.` : '.')
    );
  }
  if (summary.oneOff > 0) {
    parts.push(
      `Leaving out ${formatCurrency(summary.oneOff)} of one-off spending, everyday spending was ${formatPercent(shareOfIncome(summary.spending, summary.income))} of income.`
    );
  }
  return parts.join(' ');
}
