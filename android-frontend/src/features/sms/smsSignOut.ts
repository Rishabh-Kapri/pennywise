import type { Middleware } from '@reduxjs/toolkit';
import type { RootState } from '../../app/store';
import { logout } from '../auth/store/authSlice';
import { clearSmsForUser } from './smsForwarder';

/**
 * Turns SMS sync off when the member signs out on purpose. An expired session
 * keeps the route and the queue: both are bound to the member, so nobody else
 * can use them, and forwarding goes on once they sign in again. Runs on
 * `pending`, because a sign-out whose session expires midway never fulfils.
 */
export const smsSignOutMiddleware: Middleware = (store) => (next) => (action) => {
  if (logout.pending.match(action)) {
    const { user } = (store.getState() as RootState).auth;
    if (user) void clearSmsForUser(user.id).catch(() => undefined);
  }
  return next(action);
};
