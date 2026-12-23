import { config } from '../config/env';
import type { AuthTokens, RefreshTokenResponse } from '../features/auth/types';
import { fetchWithTimeout } from './fetchWithTimeout';
import { loadAuthFromStorage, saveAuthToStorage } from './storage';

export class RefreshRejected extends Error {}

const pending = new Map<string, Promise<AuthTokens>>();

// Redux can still hold the previous token after a widget, SMS or location task ran.
// Always take the refresh credential from storage, including on a websocket reconnect.
export async function refreshSession(userId: string, accessToken: string): Promise<AuthTokens> {
  const { user, tokens } = await loadAuthFromStorage();
  if (!tokens || !user || user.id !== userId) throw new Error('Session changed or unavailable');
  if (tokens.accessToken !== accessToken && tokens.expiresAt > Date.now() + 60_000) return tokens;

  const key = tokens.refreshToken;
  const active = pending.get(key);
  if (active) return active;
  const request = rotate(userId, key).finally(() => pending.delete(key));
  pending.set(key, request);
  return request;
}

async function rotate(userId: string, refreshToken: string): Promise<AuthTokens> {
  const res = await fetchWithTimeout(`${config.apiBaseUrl}/auth/refresh`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ refreshToken })
  });
  const data: RefreshTokenResponse | null = res.ok ? await res.json() : null;

  // A separate Android runtime may have refreshed, signed out or changed accounts.
  const { user, tokens } = await loadAuthFromStorage();
  if (!tokens || !user || user.id !== userId) throw new Error('Session changed or unavailable');
  if (tokens.refreshToken !== refreshToken) return tokens;
  if (res.status === 401) throw new RefreshRejected('Refresh failed');
  if (!data?.accessToken) throw new Error(`Refresh failed (${res.status})`);

  const next = {
    accessToken: data.accessToken,
    expiresAt: Date.now() + (data.expiresIn ?? 900) * 1000,
    refreshToken: data.refreshToken || refreshToken
  };
  // A grace response carries only access. Never overwrite the winning rotation
  // with an old refresh token if the other runtime is still writing it.
  if (data.refreshToken) await saveAuthToStorage(user, next);
  return next;
}
