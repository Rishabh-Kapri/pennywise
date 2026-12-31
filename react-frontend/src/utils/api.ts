import { config } from '@/config/env';

/** A response from the server, as opposed to not reaching it at all. */
export class ApiError extends Error {
  readonly status: number;
  /**
   * The server's machine-readable code (its `code` field), when it sent one.
   * Kept as `code` because Redux Toolkit keeps that field, and not `status`,
   * when a thunk rejects with this error.
   */
  readonly code?: string;

  constructor(message: string, status: number, code?: string) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
  }
}

/** Extra request options. */
export interface RequestOptions {
  /**
   * The version of the row the client last read, sent as `If-Match`. The
   * server refuses the write with 412 if the row has changed since.
   */
  ifMatch?: number;
  signal?: AbortSignal;
}

export interface RefreshedToken {
  accessToken: string;
  /** The same for every tab that refreshed with the same token. Empty from an older server. */
  refreshToken: string;
  expiresIn: number;
}

/**
 * What the client needs from the signed-in session. The store provides it
 * (`app/store.ts`), so this module depends on nothing above it.
 */
export interface ApiSession {
  accessToken(): string | undefined;
  /** When the access token runs out, in ms since the epoch. */
  accessTokenExpiresAt(): number | undefined;
  refreshToken(): string | undefined;
  sessionId(): string | null;
  visit(): number;
  budgetId(): string | undefined;
  tokenRefreshed(token: RefreshedToken): void;
  /** The refresh token was refused: the user has to sign in again. */
  expired(): void;
}

type Body = { json: unknown } | { form: FormData } | undefined;

const PUBLIC_AUTH_ENDPOINTS = new Set(['auth/google', 'auth/refresh', 'auth/demo', 'auth/logout']);

/** The answer to a request the page's HTML sent before the app's code had downloaded (`src/app/early.ts`). Given once. */
function takeEarlyAnswer(endpoint: string, budgetId: string | undefined, sessionId: string | null | undefined): Promise<Response> | null {
  const early = window.__earlyAnswers;
  const answer = early?.answers[endpoint];
  if (!early || !answer || early.sessionId !== sessionId) return null;
  delete early.answers[endpoint];
  if (Date.now() - early.startedAt > 10_000) return null;
  if (answer.budgetId && answer.budgetId !== budgetId) return null;
  return answer.response;
}

class ApiClient {
  private readonly baseUrl = config.apiBaseUrl;
  private session: ApiSession | null = null;
  private refresh: { sessionId: string; promise: Promise<string> } | null = null;

  connect(session: ApiSession) {
    this.session = session;
  }

  private headers(endpoint: string, body: Body, accessToken?: string, options?: RequestOptions): Record<string, string> {
    // A form leaves Content-Type unset so the browser adds the boundary itself.
    const headers: Record<string, string> = body && 'form' in body ? {} : { 'Content-Type': 'application/json' };
    const token = accessToken ?? this.session?.accessToken();
    if (token && !PUBLIC_AUTH_ENDPOINTS.has(endpoint)) {
      headers['Authorization'] = `Bearer ${token}`;
    }
    const budgetId = this.session?.budgetId();
    if (budgetId && !/^(?:budgets|auth)(?:[/?]|$)/.test(endpoint)) {
      headers['X-Pennywise-Client'] = 'WEB';
      headers['x-budget-id'] = budgetId;
    }
    if (options?.ifMatch !== undefined) {
      headers['If-Match'] = `"${options.ifMatch}"`;
    }
    return headers;
  }

  /** Check the visit after asynchronous work, especially before retrying a write. */
  private async send<T>(
    method: string,
    endpoint: string,
    body?: Body,
    options?: RequestOptions,
    read: (res: Response) => Promise<T> = this.json<T>,
  ): Promise<T> {
    const visit = this.session?.visit();
    const checkVisit = () => {
      if (visit !== this.session?.visit()) throw new DOMException('Budget or session changed', 'AbortError');
    };
    const request = (accessToken?: string) => {
      checkVisit();
      return fetch(`${this.baseUrl}/${endpoint}`, {
        method,
        cache: /^(documents|statements)(\/|\?|$)/.test(endpoint) ? 'no-store' : undefined,
        headers: this.headers(endpoint, body, accessToken, options),
        body: body ? ('form' in body ? body.form : JSON.stringify(body.json)) : undefined,
        credentials: 'include',
        signal: options?.signal,
      });
    };

    const early = method === 'GET' && takeEarlyAnswer(endpoint, this.session?.budgetId(), this.session?.sessionId());
    let res = early ? await early.catch(() => null) : null;
    checkVisit();
    const authenticated = !PUBLIC_AUTH_ENDPOINTS.has(endpoint);
    if (!res) {
      // A visit after a break would otherwise send every request twice.
      const expiresAt = this.session?.accessTokenExpiresAt();
      const expired = expiresAt !== undefined && Date.now() >= expiresAt;
      res = await request(expired && authenticated ? await this.refreshSession() : undefined);
    }
    if (res.status === 401 && authenticated) {
      checkVisit();
      res = await request(await this.refreshSession());
    }
    const value = await read(res);
    checkVisit();
    return value;
  }

