/**
 * What the websocket says that isn't about a job (those go to `jobSlice`).
 * `synced`: connected, or told that updates were lost, so load again whatever
 * must not be stale.
 */
export type LiveEvent = { type: 'synced' } | { type: 'alerts' } | { type: 'runEnded'; runId: string };

const listeners = new Set<(event: LiveEvent) => void>();

/** Called by `WebSocketProvider`. */
export function publishLive(event: LiveEvent) {
  for (const listener of listeners) listener(event);
}

/** Listens for live events; returns the unsubscribe. */
export function onLive(listener: (event: LiveEvent) => void): () => void {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}
