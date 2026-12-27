import { RefreshRejected, refreshSession } from './refreshSession';
import { fetchWithTimeout } from './fetchWithTimeout';
import { config } from '../config/env';
import { loadAuthFromStorage, loadSelectedBudgetId } from './storage';

/**
 * API client for code that runs outside the React tree: widget task handlers,
 * the location-snap notification task, anything Android starts headlessly.
 *
 * `utils/api.ts` cannot be used there. It reads tokens and the selected budget
 * out of the Redux store via `setGetState`, which is only ever wired up by
 * `app/store.ts` when the app itself boots. In a headless context `getState`
 * is null, so every request goes out unauthenticated, 401s, fails to refresh,
 * and lands in `handleSessionExpired()` -- which wipes the stored session and
 * signs the user out of the app. A background refresh must never be able to do
 * that, which is why this module is deliberately separate rather than a flag
 * on the existing client.
 */

/** Refresh this far before nominal expiry, to absorb clock skew and latency. */
const REFRESH_SKEW_MS = 60 * 1000;

/** Thrown when there is no usable session. Callers should render a signed-out state. */
export class NotAuthenticatedError extends Error {
  constructor(message = 'No stored session') {
    super(message);
    this.name = 'NotAuthenticatedError';
  }
}

/**
 * A usable access token, refreshed up front when the stored one is at or near
 * expiry. Access tokens last 15 minutes and widget wakes are at least 30 apart,
 * so the stored token is almost always stale by the time a background task
 * runs; refreshing reactively on a 401 would waste a round trip nearly every
 * time.
 */
async function getAccessToken(deadline?: number) {
  const stored = await loadAuthFromStorage();
  if (!stored.user || !stored.tokens) throw new NotAuthenticatedError();

  const { accessToken, expiresAt } = stored.tokens;
  const stale = !accessToken || !expiresAt || Date.now() >= expiresAt - REFRESH_SKEW_MS;
  const userId = stored.user.id;
  if (!stale) return { userId, accessToken };

  try {
    return { userId, accessToken: (await refresh(userId, accessToken, deadline)).accessToken };
  } catch (error) {
    // Refresh failed: fall back to the stored token rather than giving up. It may
    // still be valid if `expiresAt` is wrong or the refresh call merely timed out,
    // and a 401 below is recoverable. Notably we do NOT clear the session here.
    if (accessToken && !(error instanceof RefreshRejected)) return { userId, accessToken };
    throw refreshFailure(error);
  }
}

/**
 * Only a refused refresh token means signed out. The API being down or offline
 * stays an ordinary error: callers throw work away when the user is signed out.
 */
function refreshFailure(error: unknown) {
  return error instanceof RefreshRejected ? new NotAuthenticatedError('Session expired') : error;
}

function remaining(deadline: number): number {
  const ms = deadline - Date.now();
  if (ms <= 0) throw new Error('The server took too long to answer');
  return ms;
}

// A rotation can be shared with the foreground. Stop waiting at the task's
// deadline without cancelling another caller's refresh or sending a late retry.
async function refresh(userId: string, token: string, deadline?: number) {
  if (deadline === undefined) return refreshSession(userId, token);
  const ms = remaining(deadline);
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    return await Promise.race([
      refreshSession(userId, token),
      new Promise<never>((_, reject) => {
        timer = setTimeout(() => reject(new Error('The server took too long to answer')), ms);
      })
    ]);
  } finally {
    clearTimeout(timer);
  }
}

async function parse<T>(res: Response): Promise<T> {
  const text = await res.text();
  if (!res.ok) {
    // Error bodies aren't always JSON (a proxy's or the router's 404 page).
    let message = res.statusText;
    try {
      message = (JSON.parse(text) as { error?: string })?.error ?? message;
    } catch {
      message = text.slice(0, 120) || message;
    }
    throw new Error(`${res.status}: ${message}`);
  }
  return (text ? JSON.parse(text) : {}) as T;
}

type RequestOptions = {
  expectedUserId?: string;
  /** Absolute deadline shared by the send, session refresh and any retry. */
  deadline?: number;
  /** Overrides the persisted budget, for callers that already know it (e.g. a push payload). */
  budgetId?: string;
  /** Overrides `config.apiBaseUrl` for this request only (SMS go to ingest). Token refresh still uses the default. */
  baseUrl?: string;
  body?: unknown;
};

async function request<T>(method: string, path: string, options: RequestOptions = {}): Promise<T> {
  const budgetId = options.budgetId ?? (await loadSelectedBudgetId());

  const send = (accessToken: string) => {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${accessToken}`
    };
    // Mirrors apiClient: budget endpoints are not budget-scoped.
    if (budgetId && !/^budgets(?:[/?]|$)/.test(path)) headers['x-budget-id'] = budgetId;

    const url = `${options.baseUrl ?? config.apiBaseUrl}/${path}`;
    const init = {
      method,
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body)
    };
    return options.deadline === undefined ? fetch(url, init) : fetchWithTimeout(url, init, remaining(options.deadline));
  };

  const { userId, accessToken } = await getAccessToken(options.deadline);
  if (options.expectedUserId && userId !== options.expectedUserId) throw new NotAuthenticatedError('Account changed');
  let res = await send(accessToken);

  // Belt and braces: the proactive refresh above handles the usual case, but a
  // server-side token version bump or clock skew can still produce a 401.
  if (res.status === 401) {
    const refreshed = await refresh(userId, accessToken, options.deadline).catch((error) => {
      throw refreshFailure(error);
    });
    res = await send(refreshed.accessToken);
  }

  return parse<T>(res);
}

export const headlessApi = {
  get: <T>(path: string, options?: Omit<RequestOptions, 'body'>) => request<T>('GET', path, options),
  post: <T>(path: string, body?: unknown, options?: Omit<RequestOptions, 'body'>) =>
    request<T>('POST', path, { ...options, body }),
  patch: <T>(path: string, body?: unknown, options?: Omit<RequestOptions, 'body'>) =>
    request<T>('PATCH', path, { ...options, body }),
  delete: <T>(path: string, options?: Omit<RequestOptions, 'body'>) => request<T>('DELETE', path, options)
};

/** True when a session exists in storage. Cheap check for rendering signed-out states. */
export async function hasStoredSession(): Promise<boolean> {
  const stored = await loadAuthFromStorage();
  return Boolean(stored?.tokens?.refreshToken);
}
