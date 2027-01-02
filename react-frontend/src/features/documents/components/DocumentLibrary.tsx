import { SettingsEmpty } from '@/features/settings/components/SettingsEmpty';
import { SettingsTitle } from '@/features/settings/components/SettingsTitle';
import { Files } from '@phosphor-icons/react';
import {
  ArrowSquareOutIcon,
  ArrowClockwiseIcon,
  FileIcon,
  FilePdfIcon,
  ImageIcon,
  MagnifyingGlassIcon,
  ReceiptIcon,
  TrashIcon,
  XIcon,
} from '@phosphor-icons/react';
import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { useDocumentLibrary } from '../hooks/useDocumentLibrary';
import {
  EMPTY_DOCUMENT_FILTERS,
  type DocumentFilters,
  type DocumentKind,
  type DocumentListItem,
} from '../types/document.types';
import { Button, Segmented } from '@/components/common';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import type { ReadWith } from '../reading';
import { ReadingDetails } from './ReadingDetails';
import { EmailedReceiptsCard } from './EmailedReceiptsCard';
import { ReceiptAutomationCard } from './ReceiptAutomationCard';
import styles from './DocumentLibrary.module.css';
import { formatFileSize } from '@/utils/format';
import { formatAmount } from '@/utils/format';

const KIND_TABS: { id: DocumentKind; label: string }[] = [
  { id: '', label: 'All' },
  { id: 'image', label: 'Photos' },
  { id: 'pdf', label: 'PDFs' },
];

const VIEWS = [
  { value: 'list', label: 'Details' },
  { value: 'grid', label: 'Grid' },
] as const;
type View = (typeof VIEWS)[number]['value'];
const VIEW_KEY = 'pennywise.documents.view';

function formatDate(date: string): string {
  const parsed = new Date(date);
  if (Number.isNaN(parsed.getTime())) return date;
  return parsed.toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' });
}

function DocumentTile({
  doc,
  thumbnail,
  view,
  canEdit,
  onOpen,
  onDelete,
  onRead,
}: {
  doc: DocumentListItem;
  thumbnail?: string;
  view: View;
  canEdit: boolean;
  onOpen: () => void;
  onDelete: () => void;
  onRead: (pick?: ReadWith) => void;
}) {
  const [isConfirmingDelete, setIsConfirmingDelete] = useState(false);
  const isPdf = doc.mimeType === 'application/pdf';

  return (
    <li className={view === 'list' ? `${styles.tile} ${styles.rowTile}` : styles.tile}>
      <button
        type="button"
        className={styles.preview}
        onClick={onOpen}
        title={`Open ${doc.fileName}`}>
        {thumbnail ? (
          <img src={thumbnail} alt={doc.fileName} className={styles.thumb} loading="lazy" />
        ) : (
          <span className={styles.previewIcon}>
            {isPdf ? <FilePdfIcon size={30} /> : <FileIcon size={30} />}
          </span>
        )}
        <span className={styles.previewHover}>
          <ArrowSquareOutIcon size={18} />
        </span>
      </button>

      <div className={styles.meta}>
        <strong className={styles.payee} title={doc.payeeName ?? doc.fileName}>
          {doc.payeeName ?? doc.fileName}
        </strong>
        <span className={styles.metaLine}>
          {formatDate(doc.transactionDate)} · {formatAmount(Math.abs(doc.transactionAmount))}
        </span>
        <span className={styles.metaFaint} title={doc.fileName}>
          {doc.fileName} · {formatFileSize(doc.sizeBytes)}
        </span>
      </div>

      {view === 'list' && doc.reading && <ReadingDetails reading={doc.reading} canEdit={canEdit && doc.readable !== false} onRead={onRead} />}

      <div className={styles.tileActions}>
        <Link
          to={`/transactions/${doc.transactionId}`}
          className={styles.tileLink}
          title="Go to transaction">
          <ReceiptIcon size={15} />
        </Link>
        {isConfirmingDelete ? (
          <>
            <button
              type="button"
              className={`${styles.iconButton} ${styles.iconButtonDanger}`}
              onClick={() => {
                setIsConfirmingDelete(false);
                onDelete();
              }}
              title="Confirm delete">
              <TrashIcon size={15} weight="fill" />
            </button>
            <button
              type="button"
              className={styles.iconButton}
              onClick={() => setIsConfirmingDelete(false)}
              title="Cancel">
              <XIcon size={15} />
            </button>
          </>
        ) : (
          <button
            type="button"
            className={styles.iconButton}
            onClick={() => setIsConfirmingDelete(true)}
            title="Delete document">
            <TrashIcon size={15} />
          </button>
        )}
      </div>
    </li>
  );
}

/**
 * Every receipt in the budget with what was read off it, filterable by text,
 * kind and transaction date. Each tile links back to the transaction it belongs to.
 */
