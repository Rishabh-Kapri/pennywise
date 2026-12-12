import { addDays, addMonths, getTodaysDate } from '@/utils/date.utils';

// The endpoints a visit starts with, written out once: `early.ts` sends them
// from the HTML and the thunks ask for the same strings later. Keep this file
// free of other imports, since it's inlined into every page load.

/** Days of history behind the dashboard balance chart's longest range. */
export const ACTIVITY_DAYS = 183;
const ACTIVITY_LIMIT = 1000;
/** Months before the selected one that feed the cash-flow averages. */
const AVERAGE_MONTHS = 6;
export const TRANSACTIONS_PAGE_SIZE = 30;

export const activityStartDate = () => addDays(getTodaysDate(), -ACTIVITY_DAYS);

export const activityEndpoint = (startDate: string) =>
  `transactions/normalized?${new URLSearchParams({ startDate, limit: String(ACTIVITY_LIMIT) })}`;

export const cashFlowEndpoint = (month: string) =>
  `reports/income-expense?${new URLSearchParams({ startMonth: addMonths(month, -AVERAGE_MONTHS), endMonth: month })}`;

export const categoryGroupsEndpoint = (month: string) => `category-groups?month=${month}`;

export const cashFlowReportEndpoint = (startMonth: string, endMonth: string) =>
  `reports/cashflow?${new URLSearchParams({ startMonth, endMonth })}`;

/** The first month of the range the reports open with. */
export const reportStartMonth = (month: string) => addMonths(month, -11);

const OPENING_ACCOUNT_KEY = 'pennywise_opening_account';

/** Remembers the account the accounts page opens on when its URL doesn't name one. */
export function saveOpeningAccount(budgetId: string, accountId: string) {
  try {
    localStorage.setItem(OPENING_ACCOUNT_KEY, JSON.stringify({ budgetId, accountId }));
  } catch {
    // Without it the list is only asked for once the accounts are known.
  }
}

export const clearOpeningAccount = () => localStorage.removeItem(OPENING_ACCOUNT_KEY);

/** The account whose transactions this visit to the accounts page opens with, if that's known yet. */
export function openingAccountId(budgetId: string): string | null {
  const params = new URLSearchParams(window.location.search);
  if (params.get('view') === 'statements') return null;
  const saved = JSON.parse(localStorage.getItem(OPENING_ACCOUNT_KEY) ?? 'null');
  return params.get('account') ?? (saved?.budgetId === budgetId ? saved.accountId : null);
}

/** What `page` shows first, most important first. */
export function pageRequests(page: string, month: string, budgetId: string): string[] {
  const firstTransactions = `transactions/normalized?limit=${TRANSACTIONS_PAGE_SIZE}`;
  const groups = categoryGroupsEndpoint(month);
  if (page === 'transactions') return [firstTransactions, 'accounts', groups, 'categories', 'payees'];
  if (page === 'budget') return [groups, 'categories/inflow', 'categories', 'accounts', firstTransactions];
  if (page === 'accounts') {
    const accountId = openingAccountId(budgetId);
    // the same string as `transactionListQuery` for that account
    const list = new URLSearchParams({ 'accountId[]': accountId ?? '', limit: String(TRANSACTIONS_PAGE_SIZE) });
    return ['accounts', ...(accountId ? [`transactions/normalized?${list}`] : []), groups, 'categories', 'payees'];
  }
  if (page === 'payees') return ['payees', 'payees/stats', 'payees/rules', groups];
  if (page === 'reports') return [cashFlowReportEndpoint(reportStartMonth(month), month), groups, 'categories'];
  if (page === '' || page === 'dashboard') {
    return [cashFlowEndpoint(month), activityEndpoint(activityStartDate()), 'accounts', 'categories/inflow', groups];
  }
  return [];
}
