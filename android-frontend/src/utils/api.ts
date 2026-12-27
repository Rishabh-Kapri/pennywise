import type { RootState } from '../app/store';
import { config } from '../config/env';
import { fetchWithTimeout } from './fetchWithTimeout';
import { refreshSession, RefreshRejected } from './refreshSession';

type AppDispatch = (action: unknown) => unknown;

/** A response from the server, as opposed to not reaching it at all. */
/** The code of an error whose body wasn't the API's own JSON. */
export const NOT_JSON = 'not_json';

export class ApiError extends Error {
  readonly status: number;
  /**
   * The server's machine-readable code (its `code` field), when it sent one.
   * Redux Toolkit keeps `code`, not `status`, when a thunk rejects with this.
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
   * The version of the row the app last read, sent as `If-Match`. The server
   * refuses the write with 412 if the row has changed since.
   */
  ifMatch?: number;
}

/**
 * Only a 401 means the session is over. A server that's down or failing says
 * nothing about it, so the user stays signed in.
 */
export function isSessionExpired(error: unknown): boolean {
  return error instanceof ApiError && error.status === 401;
}

class ApiClient {
  private readonly baseUrl = config.apiBaseUrl;
  private getState: (() => RootState) | null = null;
  private dispatch: AppDispatch | null = null;

  setGetState(getState: () => RootState) {
    this.getState = getState;
  }

  setDispatch(dispatch: AppDispatch) {
    this.dispatch = dispatch;
  }

  private isPublicAuthEndpoint(endpoint: string) {
    return endpoint === 'auth/google' || endpoint === 'auth/refresh' || endpoint === 'auth/logout';
  }

  get scope() {
    return this.getState?.().scope;
  }

  get documentScope() {
    const state = this.getState?.();
    return `${state?.auth.user?.id ?? 'guest'}-${state?.budgets.selectedBudget?.id ?? 'none'}`;
  }

  private getHeaders(endpoint: string, options?: RequestOptions): Record<string, string> {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json'
    };

    const state = this.getState?.();
    const accessToken = state?.auth.tokens?.accessToken;
    if (accessToken && !this.isPublicAuthEndpoint(endpoint)) {
      headers.Authorization = `Bearer ${accessToken}`;
    }

    const selectedBudget = state?.budgets.selectedBudget;
    if (selectedBudget?.id && !/^budgets(?:[/?]|$)/.test(endpoint)) {
      headers['X-Pennywise-Client'] = 'ANDROID';
      headers['x-budget-id'] = selectedBudget.id;
    }

    if (options?.ifMatch !== undefined) {
      headers['If-Match'] = `"${options.ifMatch}"`;
    }

