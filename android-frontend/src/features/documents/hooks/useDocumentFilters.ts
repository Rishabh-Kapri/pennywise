import { useEffect, useState } from 'react';
import { EMPTY_DOCUMENT_FILTERS, type DocumentFilters, type DocumentKind } from '../types';

export type PeriodId = 'all' | 'month' | 'quarter' | 'year';

function isoDate(date: Date): string {
  return date.toISOString().slice(0, 10);
}

/**
 * Period chips rather than two date fields: the app has no native date picker,
 * and typing a YYYY-MM-DD into a text input to filter a gallery is worse than
 * the four ranges anyone actually wants on a phone.
 */
function periodRange(period: PeriodId): { startDate: string; endDate: string } {
  const now = new Date();
  switch (period) {
    case 'month':
      return { startDate: isoDate(new Date(now.getFullYear(), now.getMonth(), 1)), endDate: '' };
    case 'quarter':
      return { startDate: isoDate(new Date(now.getFullYear(), now.getMonth() - 2, 1)), endDate: '' };
    case 'year':
      return { startDate: isoDate(new Date(now.getFullYear(), 0, 1)), endDate: '' };
    default:
      return { startDate: '', endDate: '' };
  }
}

/** The search text, kind and period on the documents screen, and the query they make. */
export function useDocumentFilters() {
  const [filters, setFilters] = useState<DocumentFilters>(EMPTY_DOCUMENT_FILTERS);
  const [searchInput, setSearchInput] = useState('');
  const [period, setPeriod] = useState<PeriodId>('all');

  // debounce so typing doesn't fire a request per keystroke
  useEffect(() => {
    const timer = setTimeout(() => {
      setFilters((prev) => (prev.search === searchInput ? prev : { ...prev, search: searchInput }));
    }, 350);
    return () => clearTimeout(timer);
  }, [searchInput]);

  return {
    filters,
    searchInput,
    setSearchInput,
    period,
    hasActiveFilters: Boolean(filters.search || filters.kind || filters.startDate),
    applyKind: (kind: DocumentKind) => setFilters((prev) => ({ ...prev, kind })),
    applyPeriod: (id: PeriodId) => {
      setPeriod(id);
      setFilters((prev) => ({ ...prev, ...periodRange(id) }));
    },
    clear: () => {
      setSearchInput('');
      setPeriod('all');
      setFilters(EMPTY_DOCUMENT_FILTERS);
    }
  };
}
