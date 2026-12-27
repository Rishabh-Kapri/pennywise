import type { ActionReducerMapBuilder, AsyncThunk, Draft, SerializedError } from '@reduxjs/toolkit';
import { LoadingState } from './common.constants';

interface Loadable {
  loading: LoadingState;
  error: string | null;
}

type FulfilledAction<Result, Arg> = { payload: Result; meta: { arg: Arg } };

/**
 * The cases every loading thunk shares: `loading` follows the request, and
 * `error` is cleared when it starts and set when it fails (`failed` is used
 * when the error has no message). `onDone` stores the answer.
 */
export function addLoadingCases<State extends Loadable, Result, Arg>(
  builder: ActionReducerMapBuilder<State>,
  // The thunk's config (its dispatch and state types) doesn't matter here.
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  thunk: AsyncThunk<Result, Arg, any>,
  failed: string | null,
  onDone: (state: Draft<State>, action: FulfilledAction<Result, Arg>) => void,
  onFail?: (state: Draft<State>) => void,
) {
  builder
    .addCase(thunk.pending, (state) => {
      state.loading = LoadingState.PENDING;
      state.error = null;
    })
    .addCase(thunk.fulfilled, (state, action) => {
      state.loading = LoadingState.SUCCESS;
      onDone(state, action);
    })
    .addCase(thunk.rejected, (state, action) => {
      state.loading = LoadingState.ERROR;
      state.error = (action.error as SerializedError).message ?? failed;
      onFail?.(state);
    });
}
