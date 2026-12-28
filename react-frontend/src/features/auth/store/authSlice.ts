import {
  createAsyncThunk,
  createSlice,
  isPending,
  isFulfilled,
  isRejected,
  type PayloadAction,
} from '@reduxjs/toolkit';
import type { RootState } from '@/app/store';
import { LoadingState } from '@/utils';
import type { AuthState, LoginResponse } from '../types/auth.types';
import { apiClient, type RefreshedToken } from '@/utils/api';
import { signedOut, storedRefreshToken } from './session';

const initialState: AuthState = { ...signedOut, loading: LoadingState.IDLE, error: null };

const login = async (path: string, body: object, failed: string, reject: (message: string) => unknown) => {
  try {
    return await apiClient.post<LoginResponse>(path, body);
  } catch (error) {
    return reject(error instanceof Error ? error.message : failed) as never;
  }
};

/** Signs in with a Google authorization code. */
export const loginWithGoogle = createAsyncThunk<LoginResponse, string, { rejectValue: string }>(
  'auth/loginWithGoogle',
  (code, { rejectWithValue }) => login('auth/google', { code }, 'Login failed', rejectWithValue),
);

/** Signs in to the seeded demo account (no Google required). */
export const loginAsDemo = createAsyncThunk<LoginResponse, void, { rejectValue: string }>(
  'auth/loginAsDemo',
  (_, { rejectWithValue }) => login('auth/demo', {}, 'Demo login failed', rejectWithValue),
);

export const logout = createAsyncThunk<void, void, { state: RootState }>(
  'auth/logout',
  async (_, { dispatch, getState }) => {
    const refreshToken = storedRefreshToken(getState().auth);
    const revoke = refreshToken && apiClient.post('auth/logout', { refreshToken });
    // Local sign-out must also work while the server is unreachable.
    dispatch(sessionEnded());
    if (revoke) await revoke.catch(() => undefined);
  },
);

const authSlice = createSlice({
  name: 'auth',
  initialState,
  reducers: {
    /** apiClient got a new access token. */
    tokenRefreshed: (state, action: PayloadAction<RefreshedToken>) => {
      if (!state.tokens) return;
      state.tokens.accessToken = action.payload.accessToken;
      if (action.payload.refreshToken) state.tokens.refreshToken = action.payload.refreshToken;
      state.tokens.expiresAt = Date.now() + action.payload.expiresIn * 1000;
    },
    /** Signed out, here or because the session ended on the server. */
    sessionEnded: () => initialState,
  },
  extraReducers: (builder) => {
    builder
      .addMatcher(isPending(loginWithGoogle, loginAsDemo), (state) => {
        state.loading = LoadingState.PENDING;
        state.error = null;
      })
      .addMatcher(isFulfilled(loginWithGoogle, loginAsDemo), (state, action) => {
        const { user, accessToken, refreshToken, expiresIn } = action.payload;
        state.sessionId = action.meta.requestId;
        state.user = user;
        state.tokens = { accessToken, refreshToken, expiresAt: Date.now() + expiresIn * 1000 };
        state.loading = LoadingState.SUCCESS;
        state.error = null;
      })
      .addMatcher(isRejected(loginWithGoogle, loginAsDemo), (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = action.payload ?? 'Login failed';
      });
  },
});

// Selectors
export const selectUser = (state: RootState) => state.auth.user;
export const selectIsAuthenticated = (state: RootState) => !!state.auth.tokens;
export const selectAuthLoading = (state: RootState) => state.auth.loading;
export const selectAuthError = (state: RootState) => state.auth.error;
export const selectAccessToken = (state: RootState) => state.auth.tokens?.accessToken;
/** The shared demo account: destructive/config actions are disabled for it. */
export const DEMO_USER_EMAIL = 'demo@pennywise.local';
export const selectIsDemoUser = (state: RootState) => state.auth.user?.email === DEMO_USER_EMAIL;

export const { tokenRefreshed, sessionEnded } = authSlice.actions;
export default authSlice.reducer;
