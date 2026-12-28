import { useCallback, useEffect, useRef, useState } from 'react';
import { useLocation, useNavigate } from 'react-router-dom';
import { useSidePanel } from '@/components/layout/slots';
import type { TransactionsLocationState } from '../types/filter.types';
import type { Transaction } from '../types/transaction.types';
import { createEmptyTransaction } from '../utils/transactionDraft';

export type OpenTransaction = ReturnType<typeof useOpenTransaction>;

/** The transaction being viewed, edited in its row, or added, with its unsaved changes. */
export function useOpenTransaction(accountId: string, budgetId: string) {
  const { setSidePanelContent } = useSidePanel();
  const location = useLocation();
  const navigate = useNavigate();
  const [txn, setTxn] = useState<Transaction | null>(null);
  const [inlineEditingId, setInlineEditingId] = useState<string | null>(null);
  const [isDetailOpen, setIsDetailOpen] = useState(false);
  const [isAddingNew, setIsAddingNew] = useState(false);
  // Set while the add form holds an email from Jobs, cleared if it's abandoned.
  const dismissJobIdRef = useRef<string | null>(null);

  const reset = useCallback(() => {
    dismissJobIdRef.current = null;
    setTxn(null);
    setInlineEditingId(null);
    setIsDetailOpen(false);
    setIsAddingNew(false);
    setSidePanelContent(null);
  }, [setSidePanelContent]);

  useEffect(() => {
    const handleEscape = (e: KeyboardEvent) => {
      if (e.key === 'Escape') reset();
    };
    reset();
    document.addEventListener('keydown', handleEscape);
    return () => {
      document.removeEventListener('keydown', handleEscape);
      setSidePanelContent(null);
    };
  }, [accountId, budgetId, reset, setSidePanelContent]);

  // Runs after the reset above, so the form it opens stays open.
  useEffect(() => {
    const state = location.state as TransactionsLocationState | null;
    if (!state?.prefill) return;
    setTxn({ ...createEmptyTransaction({ budgetId, accountId, balance: 0 }), ...state.prefill });
    setIsDetailOpen(true);
    setIsAddingNew(true);
    dismissJobIdRef.current = state.dismissJobId ?? null;
    // Otherwise a reload or the back button would open the form again.
    navigate(location.pathname, { replace: true, state: null });
  }, [location.pathname, location.state, navigate, accountId, budgetId]);

  /** Opens the details of a listed transaction, unless one is being added. */
  const select = useCallback(
    (next: Transaction) => {
      if (isAddingNew) return;
      setInlineEditingId(null);
      setIsDetailOpen(true);
      setTxn(next);
    },
    [isAddingNew],
  );

  const editInline = useCallback(
    (next: Transaction | null) => {
      if (isAddingNew) return;
      setInlineEditingId(next?.id ?? null);
      setIsDetailOpen(false);
      setTxn(next);
    },
    [isAddingNew],
  );

  const startAdding = useCallback(
    (balance: number) => {
      dismissJobIdRef.current = null;
      setTxn(createEmptyTransaction({ budgetId, accountId, balance }));
      setIsDetailOpen(true);
      setIsAddingNew(true);
    },
    [budgetId, accountId],
  );

  /** Opens the transaction the URL names, in place of anything else. */
  const showDetails = useCallback((next: Transaction) => {
    setInlineEditingId(null);
    setIsAddingNew(false);
    setTxn(next);
    setIsDetailOpen(true);
  }, []);

  const hideDetails = useCallback(() => {
    setTxn(null);
    setIsDetailOpen(false);
  }, []);

  const change = useCallback((changes: Partial<Transaction>) => {
    setTxn((current) => current && { ...current, ...changes });
  }, []);

  /**
   * Moves the draft past a version its own panel just saved, keeping unsaved
   * edits. A bigger step means someone else changed it, so it stays a conflict.
   */
  const payerSaved = useCallback((id: string, version: number) => {
    setTxn((current) =>
      current?.id === id && current.version != null && current.version + 1 === version ? { ...current, version } : current,
    );
  }, []);

  return {
    txn,
    setTxn,
    inlineEditingId,
    isDetailOpen,
    isAddingNew,
    dismissJobIdRef,
    reset,
    select,
    editInline,
    startAdding,
    showDetails,
    hideDetails,
    change,
    payerSaved,
  };
}
