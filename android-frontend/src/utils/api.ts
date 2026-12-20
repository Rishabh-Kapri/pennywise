import type { RootState } from '../app/store';
import { config } from '../config/env';
import { saveAuthToStorage } from './storage';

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
  private refreshPromise: Promise<string> | null = null;

  setGetState(getState: () => RootState) {
    this.getState = getState;
  }

  setDispatch(dispatch: AppDispatch) {
    this.dispatch = dispatch;
  }

  private isPublicAuthEndpoint(endpoint: string) {
    return endpoint === 'auth/google' || endpoint === 'auth/refresh' || endpoint === 'auth/logout';
  }

  private isRefreshEndpoint(endpoint: string) {
    return endpoint === 'auth/refresh';
  }

  private getHeaders(endpoint: string, options?: RequestOptions): HeadersInit {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json'
    };

    const state = this.getState?.();
    const accessToken = state?.auth.tokens?.accessToken;
    if (accessToken && !this.isPublicAuthEndpoint(endpoint)) {
      headers.Authorization = `Bearer ${accessToken}`;
    }

    const selectedBudget = state?.budgets.selectedBudget;
    if (selectedBudget?.id && !endpoint.includes('budgets')) {
      headers['X-Pennywise-Client'] = 'ANDROID';
      headers['x-budget-id'] = selectedBudget.id;
    }

    if (options?.ifMatch !== undefined) {
      headers['If-Match'] = `"${options.ifMatch}"`;
    }

    return headers;
  }

  private async tryRefreshToken(): Promise<string> {
    if (this.refreshPromise) return this.refreshPromise;

    this.refreshPromise = (async () => {
      const refreshToken = this.getState?.().auth.tokens?.refreshToken;
      if (!refreshToken) throw new ApiError('No refresh token', 401);

      const res = await fetch(`${this.baseUrl}/auth/refresh`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ refreshToken })
      });

      if (!res.ok) throw new ApiError('Refresh failed', res.status);
      const data = (await res.json()) as { accessToken: string; refreshToken?: string; expiresIn: number };
      // The server rotates the refresh token: the one sent stops working, so
      // the new one must reach storage before the app can be closed. Empty
      // means another request already rotated it; keep the one we sent.
      const tokens = {
        accessToken: data.accessToken,
        refreshToken: data.refreshToken || refreshToken,
        expiresAt: Date.now() + data.expiresIn * 1000
      };
      const user = this.getState?.().auth.user;
      if (user) await saveAuthToStorage(user, tokens);
      if (this.dispatch) {
        const { refreshAccessToken } = await import('../features/auth/store/authSlice');
        this.dispatch(refreshAccessToken.fulfilled({ ...data, refreshToken: tokens.refreshToken }, '', undefined));
      }
      return data.accessToken;
    })().finally(() => {
      this.refreshPromise = null;
    });

    return this.refreshPromise;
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

  // When a 401 can't be recovered by refreshing, the session is dead: clear it
  // so the app returns to the login screen instead of staying "authenticated"
  // with tokens that can never work again.
  private async handleSessionExpired() {
    const { clearAuthFromStorage } = await import('./storage');
    await clearAuthFromStorage().catch(() => undefined);
    if (this.dispatch) {
      const { resetAuth } = await import('../features/auth/store/authSlice');
      this.dispatch(resetAuth());
    }
  }

  private async handleResponse<T>(
    res: Response,
    method: string,
    endpoint: string,
    body?: unknown,
    options?: RequestOptions
  ): Promise<T> {
    // Public auth endpoints (login, refresh) return 401 for their own failures;
    // there is no session to refresh, so surface the server's error directly.
    if (res.status === 401 && !this.isPublicAuthEndpoint(endpoint)) {
      let newAccessToken: string;
      try {
        newAccessToken = await this.tryRefreshToken();
      } catch (error) {
        if (isSessionExpired(error)) await this.handleSessionExpired();
        throw error;
      }
      const headers = this.getHeaders(endpoint, options) as Record<string, string>;
      headers.Authorization = `Bearer ${newAccessToken}`;
      const retryRes = await fetch(`${this.baseUrl}/${endpoint}`, {
        method,
        headers,
        body: body === undefined ? undefined : JSON.stringify(body)
      });
      return this.parseResponse<T>(retryRes);
    }
    return this.parseResponse<T>(res);
  }

  async get<T>(endpoint: string): Promise<T> {
    const res = await fetch(`${this.baseUrl}/${endpoint}`, {
      method: 'GET',
      headers: this.getHeaders(endpoint)
    });
    return this.handleResponse<T>(res, 'GET', endpoint);
  }

  async post<T>(endpoint: string, data: unknown): Promise<T> {
    const res = await fetch(`${this.baseUrl}/${endpoint}`, {
      method: 'POST',
      headers: this.getHeaders(endpoint),
      body: JSON.stringify(data)
    });
    return this.handleResponse<T>(res, 'POST', endpoint, data);
  }

  async put<T>(endpoint: string, data: unknown): Promise<T> {
    const res = await fetch(`${this.baseUrl}/${endpoint}`, {
      method: 'PUT',
      headers: this.getHeaders(endpoint),
      body: JSON.stringify(data)
    });
    return this.handleResponse<T>(res, 'PUT', endpoint, data);
  }

  async patch<T>(endpoint: string, data: unknown, options?: RequestOptions): Promise<T> {
    const res = await fetch(`${this.baseUrl}/${endpoint}`, {
      method: 'PATCH',
      headers: this.getHeaders(endpoint, options),
      body: JSON.stringify(data)
    });
    return this.handleResponse<T>(res, 'PATCH', endpoint, data, options);
  }

  async delete<T>(endpoint: string, options?: RequestOptions): Promise<T> {
    const res = await fetch(`${this.baseUrl}/${endpoint}`, {
      method: 'DELETE',
      headers: this.getHeaders(endpoint, options)
    });
    return this.handleResponse<T>(res, 'DELETE', endpoint, undefined, options);
  }

  /**
   * POST multipart/form-data (file uploads). Content-Type stays unset so fetch
   * adds the multipart boundary itself.
   */
  async postForm<T>(endpoint: string, form: FormData): Promise<T> {
    const headers = this.getHeaders(endpoint) as Record<string, string>;
    delete headers['Content-Type'];

    let res = await fetch(`${this.baseUrl}/${endpoint}`, {
      method: 'POST',
      headers,
      body: form
    });

    if (res.status === 401 && !this.isRefreshEndpoint(endpoint)) {
      const newAccessToken = await this.tryRefreshToken();
      headers.Authorization = `Bearer ${newAccessToken}`;
      res = await fetch(`${this.baseUrl}/${endpoint}`, {
        method: 'POST',
        headers,
        body: form
      });
    }

    return this.parseResponse<T>(res);
  }

  /** Absolute URL + auth headers for binary downloads (expo-file-system). */
  getAuthorizedRequest(endpoint: string): { url: string; headers: Record<string, string> } {
    const headers = this.getHeaders(endpoint) as Record<string, string>;
    delete headers['Content-Type'];
    return { url: `${this.baseUrl}/${endpoint}`, headers };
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
