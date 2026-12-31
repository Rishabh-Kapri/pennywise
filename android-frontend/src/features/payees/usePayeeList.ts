import { useMemo } from 'react';
import { useAppSelector } from '../../app/hooks';
import { findDuplicateGroups } from './payeeUtils';
import { useIsOrdinaryPayee } from './useIsOrdinaryPayee';
import type { Payee, PayeeRule, PayeeStats } from './types';

export type Filter = 'all' | 'rules' | 'norules' | 'unused' | 'duplicates' | 'transfers';
export type Sort = 'name' | 'used' | 'recent' | 'spend';

type Matches = (payee: Payee, stats?: PayeeStats) => boolean;
const isRegular: Matches = (payee) => !payee.transferAccountId;

const FILTER_MATCHES: Record<Exclude<Filter, 'duplicates'>, Matches> = {
  all: isRegular,
  rules: (payee, stats) => isRegular(payee) && (stats?.ruleCount ?? 0) > 0,
  norules: (payee, stats) => isRegular(payee) && !(stats?.ruleCount ?? 0),
  unused: (payee, stats) => isRegular(payee) && !(stats?.transactionCount ?? 0),
  transfers: (payee) => !isRegular(payee)
};

/** Ties, and the name sort itself, fall back to the name. */
const SORT_ORDER: Record<Sort, (a?: PayeeStats, b?: PayeeStats) => number> = {
  name: () => 0,
  used: (a, b) => (b?.transactionCount ?? 0) - (a?.transactionCount ?? 0),
  recent: (a, b) => (b?.lastUsed ?? '').localeCompare(a?.lastUsed ?? ''),
  spend: (a, b) => (b?.totalOutflow ?? 0) - (a?.totalOutflow ?? 0)
};

/** The budget's payees with their rules, and the rows left after the filter, search and sort. */
export function usePayeeList(filter: Filter, sort: Sort, query: string) {
  const isOrdinary = useIsOrdinaryPayee();
  const { allPayees, statsById, rules, loading } = useAppSelector((state) => state.payees);

  const payees = useMemo(() => allPayees.filter((payee) => payee.id && !payee.deleted), [allPayees]);
  const rulesByPayee = useMemo(() => {
    const grouped: Record<string, PayeeRule[]> = {};
    for (const rule of rules) (grouped[rule.payeeId] ??= []).push(rule);
    for (const list of Object.values(grouped)) list.sort((a, b) => a.matchString.localeCompare(b.matchString));
    return grouped;
  }, [rules]);
  const duplicateGroups = useMemo(
    () => findDuplicateGroups(payees.filter(isOrdinary), statsById),
    [payees, statsById, isOrdinary]
  );

  const counts = useMemo(() => {
    const count = (matches: Matches) => payees.filter((payee) => matches(payee, statsById[payee.id as string])).length;
    return {
      all: count(FILTER_MATCHES.all),
      rules: count(FILTER_MATCHES.rules),
      norules: count(FILTER_MATCHES.norules),
      unused: count(FILTER_MATCHES.unused),
      duplicates: duplicateGroups.reduce((sum, group) => sum + group.payees.length, 0),
      transfers: count(FILTER_MATCHES.transfers)
    } satisfies Record<Filter, number>;
  }, [payees, statsById, duplicateGroups]);

  const rows = useMemo(() => {
    const q = query.trim().toLowerCase();
    const stats = (payee: Payee) => statsById[payee.id as string];
    const matchesFilter = FILTER_MATCHES[filter === 'duplicates' ? 'all' : filter];
    const matchesQuery = (payee: Payee) =>
      !q ||
      payee.name.toLowerCase().includes(q) ||
      (rulesByPayee[payee.id as string] ?? []).some((rule) => rule.matchString.toLowerCase().includes(q));
    return payees
      .filter((payee) => matchesFilter(payee, stats(payee)) && matchesQuery(payee))
      .sort((a, b) => SORT_ORDER[sort](stats(a), stats(b)) || a.name.localeCompare(b.name));
  }, [payees, statsById, rulesByPayee, query, filter, sort]);

  return { payees, rows, rules, rulesByPayee, statsById, duplicateGroups, counts, loading };
}
