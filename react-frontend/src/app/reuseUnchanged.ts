import type { Reducer, UnknownAction } from '@reduxjs/toolkit';

const isObject = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null;

const isPlain = (value: Record<string, unknown>) =>
  Array.isArray(value) || Object.getPrototypeOf(value) === Object.prototype;

/** `next`, with every part that says the same as in `previous` replaced by that part of `previous`. */
export function reuseEqual<T>(previous: unknown, next: T): T {
  if (Object.is(previous, next) || !isObject(previous) || !isObject(next)) return next;
  if (Array.isArray(next)) {
    if (!Array.isArray(previous)) return next;
    // Rows are matched by id, so one added at the top doesn't make the rest new.
    let byId: Map<unknown, unknown> | undefined;
    const oldRow = (row: unknown, index: number) => {
      const atIndex: unknown = previous[index];
      if (!isObject(row) || row.id === undefined || (isObject(atIndex) && atIndex.id === row.id)) return atIndex;
      byId ??= new Map(previous.map((old: unknown) => [isObject(old) ? old.id : undefined, old]));
      return byId.get(row.id);
    };
    const rows = next.map((row: unknown, index) => reuseEqual(oldRow(row, index), row));
    if (rows.length === previous.length && rows.every((row, index) => Object.is(row, previous[index]))) return previous as T;
    return rows as T;
  }
  if (Array.isArray(previous) || !isPlain(previous) || !isPlain(next)) return next;
  const keys = Object.keys(next);
  let same = keys.length === Object.keys(previous).length;
  const copy: Record<string, unknown> = {};
  for (const key of keys) {
    copy[key] = reuseEqual(previous[key], next[key]);
    if (!(key in previous) || !Object.is(copy[key], previous[key])) same = false;
  }
  return (same ? previous : copy) as T;
}

/**
 * Keeps what a reload didn't change. The server's answer is a new object for
 * every row even when nothing is different, and each new object would draw its
 * part of the screen again. The slices in `except` are left as they come.
 */
export function reuseUnchanged<S extends object, A extends UnknownAction, P>(
  reducer: Reducer<S, A, P>,
  except: (keyof S)[] = []
): Reducer<S, A, P> {
  return (state, action) => {
    const next = reducer(state, action);
    if (!state || next === state || !action.type.endsWith('/fulfilled')) return next;
    const reused = reuseEqual(state, next);
    if (except.every((slice) => reused[slice] === next[slice])) return reused;
    return { ...reused, ...Object.fromEntries(except.map((slice) => [slice, next[slice]])) };
  };
}
