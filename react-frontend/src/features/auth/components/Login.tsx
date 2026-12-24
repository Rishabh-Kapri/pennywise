import { useEffect, type ReactNode } from 'react';
import { useGoogleLogin } from '@react-oauth/google';
import { Link, useLocation, useNavigate } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { useTheme } from '@/components/theme/ThemeContext';
import { ThemeToggle } from '@/components/theme/ThemeToggle';
import { config } from '@/config/env';
import { loginWithGoogle, loginAsDemo, selectAuthLoading, selectAuthError, selectIsAuthenticated } from '@/features/auth/store/authSlice';
import { Brand } from '@/features/home/components/Brand';
import { Horizon } from '@/features/home/components/Horizon';
import site from '@/features/home/components/Site.module.css';
import { usePageTitle } from '@/features/home/components/usePageTitle';
import { LoadingState, errorText, toast } from '@/utils';
import { GoogleSignIn } from './GoogleSignIn';
import styles from './Login.module.css';

const GoogleMark = () => (
  <svg viewBox="0 0 48 48" width={19} height={19} aria-hidden="true">
    <path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z" />
    <path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z" />
    <path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z" />
    <path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z" />
  </svg>
);

function GoogleButton({ disabled, children }: { disabled: boolean; children: ReactNode }) {
  const dispatch = useAppDispatch();
  const openGoogle = useGoogleLogin({
    flow: 'auth-code', // the library adds `openid profile email`; Gmail is granted in Settings → Email sync
    // a failed sign-in shows under the buttons, from the auth slice
    onSuccess: (codeResponse) => void dispatch(loginWithGoogle(codeResponse.code)),
    onError: () => toast.error('Google sign-in failed'),
  });

  return (
    <button type="button" className={site.button} disabled={disabled} onClick={() => openGoogle()}>
      <GoogleMark />
      {children}
    </button>
  );
}

/** `/login` and `/signup`: the same Google sign-in, which makes the account if there isn't one. */
export function Login() {
  const dispatch = useAppDispatch();
  const navigate = useNavigate();
  const { theme } = useTheme();
  const signingUp = useLocation().pathname === '/signup';
  const pending = useAppSelector(selectAuthLoading) === LoadingState.PENDING;
  const error = useAppSelector(selectAuthError);
  const isAuthenticated = useAppSelector(selectIsAuthenticated);
  usePageTitle(signingUp ? 'Sign up' : 'Log in');

  useEffect(() => {
    if (isAuthenticated) {
      navigate('/dashboard', { replace: true });
    }
  }, [isAuthenticated, navigate]);

  return (
    <div className={`${site.page} ${styles.page}`} data-home-theme={theme}>
      <header className={styles.header}>
        <Brand />
        <ThemeToggle />
      </header>

      <main className={styles.main}>
        <h1>{signingUp ? 'Create your account' : 'Log in to Pennywise'}</h1>

        <div className={styles.buttons}>
          {config.googleClientId && (
            <GoogleSignIn>
              <GoogleButton disabled={pending}>{signingUp ? 'Sign up with Google' : 'Continue with Google'}</GoogleButton>
            </GoogleSignIn>
          )}
          {config.demoMode && (
            <button
              type="button"
              className={site.button}
              data-variant={config.googleClientId ? 'quiet' : undefined}
              disabled={pending}
              onClick={() => void dispatch(loginAsDemo())}
            >
              Try demo
            </button>
          )}
          {!config.googleClientId && !config.demoMode && <p className={styles.note}>Google sign-in isn’t set up on this server.</p>}
        </div>

        {/* Keeps its line when empty, so signing in moves nothing. */}
        <div className={styles.status}>
          <p role="status">{pending && 'Signing you in…'}</p>
          {error && !pending && <p role="alert">{errorText(error)}</p>}
        </div>

        {signingUp && config.googleClientId && (
          <p className={styles.note}>Google shares your name, email and photo. Connecting Gmail is a separate step, and it’s up to you.</p>
        )}
        <p className={styles.switch}>
          {signingUp ? 'Already have an account?' : 'New to Pennywise?'} <Link to={signingUp ? '/login' : '/signup'}>{signingUp ? 'Log in' : 'Sign up'}</Link>
        </p>
      </main>

      <footer className={styles.footer}>
        <Horizon risen={pending || isAuthenticated} />
        <p>
          By continuing, you agree to the <Link to="/terms">terms</Link> and <Link to="/privacy">privacy policy</Link>.
        </p>
      </footer>
    </div>
  );
}
