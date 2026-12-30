import { useEffect, useMemo } from 'react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { takeStarted } from '@/app/startup';
import { selectInflowCategory } from '@/features/category/store/categorySlice';
import { compareNames } from '@/utils/compareNames';
import { findDuplicateGroups } from '../payeeUtils';
import { refreshPayeeData } from '../store/payeeSlice';
import { useIsOrdinaryPayee } from './useIsOrdinaryPayee';
import type { PayeeRule } from '../types/payee.types';

/** Loads the budget's payees with their rules and usage, and the lookups the page builds from them. */
export function usePayeeData() {
  const dispatch = useAppDispatch();
  const isOrdinary = useIsOrdinaryPayee();
  const { allPayees, loading, error, statsById, rules, rulesLoading } = useAppSelector((state) => state.payees);
  const categoryGroups = useAppSelector((state) => state.categories.allCategoryGroups);
  const inflowCategory = useAppSelector(selectInflowCategory);

  useEffect(() => {
    if (!takeStarted('payees')) dispatch(refreshPayeeData());
  }, [dispatch]);

  const categoryNameById = useMemo(() => {
    const names: Record<string, string> = {};
    for (const group of categoryGroups) {
      for (const category of group.categories ?? []) if (category.id) names[category.id] = category.name;
    }
    if (inflowCategory?.id) names[inflowCategory.id] = inflowCategory.name;
    return names;
  }, [categoryGroups, inflowCategory]);

  const rulesByPayee = useMemo(() => {
    const grouped: Record<string, PayeeRule[]> = {};
    for (const rule of rules) (grouped[rule.payeeId] ??= []).push(rule);
    for (const list of Object.values(grouped)) list.sort((a, b) => compareNames(a.matchString, b.matchString));
    return grouped;
  }, [rules]);

  const duplicateGroups = useMemo(
    () => findDuplicateGroups(allPayees.filter(isOrdinary), statsById),
    [allPayees, statsById, isOrdinary],
  );

  return {
    allPayees,
    loading,
    error,
    statsById,
    rules,
    rulesLoading,
    categoryNameById,
    rulesByPayee,
    duplicateGroups,
  };
}
