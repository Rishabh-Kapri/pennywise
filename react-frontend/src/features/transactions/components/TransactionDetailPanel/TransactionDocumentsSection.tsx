import { useRef } from 'react';
import { FilePdfIcon, PaperclipIcon, PlusIcon, TrashIcon } from '@phosphor-icons/react';
import { useTransactionDocuments } from '@/features/documents/hooks/useTransactionDocuments';
import type { DocumentFile } from '@/features/documents/types/document.types';
import type { Transaction } from '../../types/transaction.types';
import { Button } from '@/components/common';
import parts from './PanelParts.module.css';
import styles from './TransactionDocumentsSection.module.css';
import { formatFileSize } from '@/utils/format';
import { ReceiptSplit } from './ReceiptSplit';

function DocumentTile({
  doc,
  previewUrl,
  onOpen,
  onRemove,
}: {
  doc: DocumentFile;
  previewUrl?: string;
  onOpen: () => void;
  onRemove: () => void;
}) {
  return (
    <div className={styles.tile}>
      <button type="button" className={styles.preview} onClick={onOpen} title={doc.fileName}>
        {previewUrl ? (
          <img src={previewUrl} alt={doc.fileName} className={styles.thumb} />
        ) : (
          <span className={styles.icon}>
            {doc.mimeType === 'application/pdf' ? <FilePdfIcon size={28} /> : <PaperclipIcon size={28} />}
          </span>
        )}
      </button>
      <div className={styles.meta}>
        <span className={styles.name} title={doc.fileName}>
          {doc.fileName}
        </span>
        <span className={styles.size}>{formatFileSize(doc.sizeBytes)}</span>
      </div>
      <button
        type="button"
        className={styles.deleteBtn}
        onClick={onRemove}
        aria-label={`Delete ${doc.fileName}`}>
        <TrashIcon size={14} />
      </button>
    </div>
  );
}

export function TransactionDocumentsSection({
  txn,
  onChange,
}: {
  txn: Transaction;
  onChange: (changes: Partial<Transaction>) => void;
}) {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const pdfInputRef = useRef<HTMLInputElement | null>(null);
  const {
    documents,
    previewUrls,
    isLoading,
    isUploading,
    uploadProgress,
    error,
    upload,
    uploadAsPdf,
    remove,
    openDocument,
  } = useTransactionDocuments(txn.id || undefined);

  if (!txn.id) return null;
  const attached = documents.filter((doc) => !doc.fromBill);
  const receipts = documents.filter((doc) => !doc.fromBill || doc.emailedReceipt);

  const handleFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(event.target.files ?? []);
    if (files.length > 0) void upload(files);
    event.target.value = '';
  };

  const handlePdfFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    const files = Array.from(event.target.files ?? []);
    if (files.length > 0) void uploadAsPdf(files);
    event.target.value = '';
  };

  return (
    <section className={parts.section}>
      <span className={parts.sectionTitle}>Receipts &amp; documents</span>

      <div className={styles.grid}>
        {documents.map((doc) => (
          <DocumentTile
            key={doc.id}
            doc={doc}
            previewUrl={previewUrls[doc.id]}
            onOpen={() => void openDocument(doc)}
            onRemove={() => void remove(doc.id)}
          />
        ))}

        <button
          type="button"
          className={styles.addBtn}
          onClick={() => inputRef.current?.click()}
          disabled={isUploading}>
          <PlusIcon size={18} />
          <span>
            {isUploading
              ? uploadProgress
                ? `${uploadProgress.done}/${uploadProgress.total}`
                : 'Uploading…'
              : 'Add'}
          </span>
        </button>
      </div>

      <div className={styles.actions}>
        <Button
          variant="secondary"
          size="sm"
          onClick={() => pdfInputRef.current?.click()}
          disabled={isUploading}
          title="Combine several page images into a single PDF">
          <FilePdfIcon size={14} />
          Combine images to PDF
        </Button>
      </div>

      {/* a new or deleted document changes what was read, so it starts over */}
      {receipts.length > 0 && (
        <ReceiptSplit key={receipts.map((doc) => doc.id).join()} txn={txn} canRead={attached.length > 0} onChange={onChange} />
      )}

      {isLoading && documents.length === 0 && <span className={parts.emptyValue}>Loading documents…</span>}
      {error && <span className={parts.errorText}>{error}</span>}

      <input
        ref={pdfInputRef}
        type="file"
        multiple
        accept="image/jpeg,image/png"
        className={styles.hiddenInput}
        onChange={handlePdfFileChange}
      />

      <input
        ref={inputRef}
        type="file"
        multiple
        accept="image/jpeg,image/png,image/webp,image/heic,application/pdf"
        className={styles.hiddenInput}
        onChange={handleFileChange}
      />
    </section>
  );
}