    return headers;
  }

  /**
   * `refused` is the access token the server turned down. A request sent before
   * a refresh can fail after it; without this it would replace the new tokens too.
   */
  async refreshSession(refused?: string) {
    const auth = this.getState?.().auth;
    if (!auth?.user || !auth.tokens) throw new ApiError('No refresh token', 401);
    try {
      const tokens = await refreshSession(auth.user.id, refused ?? auth.tokens.accessToken);
      return {
        accessToken: tokens.accessToken,
        refreshToken: tokens.refreshToken,
        expiresIn: Math.max(0, (tokens.expiresAt - Date.now()) / 1000)
      };
    } catch (error) {
      if (error instanceof RefreshRejected) throw new ApiError(error.message, 401);
      throw error;
    }
  }

  private async tryRefreshToken(sent: Record<string, string>): Promise<string> {
    const session = this.scope?.session;
    try {
      const response = await this.refreshSession(sent.Authorization?.replace('Bearer ', ''));
      if (this.dispatch) {
        const { refreshAccessToken } = await import('../features/auth/store/authSlice');
        if (this.scope?.session === session) this.dispatch(refreshAccessToken.fulfilled(response, '', undefined));
      }
      return response.accessToken;
    } catch (error) {
      if (isSessionExpired(error)) {
        if (this.dispatch) {
          const { resetAuth } = await import('../features/auth/store/authSlice');
          if (this.scope?.session === session) this.dispatch(resetAuth());
        } else {
          const { clearAuthFromStorage } = await import('./storage');
          await clearAuthFromStorage().catch(() => undefined);
        }
      }
      throw error;
    }
  }

  private async parseResponse<T>(res: Response): Promise<T> {
    const text = await res.text();
    let data;
    try {
      data = text ? JSON.parse(text) : {};
    } catch (error) {
      if (res.ok) throw error;
      // Not from a handler: a proxy's error page, or a route this server doesn't have.
      throw new ApiError(res.statusText || `Server error (${res.status})`, res.status, NOT_JSON);
    }
    if (!res.ok) {
      const code = typeof data?.code === 'string' ? data.code : undefined;
      throw new ApiError(String(data?.error ?? res.statusText), res.status, code);
    }
    return data as T;
  }

  // Capture headers once. Only the access token may change on a retry. Even
  // A → B → A must not replay a write or return the first visit's response.
  private async authorized<T extends { status: number }>(
    endpoint: string,
    send: (url: string, headers: Record<string, string>) => Promise<T>,
    options?: RequestOptions,
    refreshBeforeDownload = false
  ): Promise<T> {
    const sessionOnly = endpoint.startsWith('auth/') || endpoint.startsWith('devices/');
    const revision = () => sessionOnly ? this.scope?.session : this.scope?.budget;
    const started = revision();
    const check = () => {
      if (revision() !== started) throw new Error('Session or budget changed');
    };
    const url = `${this.baseUrl}/${endpoint}`;
    const headers = this.getHeaders(endpoint, options);
    const expiresAt = this.getState?.().auth.tokens?.expiresAt;
    if (refreshBeforeDownload && headers.Authorization && (!expiresAt || expiresAt <= Date.now() + 60_000)) {
      headers.Authorization = `Bearer ${await this.tryRefreshToken(headers)}`;
      check();
    }
    let result = await send(url, headers);
    check();
    if (result.status === 401 && headers.Authorization && !this.isPublicAuthEndpoint(endpoint)) {
      const token = await this.tryRefreshToken(headers);
      check();
      result = await send(url, { ...headers, Authorization: `Bearer ${token}` });
      check();
    }
    return result;
  }

  private async request<T>(method: string, endpoint: string, data?: unknown, options?: RequestOptions): Promise<T> {
    const body = data === undefined ? undefined : JSON.stringify(data);
    const send = method === 'GET' || endpoint === 'auth/logout' || endpoint.startsWith('devices/push-token')
      ? fetchWithTimeout : fetch;
    const response = await this.authorized(endpoint, (url, headers) => send(url, { method, headers, body }), options);
    return this.parseResponse<T>(response);
  }

  get<T>(endpoint: string): Promise<T> {
    return this.request('GET', endpoint);
  }

  post<T>(endpoint: string, data: unknown): Promise<T> {
    return this.request('POST', endpoint, data);
  }

  put<T>(endpoint: string, data: unknown): Promise<T> {
    return this.request('PUT', endpoint, data);
  }

  patch<T>(endpoint: string, data: unknown, options?: RequestOptions): Promise<T> {
    return this.request('PATCH', endpoint, data, options);
  }

  delete<T>(endpoint: string, options?: RequestOptions, body?: unknown): Promise<T> {
    return this.request('DELETE', endpoint, body, options);
  }

  /** Leave Content-Type unset so fetch adds the multipart boundary itself. */
  async postForm<T>(endpoint: string, form: FormData): Promise<T> {
    const response = await this.authorized(endpoint, (url, headers) => {
      delete headers['Content-Type'];
      return fetch(url, { method: 'POST', headers, body: form });
    });
    return this.parseResponse<T>(response);
  }

  download<T extends { status: number }>(
    endpoint: string,
    save: (url: string, headers: Record<string, string>) => Promise<T>
  ): Promise<T> {
    return this.authorized(endpoint, (url, headers) => {
      delete headers['Content-Type'];
      return save(url, headers);
    }, undefined, true);
  }

  async probeRoot(): Promise<{ status: number; body: string; url: string }> {
    const url = this.baseUrl.replace(/\/$/, '');
    const res = await fetch(url, { method: 'GET' });
    return {
      status: res.status,
      body: await res.text(),
      url
    };
  }
}

export const apiClient = new ApiClient();
