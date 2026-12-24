import { useEffect } from 'react';

/** Names the browser tab while a public page is open. */
export function usePageTitle(title?: string) {
  useEffect(() => {
    document.title = title ? `${title} · Pennywise` : 'Pennywise';
    return () => {
      document.title = 'Pennywise';
    };
  }, [title]);
}
