import { useCallback, useEffect, useRef, useState } from 'react';
import { apiClient } from '@/utils';
import type { DocumentFile } from '../types/document.types';
import { openDocument, useImagePreviews } from './useImagePreviews';

interface UseTransactionDocumentsResult {
  documents: DocumentFile[];
  /** object URLs for image documents, keyed by document id */
  previewUrls: Record<string, string>;
  isLoading: boolean;
  isUploading: boolean;
  /** set while a multi-file batch is in flight */
  uploadProgress: { done: number; total: number } | null;
  error: string | null;
  upload: (files: File[]) => Promise<void>;
  /** merges page images server-side into one PDF document */
  uploadAsPdf: (files: File[]) => Promise<void>;
  remove: (documentId: string) => Promise<void>;
  openDocument: (doc: DocumentFile) => Promise<void>;
}

/** Loads and manages the receipts/documents of a transaction. */
export function useTransactionDocuments(transactionId: string | undefined): UseTransactionDocumentsResult {
  const [documents, setDocuments] = useState<DocumentFile[]>([]);
  const [isLoading, setIsLoading] = useState(false);
  const [isUploading, setIsUploading] = useState(false);
  const [uploadProgress, setUploadProgress] = useState<{ done: number; total: number } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const { previews: previewUrls, load: loadPreviews, forget, clear } = useImagePreviews();

  const active = useRef<string | undefined>(undefined);

  useEffect(() => {
    active.current = transactionId;
    let cancelled = false;
    const current = () => !cancelled;
    clear();
    setDocuments([]);
    if (!transactionId) return;
    setIsLoading(true);
    setError(null);
    apiClient.get<DocumentFile[]>(`transactions/${transactionId}/documents`)
      .then((docs) => {
        if (cancelled) return;
        const owned = (docs ?? []).filter((doc) => doc.transactionId === transactionId);
        setDocuments(owned);
        void loadPreviews(owned, current);
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(err instanceof Error ? err.message : 'Failed to load documents');
      })
      .finally(() => {
        if (!cancelled) setIsLoading(false);
      });
    return () => {
      cancelled = true;
      active.current = undefined;
    };
  }, [transactionId, loadPreviews, clear]);

  /**
   * Uploads one file per request (the API takes a single `file` part), so a
   * partial failure still keeps the pages that made it through.
   */
  const upload = useCallback(
    async (files: File[]) => {
      if (!transactionId || files.length === 0) return;
      setIsUploading(true);
      setError(null);
      setUploadProgress({ done: 0, total: files.length });
      const failed: string[] = [];

      for (const [index, file] of files.entries()) {
        if (active.current !== transactionId) return;
        try {
          const form = new FormData();
          form.append('file', file);
          const doc: DocumentFile = await apiClient.postForm<DocumentFile>(`transactions/${transactionId}/documents`, form);
          if (active.current !== transactionId) return;
          if (doc.transactionId !== transactionId) throw new Error('Unexpected receipt transaction');
          setDocuments((docs) => [...docs, doc]);
          void loadPreviews([doc], () => active.current === transactionId);
        } catch (err: unknown) {
          failed.push(file.name);
          console.error('Failed to upload', file.name, err);
        }
        setUploadProgress({ done: index + 1, total: files.length });
      }

      if (failed.length > 0) {
        setError(
          failed.length === files.length
            ? 'Failed to upload document'
            : `Uploaded ${files.length - failed.length} of ${files.length}; ${failed.length} failed`,
        );
      }
      setUploadProgress(null);
      setIsUploading(false);
    },
    [transactionId, loadPreviews],
  );

  const uploadAsPdf = useCallback(
    async (files: File[]) => {
      if (!transactionId || files.length === 0) return;
      setIsUploading(true);
      setError(null);
      try {
        const form = new FormData();
        // order matters — parts become pages in the order appended
        for (const file of files) form.append('pages', file);
        const doc: DocumentFile = await apiClient.postForm<DocumentFile>(
          `transactions/${transactionId}/documents/scan`,
          form,
        );
        if (active.current !== transactionId) return;
        if (doc.transactionId !== transactionId) throw new Error('Unexpected receipt transaction');
        setDocuments((docs) => [...docs, doc]);
      } catch (err: unknown) {
        setError(err instanceof Error ? err.message : 'Failed to build PDF');
      } finally {
        setIsUploading(false);
      }
    },
    [transactionId],
  );

  const remove = useCallback(async (documentId: string) => {
    if (!transactionId || active.current !== transactionId ||
      !documents.some((doc) => doc.id === documentId && doc.transactionId === transactionId)) return;
    setError(null);
    try {
      await apiClient.delete(`documents/${documentId}`);
      setDocuments((docs) => docs.filter((doc) => doc.id !== documentId));
      forget(documentId);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Failed to delete document');
    }
  }, [forget, documents, transactionId]);

  const open = useCallback(async (doc: DocumentFile) => {
    if (!transactionId || active.current !== transactionId || doc.transactionId !== transactionId) return;
    try {
      await openDocument(doc);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : 'Failed to open document');
    }
  }, [transactionId]);

  return {
    documents,
    previewUrls,
    isLoading,
    isUploading,
    uploadProgress,
    error,
    upload,
    uploadAsPdf,
    remove,
    openDocument: open,
  };
}
