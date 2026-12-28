import { useCallback, useEffect, useMemo, useState } from 'react';
import { useAppSelector } from '../../app/hooks';
import { errorMessage } from '../../utils/errors';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { sendPicked } from './smsImport';
import { readInbox, type Inbox } from './smsInbox';

export const plural = (count: number) => `${count} message${count === 1 ? '' : 's'}`;

/** The last `days` days of the inbox. `reload` reads it again, asking for access if it has to. */
function useInbox(days: number, onRead: (ids: ReadonlySet<string>) => void) {
  const [inbox, setInbox] = useState<Inbox | null>(null);
  const [error, setError] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let current = true;
    setInbox(null);
    setError('');
    readInbox(days).then(
      (read) => {
        if (!current) return;
        setInbox(read);
        onRead(new Set(read.denied ? [] : read.messages.map((message) => message.id)));
      },
      (err: unknown) => current && setError(errorMessage(err, "Couldn't read your messages."))
    );
    return () => {
      current = false;
    };
  }, [days, attempt, onRead]);

  return { inbox, error, reload: () => setAttempt((n) => n + 1) };
}

/** Which inbox messages are ticked, and sending those to the budget that's open. */
export function useSmsImport(days: number) {
  const budgetId = useAppSelector(selectSelectedBudget)?.id;
  const userId = useAppSelector((state) => state.auth.user?.id);
  const [picked, setPicked] = useState<ReadonlySet<string>>(new Set());
  const [sent, setSent] = useState<ReadonlySet<string>>(new Set());
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const [result, setResult] = useState('');
  const [sendError, setSendError] = useState('');

  // A shorter period drops the ticks it no longer shows.
  const keepShown = useCallback(
    (ids: ReadonlySet<string>) => setPicked((before) => new Set([...before].filter((id) => ids.has(id)))),
    []
  );
  const { inbox, error: loadError, reload } = useInbox(days, keepShown);
  const messages = useMemo(() => (inbox && !inbox.denied ? inbox.messages : []), [inbox]);

  const toggle = useCallback(
    (id: string) =>
      setPicked((before) => {
        const next = new Set(before);
        if (!next.delete(id)) next.add(id);
        return next;
      }),
    []
  );

  const setAll = (ids: string[], on: boolean) =>
    setPicked((before) => {
      const next = new Set(before);
      for (const id of ids) {
        if (on) next.add(id);
        else next.delete(id);
      }
      return next;
    });

  const send = async () => {
    if (!budgetId || !userId) return;
    const chosen = messages.filter(({ id }) => picked.has(id));
    setResult('');
    setSendError('');
    setProgress({ done: 0, total: chosen.length });
    const outcome = await sendPicked(chosen, { userId, budgetId }, (done) => setProgress({ done, total: chosen.length }));
    setProgress(null);
    const done = new Set(outcome.sent);
    setSent((before) => new Set([...before, ...done]));
    setPicked((before) => new Set([...before].filter((id) => !done.has(id))));
    if (done.size > 0) {
      const had = outcome.duplicates;
      setResult(
        had === done.size
          ? `Pennywise already had ${done.size === 1 ? 'this message' : `all ${done.size} messages`}, so nothing was added twice.`
          : `Sent ${plural(done.size)}${had ? `, ${had} of which Pennywise already had` : ''}. New transactions appear as they're read.`
      );
    }
    if (outcome.error) {
      const left = chosen.length - done.size;
      setSendError(`${plural(left)} not sent, and still ticked. ${outcome.error}`);
    }
  };

  return { inbox, messages, loadError, reload, picked, sent, toggle, setAll, progress, result, sendError, send };
}
