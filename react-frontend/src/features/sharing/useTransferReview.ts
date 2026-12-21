import { useAppDispatch, useAppSelector } from '../../app/hooks';
import { fetchAllCategoryGroups, fetchInflowAmount } from '../category/store/categorySlice';
import { useEffect, useRef, useState } from 'react';
import { apiClient } from '../../utils/api';

type Entry = { id: string; version: number; account: string; date: string; payee: string; category: string };
type Pair = {
  debit: Entry;
  credit: Entry;
  amount: string;
  referenceMatch: boolean;
  timeMatch: boolean;
  accountMatch: boolean;
  ambiguous: boolean;
};
const path = 'audit/transfer-candidates';

export const pairKey = (p: Pair) => p.debit.id + '/' + p.credit.id;
export const evidence = (p: Pair) =>
  [
    p.referenceMatch && 'Bank reference matches',
    p.accountMatch && 'Account name matches',
    p.timeMatch && 'Within 5 minutes',
  ]
    .filter(Boolean)
    .join(' · ') || 'Amount and dates only';
export const describe = (e: Entry) =>
  [
    new Date(e.date + 'T00:00:00').toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' }),
    e.payee,
    e.category || 'Uncategorized',
  ]
    .filter(Boolean)
    .join(' · ');
export const amount = (p: Pair) => '₹' + Number(p.amount).toLocaleString('en-IN', { maximumFractionDigits: 2 });
export const explanation =
  'Linking keeps both entries, replaces payees and clears categories and payer assignments. If only one side counts toward the budget, its budget impact stays the same.';
export function useTransferReview() {
  const dispatch = useAppDispatch();
  const month = useAppSelector((state) => state.budgets.selectedMonth);
  const [pairs, setPairs] = useState<Pair[]>();
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState<Pair[]>([]);
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [progress, setProgress] = useState('');
  const active = useRef(true);
  const pending = useRef(false);
  useEffect(() => {
    active.current = true;
    return () => {
      active.current = false;
    };
  }, []);
  const visible = (pairs ?? []).filter((p) =>
    [
      p.amount,
      amount(p),
      p.debit.account,
      p.credit.account,
      p.debit.date,
      p.credit.date,
      describe(p.debit),
      describe(p.credit),
      evidence(p),
    ]
      .join(' ')
      .toLowerCase()
      .includes(query.trim().toLowerCase()),
  );
  const checked = (p: Pair) => selected.includes(p);
  const conflicts = (p: Pair) =>
    !checked(p) && selected.some((x) => x.debit.id === p.debit.id || x.credit.id === p.credit.id);
  function toggle(p: Pair) {
    if (pending.current || conflicts(p)) return;
    setMessage('');
    setSelected((old) => {
      if (old.includes(p)) return old.filter((x) => x !== p);
      if (old.some((x) => x.debit.id === p.debit.id || x.credit.id === p.credit.id)) return old;
      return [...old, p];
    });
  }
  async function review(action?: 'link' | 'separate') {
    if (pending.current || (action && !selected.length)) return;
    pending.current = true;
    setBusy(true);
    setMessage('');
    setOpen(true);
    let done = 0;
    let result = '';
    try {
      if (action) {
        // The API validates and audits each pair independently. Stop at the first conflict.
        for (const pair of selected) {
          if (!active.current) break;
          setProgress('Saving ' + (done + 1) + ' of ' + selected.length + '…');
          try {
            await apiClient.post(path, { pair, action });
            done++;
          } catch {
            result = 'Saved ' + done + ' of ' + selected.length + '. Check the remaining matches.';
            break;
          }
        }
        if (action === 'link' && done && active.current) {
          dispatch(fetchInflowAmount());
          if (month) dispatch(fetchAllCategoryGroups(month));
        }
        if (!result)
          result =
            action === 'link'
              ? 'Linked ' + done + '. Undo individually in Budget history.'
              : 'Kept ' + done + ' separate.';
      }
      setSelected([]);
      if (!active.current) return;
      setProgress('Checking…');
      const data = await apiClient.get<Pair[]>(path);
      setPairs(data ?? []);
      setMessage(result);
    } catch {
      setPairs(undefined);
      setMessage((result + ' Could not load matches. Refresh to retry.').trim());
    } finally {
      pending.current = false;
      setBusy(false);
      setProgress('');
    }
  }
  return {
    open,
    close: () => {
      if (!busy) {
        setOpen(false);
        setQuery('');
        setSelected([]);
        setPairs(undefined);
        setMessage('');
      }
    },
    busy,
    message: progress || message,
    review,
    visible,
    query,
    setQuery,
    checked,
    conflicts,
    toggle,
    count: selected.length,
    hidden: selected.filter((p) => !visible.includes(p)).length,
    clear: () => setSelected([]),
    summary: pairs
      ? pairs.length === 0
        ? 'No possible transfers found.'
        : visible.length + ' of ' + pairs.length + (pairs.length === 50 ? '+' : '') + ' matches'
      : '',
  };
}
