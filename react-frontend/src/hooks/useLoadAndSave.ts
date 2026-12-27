import { useCallback, useEffect, useRef, useState } from 'react';

const messageOf = (e: unknown, fallback: string) => (e instanceof Error && e.message ? e.message : fallback);

interface Messages {
  /** Shown when loading fails; the server's own message when left out. */
  loadFailed?: string;
  /** Shown when a write fails without a message. */
  saveFailed?: string;
}

/**
 * Something a screen loads, changes and loads again. `load` runs when `key`
 * changes (an empty key waits), and the last answer stays up meanwhile.
 */
export function useLoadAndSave<T>(key: string, load: () => Promise<T>, { loadFailed, saveFailed }: Messages = {}) {
  const [loaded, setLoaded] = useState<{ key: string; data: T }>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [version, setVersion] = useState(0);
  const latestLoad = useRef(load);
  latestLoad.current = load;
  useEffect(() => {
    if (!key) return;
    let live = true;
    latestLoad.current().then(
      (data) => {
        if (!live) return;
        setLoaded({ key, data });
        setError('');
      },
      (e) => {
        if (live) setError(loadFailed ?? messageOf(e, 'Could not load this.'));
      },
    );
    return () => {
      live = false;
    };
  }, [key, version, loadFailed]);
  const reload = useCallback(() => setVersion((v) => v + 1), []);
  /** Runs a write, then loads the answer again. True when it worked. */
  const run = async (call: () => Promise<unknown>) => {
    if (busy) return false;
    setBusy(true);
    setError('');
    try {
      await call();
      reload();
      return true;
    } catch (e) {
      setError(messageOf(e, saveFailed ?? 'Could not save this.'));
      return false;
    } finally {
      setBusy(false);
    }
  };
  return { data: loaded?.data, loadedKey: loaded?.key, busy, error, reload, run };
}
