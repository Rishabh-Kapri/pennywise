import { ArrowSquareOut, CircleNotch, X } from '@phosphor-icons/react';
import { useEffect, useState } from 'react';
import { apiClient, errorMessage } from '@/utils';
import { buttonClassName, IconButton } from '@/components/common';
import parts from './StatementParts.module.css';
import panel from './FilePanel.module.css';

/** A page to turn to, 1-based; `at` makes asking for the same page again count. */
export interface PdfPageRequest {
  page: number;
  at: number;
}

/**
 * The statement's PDF beside its rows, to check what was read against it.
 * The file needs auth headers, so it's fetched once as a blob; the browser's
 * own viewer renders it (and asks for the password of a locked statement).
 * Rows that know their page turn it with `#page=N`.
 */
export function StatementPdfPanel({
  statementId,
  request,
  onClose,
}: {
  statementId: string;
  request: PdfPageRequest | null;
  onClose: () => void;
}) {
  const [url, setUrl] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let blobUrl: string | null = null;
    let cancelled = false;
    apiClient
      .fetchBlobUrl(`statements/${statementId}/file`)
      .then((u) => {
        blobUrl = u;
        if (cancelled) URL.revokeObjectURL(u);
        else setUrl(u);
      })
      .catch((err) => !cancelled && setError(errorMessage(err, "Couldn't load the PDF")));
    return () => {
      cancelled = true;
      if (blobUrl) URL.revokeObjectURL(blobUrl);
    };
  }, [statementId]);

  const src = url ? `${url}#page=${request?.page ?? 1}` : undefined;

  return (
    <aside className={panel.pdfPanel} aria-label="Statement PDF">
      <div className={panel.pdfBar}>
        <span>{request ? `Page ${request.page}` : 'Statement PDF'}</span>
        <span className={parts.spacer} />
        {url && (
          <a
            className={buttonClassName({ variant: 'ghost', iconOnly: true })}
            href={url}
            target="_blank"
            rel="noreferrer"
            title="Open in a new tab"
          >
            <ArrowSquareOut size={17} />
          </a>
        )}
        <IconButton label="Close the PDF" title="Close the PDF" icon={<X size={17} />} onClick={onClose} />
      </div>
      {error ? (
        <p className={parts.error}>{error}</p>
      ) : !src ? (
        <div className={panel.pdfLoading}>
          <CircleNotch size={24} className={parts.spin} />
        </div>
      ) : (
        <iframe key={url} className={panel.pdfFrame} src={src} title="Statement PDF" />
      )}
    </aside>
  );
}