export default function DocumentLibrary() {
  const [filters, setFilters] = useState<DocumentFilters>(EMPTY_DOCUMENT_FILTERS);
  const [searchInput, setSearchInput] = useState('');
  const canEdit = useCanEdit();
  const [view, setView] = useState<View>(() => (localStorage.getItem(VIEW_KEY) === 'grid' ? 'grid' : 'list'));
  const showAs = (next: View) => {
    localStorage.setItem(VIEW_KEY, next);
    setView(next);
  };

  // debounce so typing doesn't fire a request per keystroke
  useEffect(() => {
    const timer = setTimeout(() => {
      setFilters((prev) => (prev.search === searchInput ? prev : { ...prev, search: searchInput }));
    }, 300);
    return () => clearTimeout(timer);
  }, [searchInput]);

  const {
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
    pending,
  } = useDocumentLibrary(filters);

  const hasActiveFilters = useMemo(
    () => Boolean(filters.search || filters.kind || filters.startDate || filters.endDate),
    [filters],
  );

  const clearFilters = () => {
    setSearchInput('');
    setFilters(EMPTY_DOCUMENT_FILTERS);
  };

  return (
    <section className={styles.container}>
      <header className={styles.header}>
        <div>
          <SettingsTitle icon={Files}>Documents</SettingsTitle>
          <p>
            {isLoading
              ? 'Loading receipts…'
              : `${total} ${total === 1 ? 'receipt' : 'receipts'} across this budget`}
          </p>
        </div>
        <div className={styles.headerActions}>
          <Segmented label="Show documents as" options={VIEWS} value={view} onChange={showAs} />
          <Button variant="secondary" size="sm" iconOnly onClick={refresh} title="Refresh">
            <ArrowClockwiseIcon size={16} />
          </Button>
        </div>
      </header>

      <ReceiptAutomationCard pending={pending} onQueued={refresh} />
      <EmailedReceiptsCard onAttached={refresh} />

      <div className={styles.filters}>
        <div className={styles.searchBox}>
          <MagnifyingGlassIcon size={16} className={styles.searchIcon} />
          <input
            type="search"
            value={searchInput}
            placeholder="Search by payee, item or file name"
            onChange={(event) => setSearchInput(event.target.value)}
            className={styles.searchInput}
          />
        </div>

        <div className={styles.kindTabs} role="tablist" aria-label="Document type">
          {KIND_TABS.map((tab) => (
            <button
              key={tab.id || 'all'}
              type="button"
              role="tab"
              aria-selected={filters.kind === tab.id}
              className={`${styles.kindTab} ${filters.kind === tab.id ? styles.kindTabActive : ''}`}
              onClick={() => setFilters((prev) => ({ ...prev, kind: tab.id }))}>
              {tab.label}
            </button>
          ))}
        </div>

        <div className={styles.dateRange}>
          <input
            type="date"
            value={filters.startDate}
            aria-label="From date"
            max={filters.endDate || undefined}
            onChange={(event) => setFilters((prev) => ({ ...prev, startDate: event.target.value }))}
            className={styles.dateInput}
          />
          <span className={styles.dateDash}>–</span>
          <input
            type="date"
            value={filters.endDate}
            aria-label="To date"
            min={filters.startDate || undefined}
            onChange={(event) => setFilters((prev) => ({ ...prev, endDate: event.target.value }))}
            className={styles.dateInput}
          />
        </div>

        {hasActiveFilters && (
          <Button variant="secondary" size="sm" onClick={clearFilters}>
            <XIcon size={14} /> Clear
          </Button>
        )}
      </div>

      {error && <p className={styles.error}>{error}</p>}

      {isLoading ? (
        <div className={styles.grid} aria-hidden>
          {Array.from({ length: 8 }).map((_, index) => (
            <div key={index} className={styles.skeleton} />
          ))}
        </div>
      ) : documents.length === 0 ? (
        !error && (hasActiveFilters ? (
          <SettingsEmpty
            icon={MagnifyingGlassIcon}
            title="No documents match these filters."
            action={<Button variant="secondary" size="sm" onClick={clearFilters}>Clear filters</Button>}
          />
        ) : (
          <SettingsEmpty icon={ImageIcon} title="No receipts yet">
            Attach one from a transaction, or scan a bill from the mobile app.
          </SettingsEmpty>
        ))
      ) : (
        <>
          <ul className={view === 'list' ? styles.list : styles.grid}>
            {documents.map((doc) => (
              <DocumentTile
                key={doc.id}
                doc={doc}
                thumbnail={thumbnails[doc.id]}
                view={view}
                canEdit={canEdit}
                onRead={(pick) => void read(doc, pick)}
                onOpen={() => void open(doc)}
                onDelete={() => void remove(doc.id)}
              />
            ))}
          </ul>

          {hasMore && (
            <Button variant="secondary" className={styles.loadMore} onClick={loadMore} disabled={isLoadingMore}>
              {isLoadingMore ? 'Loading…' : 'Load more'}
            </Button>
          )}
        </>
      )}
    </section>
  );
}
