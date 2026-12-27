import { useCallback, useEffect, useState } from 'react';
import { apiClient } from '../../../utils/api';
import { confirmDestructive } from '../../../utils/confirm';
import { errorText } from '../../../utils/errors';
import { ensureDocumentCached } from '../../documents/documentFile';
import { scanPages, type PickedFile } from '../../documents/pickFiles';
import type { TransactionDocument } from '../types';

/**
 * A transaction's documents: listing, uploading, scanning and deleting. Image
 * previews are downloaded with auth headers into the cache directory (plain
 * <Image src> can't send Authorization).
 */
export function useTransactionDocuments(transactionId: string) {
  const [documents, setDocuments] = useState<TransactionDocument[]>([]);
  const [thumbs, setThumbs] = useState<Record<string, string>>({});
  const [isBusy, setIsBusy] = useState(false);
  const [progress, setProgress] = useState<{ done: number; total: number } | null>(null);
  const [error, setError] = useState<string | null>(null);

  const loadThumb = useCallback(async (doc: TransactionDocument) => {
    if (!doc.mimeType.startsWith('image/')) return;
    try {
      const target = await ensureDocumentCached(doc);
      setThumbs((prev) => ({ ...prev, [doc.id]: target }));
    } catch {
      // preview failures are non-fatal
    }
  }, []);

  const refresh = useCallback(async () => {
    try {
      setError(null);
      const docs = await apiClient.get<TransactionDocument[]>(`transactions/${transactionId}/documents`);
      setDocuments(docs ?? []);
      for (const doc of docs ?? []) void loadThumb(doc);
    } catch (err) {
      setError(errorText(err, 'Failed to load documents'));
    }
  }, [transactionId, loadThumb]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  /**
   * Uploads a batch one file at a time — the API takes a single `file` part per
   * request, which keeps the per-file size cap and mime sniffing meaningful.
   * A failure part-way keeps the already-uploaded pages.
   */
  const uploadMany = async (files: PickedFile[]) => {
    if (files.length === 0) return;
    setIsBusy(true);
    setError(null);
    setProgress({ done: 0, total: files.length });
    const failures: string[] = [];

    for (const [index, file] of files.entries()) {
      try {
        const form = new FormData();
        // React Native FormData file part
        form.append('file', { uri: file.uri, name: file.name, type: file.type } as unknown as Blob);
        const doc = await apiClient.postForm<TransactionDocument>(`transactions/${transactionId}/documents`, form);
        setDocuments((docs) => [...docs, doc]);
        void loadThumb(doc);
      } catch (err) {
        failures.push(file.name);
        console.log('[receipts] upload failed', file.name, err);
      }
      setProgress({ done: index + 1, total: files.length });
    }

    if (failures.length > 0) {
      setError(
        failures.length === files.length
          ? 'Failed to upload'
          : `Uploaded ${files.length - failures.length} of ${files.length}; ${failures.length} failed`
      );
    }
    setProgress(null);
    setIsBusy(false);
  };

  /**
   * Document scan: ML Kit's scanner handles edge detection, perspective
   * correction, the cleaned-up "scanned" look and page reordering, then the
   * server merges the pages into a single PDF.
   */
  const scan = async () => {
    let pages: string[];
    try {
      pages = await scanPages();
    } catch (err) {
      setError('Scanning is unavailable on this build');
      console.log('[receipts] scanner unavailable', err);
      return;
    }
    if (pages.length === 0) return;

    setIsBusy(true);
    setError(null);
    setProgress(null);
    try {
      const form = new FormData();
      pages.forEach((uri, index) => {
        form.append('pages', {
          uri,
          name: `page-${index + 1}.jpg`,
          type: 'image/jpeg'
        } as unknown as Blob);
      });
      const doc = await apiClient.postForm<TransactionDocument>(
        `transactions/${transactionId}/documents/scan`,
        form
      );
      setDocuments((docs) => [...docs, doc]);
    } catch (err) {
      setError(errorText(err, 'Failed to upload scan'));
    } finally {
      setIsBusy(false);
    }
  };

  const remove = (doc: TransactionDocument) => {
    confirmDestructive('Delete document', `Delete ${doc.fileName}?`, 'Delete', () => {
      void (async () => {
        try {
          await apiClient.delete(`documents/${doc.id}`);
          setDocuments((docs) => docs.filter((item) => item.id !== doc.id));
        } catch (err) {
          setError(errorText(err, 'Failed to delete'));
        }
      })();
    });
  };

  return { documents, thumbs, isBusy, progress, error, uploadMany, scan, remove };
}
