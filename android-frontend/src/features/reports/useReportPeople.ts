import { useFocusEffect } from '@react-navigation/native';
import { useCallback, useState } from 'react';
import { apiClient } from '../../utils/api';

type Person = { id: string; name: string };

export function useReportPeople(budgetId?: string) {
  const [list, setList] = useState<{ budget: string; people: Person[] }>();
  const [failed, setFailed] = useState(false);
  const [revision, setRevision] = useState(0);
  useFocusEffect(useCallback(() => {
    if (!budgetId) return;
    let active = true;
    setFailed(false);
    apiClient.get<{ people: Person[] }>('household').then(
      ({ people }) => { if (active) setList({ budget: budgetId, people }); },
      () => { if (active) setFailed(true); },
    );
    return () => { active = false; };
  }, [budgetId, revision]));
  const people = list && list.budget === budgetId ? list.people : [];
  return {
    options: [
      { value: '', label: 'Household' },
      ...people.map((p) => ({ value: p.id, label: p.name })),
      { value: 'joint', label: 'Joint' },
      { value: 'unknown', label: 'Unknown' },
    ],
    failed,
    retry: () => setRevision((n) => n + 1),
  };
}
