import { createElement, lazy, useState, type ComponentType } from 'react';

/** The chunk behind each page. `App` renders them lazily; the functions below fetch them ahead of that. */
export const pages = {
  layout: () => import('@/components/layout/Layout/Layout'),
  login: () => import('@/features/auth/components/Login'),
  home: () => import('@/features/home/components/Homepage'),
  features: () => import('@/features/home/components/FeaturePage'),
  dashboard: () => import('@/features/dashboard/components/Dashboard/Dashboard'),
  transactions: () => import('@/features/transactions/components/Transaction/Transaction'),
  budget: () => import('@/features/budget/components/Budget'),
  accounts: () => import('@/features/accounts/components/Accounts'),
  payees: () => import('@/features/payees/components/Payees'),
  reports: () => import('@/features/reports/components/Reports'),
  plan: () => import('@/features/planning/Plan'),
  settings: () => import('@/features/settings/components/Settings'),
};

type Page = keyof typeof pages;

const loaded: Partial<Record<Page, ComponentType>> = {};

const component = async (page: Page): Promise<ComponentType> => {
  const module = await pages[page]();
  loaded[page] = ('default' in module ? module.default : 'Login' in module ? module.Login : module.Transaction) as ComponentType;
  return loaded[page];
};

/**
 * A page as a component. One that has already downloaded renders at once;
 * `lazy` alone would show its fallback first, and React then keeps a fallback
 * up for 300 ms.
 */
export function lazyPage(page: Page): ComponentType {
  const Lazy = lazy(async () => ({ default: await component(page) }));
  return function LazyPage() {
    // Picked once, or the page would remount when its chunk lands.
    const [Component] = useState<ComponentType>(() => loaded[page] ?? Lazy);
    return createElement(Component);
  };
}

// A failed preload is not an error: rendering the page asks for it again.
const load = (page: Page): Promise<unknown> => component(page).catch(() => undefined);

/**
 * Starts downloading what this URL will show, before React renders. Without
 * it the page's chunk is only discovered once the layout has loaded. Resolves
 * when it's there, or couldn't be.
 */
export function preloadCurrentPage(signedIn: boolean): Promise<unknown> {
  const path = window.location.pathname.split('/')[1];
  if (!signedIn) {
    return load(path === '' ? 'home' : path === 'features' ? 'features' : 'login');
  }
  return Promise.all([load('layout'), load(path in pages && path !== 'layout' ? (path as Page) : 'dashboard')]);
}

const DAILY_PAGES: Page[] = ['dashboard', 'transactions', 'budget', 'accounts', 'payees', 'reports', 'plan'];

/** Fetches the navbar's other pages while the browser is idle, so opening one doesn't wait on the network. */
export function preloadDailyPages() {
  const connection = (navigator as { connection?: { saveData?: boolean } }).connection;
  if (connection?.saveData) return;
  const queue = [...DAILY_PAGES];
  const whenIdle = window.requestIdleCallback ?? ((run: () => void) => window.setTimeout(run, 200));
  const next = () => {
    const page = queue.shift();
    if (!page) return;
    void load(page).then(() => whenIdle(next));
  };
  window.setTimeout(() => whenIdle(next), 3000);
}
