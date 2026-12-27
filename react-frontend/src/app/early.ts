import { getCurrentMonthKey } from '@/utils/date.utils';
import { pageRequests } from './startupRequests';

// Built on its own and inlined into index.html by `vite.config.ts`, so it runs
// before any of the app has downloaded. For a signed-in visit it starts the
// page's files and requests. Nothing depends on it: whatever it misses, the
// app loads itself.

interface SavedBudget {
  id: string;
  isSelected?: boolean;
  onboarding?: { step?: string };
}

/** Filled in at build time: each page's files, and those every page needs. */
declare const __PAGE_FILES__: Record<string, string[]>;

interface EarlyAnswer {
  budgetId?: string;
  response: Promise<Response>;
}

declare global {
  interface Window {
    /** Attaches the page's styles. Called once the app's own stylesheet is in, so theirs come after it. */
    __addPageStyles?: () => void;
    /** Answers `apiClient` takes in place of asking again, with the budget each was asked for if it's about one. */
    __earlyAnswers?: { startedAt: number; sessionId: string; answers: Record<string, EarlyAnswer> };
  }
}

function start() {
  const auth = JSON.parse(localStorage.getItem('pennywise_auth') ?? 'null');
  if (!auth?.tokens) return;
  const page = window.location.pathname.split('/')[1];

  const files = [...__PAGE_FILES__.layout, ...(__PAGE_FILES__[page] ?? __PAGE_FILES__.dashboard)];
  const addLink = (file: string, rel: string) => {
    const link = document.createElement('link');
    link.rel = rel;
    if (rel === 'preload') link.as = 'style';
    link.href = `/${file}`;
    document.head.appendChild(link);
  };
  const styles = files.filter((file) => file.endsWith('.css'));
  files.forEach((file) => addLink(file, styles.includes(file) ? 'preload' : 'modulepreload'));
  // Vite's loader skips a stylesheet that's already attached. One that isn't
  // holds up the page's code until it has loaded.
  window.__addPageStyles = () => styles.forEach((file) => addLink(file, 'stylesheet'));

  // An expired token would only collect 401s; the app refreshes it first.
  if (!(auth.tokens.expiresAt > Date.now() + 5000)) return;
  const answers: Record<string, EarlyAnswer> = {};
  const sessionId = auth.sessionId ?? auth.user.id;
  window.__earlyAnswers = { startedAt: Date.now(), sessionId, answers };
  window.setTimeout(() => delete window.__earlyAnswers, 10_000);
  const send = (endpoint: string, budgetId?: string) => {
    const response = fetch(`${import.meta.env.VITE_API_URL || 'http://localhost:5151/api'}/${endpoint}`, {
      // the same headers `apiClient` sends, so the browser reuses its preflight
      headers: {
        'Content-Type': 'application/json',
        Authorization: `Bearer ${auth.tokens.accessToken}`,
        ...(budgetId ? { 'x-budget-id': budgetId } : {}),
      },
      credentials: 'include',
    });
    response.catch(() => undefined);
    answers[endpoint] = { budgetId, response };
    return response;
  };
  const sendForBudget = (budget: SavedBudget | undefined) => {
    if (budget) pageRequests(page, getCurrentMonthKey(), budget.id).forEach((endpoint) => send(endpoint, budget.id));
  };

  const saved = JSON.parse(localStorage.getItem('pennywise_budgets') ?? 'null');
  const selected = saved?.sessionId === sessionId && saved.budgets.find((budget: SavedBudget) => budget.isSelected);
  if (selected) sendForBudget(selected);
  const budgets = send('budgets');
  if (!selected) {
    // The app is handed the budgets only once their requests are out, or it
    // would send its own.
    answers.budgets.response = budgets.then(async (response) => {
      if (response.ok && window.__earlyAnswers?.answers === answers) {
        const list: SavedBudget[] = (await response.clone().json()) ?? [];
        sendForBudget(list.find((budget) => budget.isSelected) ?? list[0]);
      }
      return response;
    });
    answers.budgets.response.catch(() => undefined);
  }
}

/** How long after opening a reload still reads as part of it. */
const OPENING_MS = 10_000;

/**
 * Reloads into a newer build that `public/sw.js` found after opening this one,
 * unless the page is in use: then the next visit gets it. Here rather than in
 * the app, because a build that's gone from the server may never start.
 */
function followNewBuild() {
  if (!('serviceWorker' in navigator)) return;
  let used = false;
  const use = () => {
    used = true;
  };
  ['pointerdown', 'keydown', 'wheel', 'touchstart'].forEach((event) =>
    window.addEventListener(event, use, { once: true, capture: true, passive: true }),
  );
  navigator.serviceWorker.addEventListener('message', ({ data }) => {
    if (data !== 'new-build' || used || performance.now() > OPENING_MS) return;
    // While a deploy rolls out, two servers can disagree about which is newest.
    const last = Number(sessionStorage.getItem('pennywise_reloaded_at'));
    if (Date.now() - last < 60_000) return;
    sessionStorage.setItem('pennywise_reloaded_at', String(Date.now()));
    window.location.reload();
  });
}

for (const run of [followNewBuild, start]) {
  try {
    run();
  } catch {
    // The app starts without it.
  }
}
