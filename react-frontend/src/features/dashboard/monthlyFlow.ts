import { summarizeCashFlow } from '@/features/reports/cashFlow';
import type { CashFlowReport, GroupTreatment } from '@/features/reports/types/report.types';

export interface FlowPoint {
  month: string;
  income: number;
  spending: number;
}

export interface SpendingLine {
  id: string;
  name: string;
  amount: number;
}

/** The trend and the selected month's breakdown use the same classification as Reports. */
export function monthlyFlow(report: CashFlowReport, treatments: Record<string, GroupTreatment>) {
  const summary = summarizeCashFlow(report, treatments);
  const month = report.endMonth;
  const trend = report.months.map((key) => ({
    month: key,
    income: summary.incomeMonthly[key] ?? 0,
    spending: (summary.spendingMonthly[key] ?? 0) + (summary.oneOffMonthly[key] ?? 0),
  }));
  const { income, spending } = trend[trend.length - 1];
  const invested = summary.investedMonthly[month] ?? 0;
  const withdrawn = summary.withdrawnMonthly[month] ?? 0;
  const borrowed = summary.borrowedMonthly[month] ?? 0;
  const debtPaid = summary.debtPaidMonthly[month] ?? 0;
  const change = Math.round((income + withdrawn + borrowed - spending - invested - debtPaid) * 100) / 100;

  const byAmount = (a: SpendingLine, b: SpendingLine) => b.amount - a.amount;
  const groups = summary.groups
    .filter((group) => group.treatment !== 'saving')
    .map((group) => ({
      id: group.id,
      name: group.name,
      amount: group.monthly[month] ?? 0,
      categories: group.categories
        .map(({ id, name, monthly }) => ({ id, name, amount: monthly[month] ?? 0 }))
        .filter((category) => category.amount !== 0)
        .sort(byAmount),
    }))
    .filter((group) => group.categories.length > 0)
    .sort(byAmount);

  return { month, income, spending, invested, withdrawn, borrowed, debtPaid, change, trend, groups };
}

export type MonthlyFlow = ReturnType<typeof monthlyFlow>;
