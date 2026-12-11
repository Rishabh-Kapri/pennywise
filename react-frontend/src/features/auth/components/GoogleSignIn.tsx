import type { ReactNode } from 'react';
import { GoogleOAuthProvider } from '@react-oauth/google';
import { config } from '@/config/env';

/** Loads Google's sign-in script for what's inside. Wrap only what needs it: the script is large. */
export function GoogleSignIn({ children }: { children: ReactNode }) {
  return <GoogleOAuthProvider clientId={config.googleClientId}>{children}</GoogleOAuthProvider>;
}
