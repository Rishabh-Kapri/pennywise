/** Longer than any read should take, even on a poor connection. */
const TIMEOUT_MS = 30_000;

/**
 * `fetch` that gives up. React Native sets no network timeout on Android, so a
 * request on a connection that died (the phone slept or changed networks) would
 * otherwise stay pending for good. Use for reads, refresh and idempotent
 * writes (e.g. ingest deduplicates SMS). A timed-out write may have reached the server.
 */
export async function fetchWithTimeout(url: string, init: RequestInit, timeoutMs = TIMEOUT_MS): Promise<Response> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    return await fetch(url, { ...init, signal: controller.signal });
  } catch (error) {
    if (controller.signal.aborted) throw new Error('The server took too long to answer');
    throw error;
  } finally {
    clearTimeout(timer);
  }
}
