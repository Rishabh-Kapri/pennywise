import { useCallback } from 'react';
import { useSearchParams } from 'react-router-dom';

export type PayeesView = 'payees' | 'rules';

/** The view and the open payee live in the URL so back/forward and links work. */
export function usePayeeRoute() {
  const [searchParams, setSearchParams] = useSearchParams();
  const setParams = useCallback(
    (next: { view?: PayeesView; payee?: string | null }) => {
      setSearchParams(
        (prev) => {
          const params = new URLSearchParams(prev);
          if (next.view) {
            if (next.view === 'rules') params.set('view', 'rules');
            else params.delete('view');
          }
          if (next.payee !== undefined) {
            if (next.payee) params.set('payee', next.payee);
            else params.delete('payee');
          }
          return params;
        },
        { replace: next.view === undefined },
      );
    },
    [setSearchParams],
  );

  const view: PayeesView = searchParams.get('view') === 'rules' ? 'rules' : 'payees';
  return { view, selectedId: searchParams.get('payee') ?? '', setParams };
}
