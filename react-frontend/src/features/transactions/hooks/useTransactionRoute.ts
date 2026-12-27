import { useEffect, useRef } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { useAppSelector } from '@/app/hooks';
import { apiClient, errorMessage, toast } from '@/utils';
import type { PaginationResponse } from '@/utils/common.constants';
import type { Transaction } from '../types/transaction.types';
import type { OpenTransaction } from './useOpenTransaction';

/**
 * Keeps the open transaction and /transactions/:id the same. Each side remembers
 * the last value it saw, so a change made by the other side (opening from a link,
 * or the URL following a click) isn't acted on twice.
 */
export function useTransactionRoute(syncUrl: boolean, open: OpenTransaction) {
  const { txn: openTxn, isDetailOpen, isAddingNew, showDetails, hideDetails } = open;
  const { id: routeId } = useParams();
  const navigate = useNavigate();
  const allAccounts = useAppSelector((state) => state.accounts.allAccounts);
  const accountsRef = useRef(allAccounts);
  accountsRef.current = allAccounts;
  const routeTxnId = syncUrl ? routeId : undefined;
  const openTxnId = isDetailOpen && !isAddingNew ? (openTxn?.id ?? undefined) : undefined;
  const seenRoute = useRef<string | undefined>(undefined);
  const seenOpen = useRef<string | undefined>(undefined);
  const loadingRoute = useRef<string | undefined>(undefined);

  // URL → panel: a link (or Back/Forward) names a transaction to open.
  useEffect(() => {
    if (!syncUrl || routeTxnId === seenRoute.current) return;
    seenRoute.current = routeTxnId;
    if (!routeTxnId) {
      loadingRoute.current = undefined;
      if (openTxnId) {
        seenOpen.current = undefined;
        hideDetails();
      }
      return;
    }
    if (routeTxnId === openTxnId) return;

    // An old link to an account's transactions: that list lives in Accounts now.
    const toAccount = () => {
      if (!accountsRef.current.some((a) => a.id === routeTxnId)) return false;
      navigate(`/accounts?account=${routeTxnId}`, { replace: true });
      return true;
    };
    if (toAccount()) return;

    loadingRoute.current = routeTxnId;
    apiClient
      .get<PaginationResponse<Transaction[]>>(`transactions/normalized?id=${encodeURIComponent(routeTxnId)}&limit=1`)
      .then((res) => {
        if (loadingRoute.current !== routeTxnId) return; // the URL moved on
        const txn = res.data?.[0];
        if (!txn) {
          if (toAccount()) return;
          toast.error("Couldn't find that transaction", { description: 'It may have been deleted.' });
          navigate('/transactions', { replace: true });
          return;
        }
        loadingRoute.current = undefined;
        seenOpen.current = txn.id;
        showDetails(txn);
      })
      .catch((err) => {
        if (loadingRoute.current !== routeTxnId) return;
        toast.error("Couldn't open that transaction", { description: errorMessage(err, 'Try again.') });
      });
  }, [syncUrl, routeTxnId, openTxnId, navigate, showDetails, hideDetails]);

  // Panel → URL: opening, switching and closing details update the address.
  useEffect(() => {
    if (!syncUrl || openTxnId === seenOpen.current) return;
    seenOpen.current = openTxnId;
    if (openTxnId && openTxnId !== routeTxnId) {
      seenRoute.current = openTxnId;
      // switching between transactions replaces, so Back leaves the page
      navigate(`/transactions/${openTxnId}`, { replace: Boolean(routeTxnId) });
    } else if (!openTxnId && seenRoute.current && loadingRoute.current !== seenRoute.current) {
      // BrowserRouter can still be committing the detail navigation when a
      // quick save closes the panel. Clear the requested route even when
      // useParams still reports the list, or reload will reopen the editor.
      seenRoute.current = undefined;
      navigate('/transactions');
    }
  }, [syncUrl, openTxnId, routeTxnId, navigate]);
}
