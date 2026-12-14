import { createAsyncThunk, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import { apiClient, isSessionExpired } from '../../../utils/api';
import { LoadingState } from '../../../utils/constants';
import { clearAuthFromStorage, loadAuthFromStorage, loadBudgets, loadLastVisit, saveAuthToStorage, type LastVisit } from '../../../utils/storage';
import type { RootState } from '../../../app/store';
import type { Budget } from '../../budget/types';
import type { AuthState, GoogleLoginRequest, LoginResponse, RefreshTokenResponse, AuthTokens, User } from '../types';

const initialState: AuthState = {
  user: null,
  tokens: null,
  isAuthenticated: false,
  loading: LoadingState.IDLE,
  hydrated: false,
  error: null
};

interface RestoredSession {
  user: User | null;
  tokens: AuthTokens | null;
  budgets: Budget[];
  lastVisit: LastVisit | null;
}

/** Restores the last launch's session, budgets (for the budget slice) and figures (`app/lastVisit.ts`). */
export const hydrateAuth = createAsyncThunk<RestoredSession>(
  'auth/hydrateAuth',
  async () => {
    const [session, budgets, lastVisit] = await Promise.all([loadAuthFromStorage(), loadBudgets(), loadLastVisit()]);
    return { ...session, budgets, lastVisit };
  }
);

export const loginWithGoogle = createAsyncThunk<LoginResponse, GoogleLoginRequest, { rejectValue: string }>(
  'auth/loginWithGoogle',
  async (request, { rejectWithValue }) => {
    try {
      const response = await apiClient.post<LoginResponse>('auth/google', request);
      const tokens = {
        accessToken: response.accessToken,
        refreshToken: response.refreshToken,
        expiresAt: Date.now() + response.expiresIn * 1000
      };
      await saveAuthToStorage(response.user, tokens);
      return response;
    } catch (error) {
      return rejectWithValue(error instanceof Error ? error.message : 'Login failed');
    }
  }
);

interface RefreshFailure {
  message: string;
  sessionExpired: boolean; // false when the server just couldn't be reached
}

export const refreshAccessToken = createAsyncThunk<
  RefreshTokenResponse,
  void,
  { state: RootState; rejectValue: RefreshFailure }
>(
  'auth/refreshAccessToken',
  async (_, { getState, rejectWithValue }) => {
    try {
      const refreshToken = getState().auth.tokens?.refreshToken;
      if (!refreshToken) return rejectWithValue({ message: 'No refresh token available', sessionExpired: true });
      const response = await apiClient.post<RefreshTokenResponse>('auth/refresh', { refreshToken });
      // The server rotates the refresh token; an empty one means another
      // request already did, so keep the one we sent.
      const rotated = { ...response, refreshToken: response.refreshToken || refreshToken };
      const user = getState().auth.user;
      if (user) {
        await saveAuthToStorage(user, {
          accessToken: rotated.accessToken,
          refreshToken: rotated.refreshToken,
          expiresAt: Date.now() + rotated.expiresIn * 1000
        });
      }
      return rotated;
    } catch (error) {
      return rejectWithValue({
        message: error instanceof Error ? error.message : 'Token refresh failed',
        sessionExpired: isSessionExpired(error)
      });
    }
  }
);

export const logout = createAsyncThunk('auth/logout', async (_, { getState }) => {
  const state = getState() as RootState;
  try {
    // stop transaction pushes for this device (dynamic import avoids a cycle)
    const { unregisterDevicePushToken } = await import('../../notifications/push');
    await unregisterDevicePushToken();
  } catch {
    // best-effort; logout proceeds regardless
  }
  try {
    if (state.auth.tokens?.refreshToken) {
      await apiClient.post('auth/logout', { refreshToken: state.auth.tokens.refreshToken });
    }
  } catch {
    // API route is currently optional; local logout still succeeds.
  }
  await clearAuthFromStorage();
});

const authSlice = createSlice({
  name: 'auth',
  initialState,
  reducers: {
    resetAuth: (state) => {
      state.user = null;
      state.tokens = null;
      state.isAuthenticated = false;
      state.error = null;
    }
  },
  extraReducers: (builder) => {
    builder
      .addCase(hydrateAuth.fulfilled, (state, action) => {
        state.user = action.payload.user;
        state.tokens = action.payload.tokens;
        state.isAuthenticated = Boolean(action.payload.tokens);
        state.hydrated = true;
      })
      .addCase(hydrateAuth.rejected, (state) => {
        state.hydrated = true;
      })
      .addCase(loginWithGoogle.pending, (state) => {
        state.loading = LoadingState.PENDING;
        state.error = null;
      })
      .addCase(loginWithGoogle.fulfilled, (state, action: PayloadAction<LoginResponse>) => {
        state.loading = LoadingState.SUCCESS;
        state.user = action.payload.user;
        state.tokens = {
          accessToken: action.payload.accessToken,
          refreshToken: action.payload.refreshToken,
          expiresAt: Date.now() + action.payload.expiresIn * 1000
        };
        state.isAuthenticated = true;
      })
      .addCase(loginWithGoogle.rejected, (state, action) => {
        state.loading = LoadingState.ERROR;
        state.error = action.payload ?? 'Login failed';
      })
      .addCase(refreshAccessToken.fulfilled, (state, action) => {
        if (!state.tokens) return;
        state.tokens.accessToken = action.payload.accessToken;
        if (action.payload.refreshToken) state.tokens.refreshToken = action.payload.refreshToken;
        state.tokens.expiresAt = Date.now() + action.payload.expiresIn * 1000;
      })
      .addCase(refreshAccessToken.rejected, (state, action) => {
        if (!action.payload?.sessionExpired) return;
        state.user = null;
        state.tokens = null;
        state.isAuthenticated = false;
      })
      .addCase(logout.fulfilled, (state) => {
        state.user = null;
        state.tokens = null;
        state.isAuthenticated = false;
        state.loading = LoadingState.IDLE;
      });
  }
});

export const { resetAuth } = authSlice.actions;
export default authSlice.reducer;

export const selectAccessToken = (state: RootState) => state.auth.tokens?.accessToken;
