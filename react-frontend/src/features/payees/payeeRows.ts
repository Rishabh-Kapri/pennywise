import { compareNames } from '@/utils/compareNames';
import type { DuplicateGroup } from './payeeUtils';
import type { Payee, PayeeRule, PayeeStats } from './types/payee.types';

export type PayeeFilter = 'all' | 'rules' | 'norules' | 'unused' | 'duplicates' | 'transfers';
export type PayeeSort = 'name' | 'used' | 'recent' | 'spend';

type StatsById = Record<string, PayeeStats>;
type RulesByPayee = Record<string, PayeeRule[]>;

export interface PayeeListRow {
  payee: Payee;
  /** a rule string that matched the search when the name didn't */
  ruleHit?: string;
}

function matchSearch(payee: Payee, rules: PayeeRule[], query: string): PayeeListRow | null {
  if (!query) return { payee };
  if (payee.name.toLowerCase().includes(query)) return { payee };
  const hit = rules.find(
    (rule) => rule.matchString.toLowerCase().includes(query) || rule.categoryName?.toLowerCase().includes(query),
  );
  return hit ? { payee, ruleHit: hit.matchString } : null;
}

/** How many payees each filter would show. */
export function countByFilter(payees: Payee[], statsById: StatsById, duplicateGroups: DuplicateGroup[]) {
  const regular = payees.filter((payee) => !payee.transferAccountId);
  return {
    all: regular.length,
    rules: regular.filter((payee) => (statsById[payee.id!]?.ruleCount ?? 0) > 0).length,
    norules: regular.filter((payee) => !(statsById[payee.id!]?.ruleCount ?? 0)).length,
    unused: regular.filter((payee) => !(statsById[payee.id!]?.transactionCount ?? 0)).length,
    duplicates: duplicateGroups.reduce((sum, group) => sum + group.payees.length, 0),
    transfers: payees.length - regular.length,
  } satisfies Record<PayeeFilter, number>;
}

/** The payees under a filter that the search finds, sorted. */
export function payeeRows(
  payees: Payee[],
  statsById: StatsById,
  rulesByPayee: RulesByPayee,
  filter: PayeeFilter,
  sort: PayeeSort,
  query: string,
) {
  const stat = (payee: Payee) => statsById[payee.id!];
  const keep = (payee: Payee) => {
    switch (filter) {
      case 'transfers':
        return Boolean(payee.transferAccountId);
      case 'rules':
        return !payee.transferAccountId && (stat(payee)?.ruleCount ?? 0) > 0;
      case 'norules':
        return !payee.transferAccountId && !(stat(payee)?.ruleCount ?? 0);
      case 'unused':
        return !payee.transferAccountId && !(stat(payee)?.transactionCount ?? 0);
      default:
        return !payee.transferAccountId;
    }
  };
  const compare = (a: Payee, b: Payee) => {
    const sa = stat(a);
    const sb = stat(b);
    switch (sort) {
      case 'used':
        return (sb?.transactionCount ?? 0) - (sa?.transactionCount ?? 0) || a.name.localeCompare(b.name);
      case 'recent':
        return (sb?.lastUsed ?? '').localeCompare(sa?.lastUsed ?? '') || a.name.localeCompare(b.name);
      case 'spend':
        return (sb?.totalOutflow ?? 0) - (sa?.totalOutflow ?? 0) || a.name.localeCompare(b.name);
      default:
        return compareNames(a.name, b.name);
    }
  };
  return payees
    .filter((payee) => payee.id && keep(payee))
    .sort(compare)
    .map((payee) => matchSearch(payee, rulesByPayee[payee.id!] ?? [], query))
    .filter((row): row is PayeeListRow => row !== null);
}

/** The likely duplicates the search finds, without the groups it empties. */
export function duplicateRows(duplicateGroups: DuplicateGroup[], rulesByPayee: RulesByPayee, query: string) {
  return duplicateGroups
    .map((group) => ({
      ...group,
      rows: group.payees
        .map((payee) => matchSearch(payee, rulesByPayee[payee.id!] ?? [], query))
        .filter((row): row is PayeeListRow => row !== null),
    }))
    .filter((group) => group.rows.length > 0);
}
