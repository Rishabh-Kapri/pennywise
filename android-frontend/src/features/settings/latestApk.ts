import { apiClient } from '../../utils/api';

/** The newest preview APK, or null when the server has none to offer. */
export interface LatestApk {
  version: string;
  url: string;
  /** Expo deletes the file then. */
  expiresAt: string;
}

export const fetchLatestApk = () => apiClient.get<LatestApk | null>('app/android');

/** Whether version `a` is newer than `b`, by number: 0.10.0 is newer than 0.9.0. */
export function isNewer(a: string, b: string): boolean {
  const [x, y] = [a, b].map((version) => version.split('.').map(Number));
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const difference = (x[i] ?? 0) - (y[i] ?? 0);
    if (difference) return difference > 0;
  }
  return false;
}

export function isExpired(apk: LatestApk, now = Date.now()): boolean {
  return Date.parse(apk.expiresAt) <= now;
}
