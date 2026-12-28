import { useCallback, useEffect, useState } from 'react';
import { errorText } from './errors';

/**
 * One API answer and the writes that change it. The last answer stays up while
 * the next one loads.
 *
 * `load` must be memoized: a new one loads again, a null one waits.
 */
export function useLoaded<T>(load: (() => Promise<T>) | null, describeLoadError: (err: unknown) => string) {
  const [data, setData] = useState<T>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [version, setVersion] = useState(0);

  useEffect(() => {
    if (!load) return;
    let live = true;
    load().then(
      (answer) => {
        if (!live) return;
        setData(answer);
        setError('');
      },
      (err) => {
        if (live) setError(describeLoadError(err));
      }
    );
    return () => {
      live = false;
    };
    // describeLoadError only words the message; it never means loading again
  }, [load, version]);

  const reload = useCallback(() => setVersion((v) => v + 1), []);

  /** Runs a write, then loads the answer again. True when it worked. */
  const run = async (write: () => Promise<unknown>, fallback = 'Could not save this.') => {
    if (busy) return false;
    setBusy(true);
    setError('');
    try {
      await write();
      reload();
      return true;
    } catch (err) {
      setError(errorText(err, fallback));
      return false;
    } finally {
      setBusy(false);
    }
  };

  return { data, busy, error, reload, run };
}
