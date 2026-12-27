import { useEffect, useState } from 'react';
import { apiClient } from '../../../utils/api';
import type { PaginationResponse } from '../../../utils/constants';
import { shiftMonth } from '../../../utils/date';
import type { IncomeExpenseReport } from '../../reports/types';
import { monthRange } from '../../transactions/filters';
import type { Transaction } from '../../transactions/types';

const HISTORY_MONTHS = 6;

/** Spending per month for one category, from the income/expense report. */
export function useCategoryHistory(categoryId: string, month: string, revision: number) {
  const [points, setPoints] = useState<{ month: string; value: number }[]>([]);
  useEffect(() => {
    let cancelled = false;
    apiClient
      .get<IncomeExpenseReport>(`reports/income-expense?startMonth=${shiftMonth(month, -(HISTORY_MONTHS - 1))}&endMonth=${month}`)
      .then((report) => {
        if (cancelled) return;
        const row = report.expense.groups.flatMap((group) => group.categories).find((category) => category.categoryId === categoryId);
        setPoints(report.months.filter((m) => m <= month).map((m) => ({ month: m, value: row?.amounts[m] ?? 0 })));
      })
      .catch(() => !cancelled && setPoints([]));
    return () => {
      cancelled = true;
    };
  }, [categoryId, month, revision]);
  return points;
}

export function useCategoryTransactions(categoryId: string, month: string, revision: number) {
  const [transactions, setTransactions] = useState<Transaction[] | null>(null);
  useEffect(() => {
    let cancelled = false;
    const { dateFrom, dateTo } = monthRange(month);
    const params = new URLSearchParams({ startDate: dateFrom, endDate: dateTo, limit: '100' });
    params.set('categoryId[]', categoryId);
    apiClient
      .get<PaginationResponse<Transaction[]>>(`transactions/normalized?${params.toString()}`)
      .then((response) => !cancelled && setTransactions(response.data ?? []))
      .catch(() => !cancelled && setTransactions([]));
    return () => {
      cancelled = true;
    };
  }, [categoryId, month, revision]);
  return transactions;
}