  private async json<T>(res: Response): Promise<T> {
    const text = await res.text();
    let data = {} as T;
    try {
      if (text) data = JSON.parse(text);
    } catch (error) {
      // an error page that isn't JSON still ends up as an ApiError below
      if (res.ok) {
        console.error('Failed to parse response:', text);
        throw error;
      }
    }
    if (!res.ok) {
      const record = data as Record<string, unknown>;
      const message = record?.error ?? res.statusText;
      const code = typeof record?.code === 'string' ? record.code : undefined;
      throw new ApiError(String(message), res.status, code);
    }
    return data;
  }

  /**
   * Gets a new access token with the refresh token. Concurrent callers share
   * one request. Only a 401 ends the session: a server that's down or failing
   * says nothing about it, so the user stays signed in.
   */
  async refreshSession(): Promise<string> {
    const sessionId = this.session?.sessionId();
    if (!sessionId) throw new ApiError('Session expired', 401);
    if (this.refresh?.sessionId === sessionId) return this.refresh.promise;
    const promise = this.rotate(sessionId);
    this.refresh = { sessionId, promise };
    try {
      return await promise;
    } finally {
      if (this.refresh?.promise === promise) this.refresh = null;
    }
  }

  private async rotate(sessionId: string, retry = true): Promise<string> {
    const currentToken = () => {
      if (this.session?.sessionId() !== sessionId) throw new DOMException('Session changed', 'AbortError');
      const token = this.session.refreshToken();
      if (token) return token;
      this.session.expired();
      throw new ApiError('Session expired', 401);
    };
    const refreshToken = currentToken();
    const res = await fetch(`${this.baseUrl}/auth/refresh`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refreshToken }),
    });
    if (res.status === 401) {
      // Another tab may have rotated the token during this request.
      if (currentToken() === refreshToken) this.session?.expired();
      else if (retry) return this.rotate(sessionId, false);
      throw new ApiError('Session expired', 401);
    }
    const token = await this.json<Partial<RefreshedToken>>(res);
    const refreshed: RefreshedToken = {
      accessToken: token.accessToken ?? '',
      expiresIn: token.expiresIn ?? 0,
      refreshToken: currentToken() === refreshToken ? token.refreshToken ?? '' : '',
    };
    this.session?.tokenRefreshed(refreshed);
    return refreshed.accessToken;
  }

  async get<T>(endpoint: string): Promise<T> {
    return this.send<T>('GET', endpoint);
  }

  async delete<T>(endpoint: string, options?: RequestOptions, body?: unknown): Promise<T> {
    return this.send<T>('DELETE', endpoint, body === undefined ? undefined : { json: body }, options);
  }

  async post<T, B = unknown>(endpoint: string, data: B): Promise<T> {
    return this.send<T>('POST', endpoint, { json: data });
  }

  async patch<T, B = unknown>(endpoint: string, data: B, options?: RequestOptions): Promise<T> {
    return this.send<T>('PATCH', endpoint, { json: data }, options);
  }

  async put<T, B = unknown>(endpoint: string, data: B): Promise<T> {
    return this.send<T>('PUT', endpoint, { json: data });
  }

  /** POST whose answer comes one JSON line at a time. Blank lines only keep the connection open. */
  async postLines<T>(endpoint: string, data: unknown, onLine: (line: T) => void, signal?: AbortSignal): Promise<void> {
    return this.send('POST', endpoint, { json: data }, { signal }, async (res) => {
      if (!res.ok || !res.body) return void (await this.json(res));
      const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
      let rest = '';
      for (;;) {
        const { done, value = '' } = await reader.read();
        const lines = (rest + value).split('\n');
        rest = done ? '' : (lines.pop() ?? '');
        for (const line of lines) if (line.trim()) onLine(JSON.parse(line));
        if (done) return;
      }
    });
  }

  /** POST multipart/form-data (file uploads). */
  async postForm<T>(endpoint: string, form: FormData): Promise<T> {
    return this.send<T>('POST', endpoint, { form });
  }

  /**
   * Fetch a binary endpoint with auth headers. Read the file from the Blob
   * (`blob.text()`), never by fetching an object URL: the CSP's connect-src
   * doesn't allow blob: URLs.
   */
  async fetchBlob(endpoint: string): Promise<Blob> {
    return this.send('GET', endpoint, undefined, undefined, async (res) => {
      if (!res.ok) await this.json(res);
      return res.blob();
    });
  }

  /**
   * Fetch a binary endpoint and return an object URL for use in <img>/<a>
   * (plain src URLs can't carry the Authorization header). Callers must
   * URL.revokeObjectURL when done.
   */
  async fetchBlobUrl(endpoint: string): Promise<string> {
    return URL.createObjectURL(await this.fetchBlob(endpoint));
  }

  /**
   * Opens an authed file in a new tab. The tab is opened before the fetch,
   * while the click still counts as a user action, or the popup blocker would
   * stop it.
   */
  async openFile(endpoint: string): Promise<void> {
    const tab = window.open('', '_blank');
    try {
      const url = await this.fetchBlobUrl(endpoint);
      if (tab) tab.location.href = url;
      else window.location.href = url;
      // the tab has loaded it by then; the URL only holds the blob in memory
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
    } catch (err) {
      tab?.close();
      throw err;
    }
  }
}

export const apiClient = new ApiClient();
