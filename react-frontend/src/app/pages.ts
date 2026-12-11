/** The chunk behind each page. `App` renders them lazily; the functions below fetch them ahead of that. */
export const pages = {
  layout: () => import('@/components/layout/Layout/Layout'),
  login: () => import('@/features/auth/components/Login'),
  home: () => import('@/features/home/components/Homepage'),
  dashboard: () => import('@/features/dashboard/components/Dashboard/Dashboard'),
  transactions: () => import('@/features/transactions/components/Transaction/Transaction'),
  budget: () => import('@/features/budget/components/Budget'),
  accounts: () => import('@/features/accounts/components/Accounts'),
  payees: () => import('@/features/payees/components/Payees'),
  reports: () => import('@/features/reports/components/Reports'),
  settings: () => import('@/features/settings/components/Settings'),
};

type Page = keyof typeof pages;

// A failed preload is not an error: rendering the page asks for it again.
const load = (page: Page) => void pages[page]().catch(() => undefined);

/**
 * Starts downloading what this URL will show, before React renders. Without
 * it the page's chunk is only discovered once the layout has loaded.
 */
export function preloadCurrentPage(signedIn: boolean) {
  const path = window.location.pathname.split('/')[1];
  if (!signedIn) {
    load(path === '' ? 'home' : 'login');
    return;
  }
  load('layout');
  load(path in pages && path !== 'layout' ? (path as Page) : 'dashboard');
}

const DAILY_PAGES: Page[] = ['dashboard', 'transactions', 'budget', 'accounts', 'payees', 'reports'];

/** Fetches the navbar's other pages while the browser is idle, so opening one doesn't wait on the network. */
export function preloadDailyPages() {
  const connection = (navigator as { connection?: { saveData?: boolean } }).connection;
  if (connection?.saveData) return;
  const queue = [...DAILY_PAGES];
  const whenIdle = window.requestIdleCallback ?? ((run: () => void) => window.setTimeout(run, 200));
  const next = () => {
    const page = queue.shift();
    if (!page) return;
    void pages[page]()
      .catch(() => undefined)
      .then(() => whenIdle(next));
  };
  window.setTimeout(() => whenIdle(next), 3000);
}
