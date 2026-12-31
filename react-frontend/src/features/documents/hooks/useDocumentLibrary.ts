import { useCallback, useEffect, useRef, useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { READING_LOST_MS } from '@/features/transactions/receipt';
import { useReloadOn } from '@/hooks/useReloadOn';
import { apiClient, errorMessage } from '@/utils';
import { pendingPayments, shownPayments, withPaymentReading, withReadings, type ReadWith } from '../reading';
import { openDocument, useImagePreviews } from './useImagePreviews';
import type {
  DocumentFilters,
  DocumentLibraryResponse,
  DocumentListItem,
} from '../types/document.types';

const PAGE_SIZE = 40;
/** How long a burst of updates waits before one look. */
const FOLLOW_MS = 500;

interface UseDocumentLibraryResult {
  documents: DocumentListItem[];
  /** object URLs for image documents, keyed by document id */
  thumbnails: Record<string, string>;
  total: number;
  hasMore: boolean;
  isLoading: boolean;
  isLoadingMore: boolean;
  error: string | null;
  loadMore: () => void;
  refresh: () => void;
  remove: (documentId: string) => Promise<void>;
  open: (doc: DocumentListItem) => Promise<void>;
  /** reads the receipt, again if it was before, with the usual model unless one is picked */
  read: (doc: DocumentListItem, pick?: ReadWith) => Promise<void>;
  /** how many payments are being read */
  pending: number;
}

function buildQuery(filters: DocumentFilters, offset: number): string {
  const params = new URLSearchParams();
  if (filters.search.trim()) params.set('search', filters.search.trim());
  if (filters.kind) params.set('type', filters.kind);
  if (filters.startDate) params.set('startDate', filters.startDate);
  if (filters.endDate) params.set('endDate', filters.endDate);
  params.set('limit', String(PAGE_SIZE));
  params.set('offset', String(offset));
  return params.toString();
}

/** Loads the budget-wide receipt library, one page at a time. */
export function useDocumentLibrary(filters: DocumentFilters): UseDocumentLibraryResult {
  const [documents, setDocuments] = useState<DocumentListItem[]>([]);
  const [total, setTotal] = useState(0);
  const [hasMore, setHasMore] = useState(false);
  const [isLoading, setIsLoading] = useState(true);
  const [isLoadingMore, setIsLoadingMore] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const { previews: thumbnails, load, forget, clear } = useImagePreviews();
  // Guards against a slow first page landing after a newer filter's response
  // and overwriting it with stale rows.
  const requestIdRef = useRef(0);
  const [reloadToken, setReloadToken] = useState(0);

  const fetchPage = useCallback(
    async (offset: number) => {
      const requestId = ++requestIdRef.current;
      if (offset === 0) {
        setIsLoading(true);
      } else {
        setIsLoadingMore(true);
      }
      setError(null);

      try {
        const res = await apiClient.get<DocumentLibraryResponse>(
          `documents?${buildQuery(filters, offset)}`,
        );
        if (requestId !== requestIdRef.current) return;

        const page = res?.data ?? [];
        setDocuments((prev) => (offset === 0 ? page : [...prev, ...page]));
        setTotal(res?.total ?? 0);
        setHasMore(Boolean(res?.hasMore));
        void load(page, () => requestId === requestIdRef.current);
      } catch (err: unknown) {
        if (requestId !== requestIdRef.current) return;
        setError(err instanceof Error ? err.message : 'Failed to load documents');
      } finally {
        if (requestId === requestIdRef.current) {
          setIsLoading(false);
          setIsLoadingMore(false);
        }
      }
    },
    [filters, load],
  );

  // fetchPage changes identity when the filters do, so this doubles as the
  // "filters changed, start over" effect; reloadToken forces the same reset
  // when the filters are unchanged but the caller asked for a refresh.
  useEffect(() => {
    clear();
    void fetchPage(0);
  }, [fetchPage, reloadToken, clear]);

  const loadMore = useCallback(() => {
    if (isLoading || isLoadingMore || !hasMore) return;
    void fetchPage(documents.length);
  }, [isLoading, isLoadingMore, hasMore, documents.length, fetchPage]);

  const refresh = useCallback(() => setReloadToken((token) => token + 1), []);

  const remove = useCallback(async (documentId: string) => {
    setError(null);
    try {
      await apiClient.delete(`documents/${documentId}`);
      setDocuments((docs) => docs.filter((doc) => doc.id !== documentId));
      setTotal((count) => Math.max(0, count - 1));
      forget(documentId);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Failed to delete document');
    }
  }, [forget]);

  // Follow readings without reloading the list, so nothing jumps.
  const shown = useRef(documents);
  shown.current = documents;
  const look = useRef(0);
  const follow = useCallback(async () => {
    const id = ++look.current;
    const payments = shownPayments(shown.current);
    if (payments.length === 0) return;
    try {
      const res = await apiClient.get<DocumentLibraryResponse>(`documents?transactions=${payments.join()}&limit=100`);
      if (id === look.current) setDocuments((docs) => withReadings(docs, res?.data ?? []));
    } catch {
      // the next update looks again
    }
  }, []);
  useReloadOn(useAppSelector((state) => state.jobs.receiptVersion), follow, FOLLOW_MS);
  const pending = pendingPayments(documents);
  const pendingKey = pending.join();
  useEffect(() => {
    if (!pendingKey) return;
    const timer = window.setTimeout(() => void follow(), READING_LOST_MS);
    return () => window.clearTimeout(timer);
  }, [pendingKey, follow]);

  const read = useCallback(async ({ transactionId }: DocumentListItem, pick?: ReadWith) => {
    look.current++; // a look already on its way doesn't know about this
    setDocuments((docs) => withPaymentReading(docs, transactionId, { status: 'queued' }));
    try {
      await apiClient.post(`transactions/${transactionId}/receipt`, pick ?? {});
      void follow();
    } catch (err) {
      const error = errorMessage(err, "The receipt couldn't be read. Try again.");
      setDocuments((docs) => withPaymentReading(docs, transactionId, { status: 'failed', error }));
    }
  }, [follow]);

  const open = useCallback(async (doc: DocumentListItem) => {
    try {
      await openDocument(doc);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Failed to open document');
    }
  }, []);

  return {
    documents,
    thumbnails,
    total,
    hasMore,
    isLoading,
    isLoadingMore,
    error,
    loadMore,
    refresh,
    remove,
    open,
    read,
    pending: pending.length,
  };
}
