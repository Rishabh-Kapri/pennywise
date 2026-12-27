import type { AuthState } from '../types/auth.types';

export const AUTH_STORAGE_KEY = 'pennywise_auth';
type Session = Pick<AuthState, 'user' | 'tokens' | 'sessionId'>;

/** null means signed out. With storage disabled the in-memory session still works. */
function readSession(): Session | null | undefined {
  let stored;
  try {
    stored = localStorage.getItem(AUTH_STORAGE_KEY);
  } catch {
    return undefined;
  }
  if (!stored) return null;
  try {
    const { user, tokens, sessionId } = JSON.parse(stored);
    if (!user?.id || !tokens) return null;
    // Older logins have no session id. New logins get one even for the same user.
    return { user, tokens, sessionId: sessionId ?? user.id };
  } catch {
    return null;
  }
}

export const signedOut = { user: null, tokens: null, sessionId: null };

export function loadSession(): Session {
  const stored = readSession();
  return stored?.tokens?.refreshToken ? stored : signedOut;
}

export function ownsSession(auth: Session, stored = readSession()): boolean {
  if (stored === undefined) return true;
  return auth.sessionId === (stored?.sessionId ?? null) && auth.user?.id === stored?.user?.id;
}

/** A sibling tab may have rotated our token, signed out, or started a different session. */
export function storedRefreshToken(auth: Session): string | undefined {
  const stored = readSession();
  if (!ownsSession(auth, stored)) return undefined;
  return (stored ?? auth).tokens?.refreshToken;
}

export function saveSession({ user, tokens, sessionId }: Session) {
  try {
    if (user && tokens) localStorage.setItem(AUTH_STORAGE_KEY, JSON.stringify({ user, tokens, sessionId }));
    else localStorage.removeItem(AUTH_STORAGE_KEY);
  } catch (e) {
    console.error('Error saving auth to storage:', e);
  }
}
