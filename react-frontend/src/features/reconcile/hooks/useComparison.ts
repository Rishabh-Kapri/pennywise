import { useState } from 'react';
import type { CsvLineRequest } from '../components/StatementCsvPanel';
import type { PdfPageRequest } from '../components/StatementPdfPanel';

/** The original file beside the rows, to check what was read against it. */
export function useComparison() {
  const [isOpen, setIsOpen] = useState(false);
  const [page, setPage] = useState<PdfPageRequest | null>(null);
  const [line, setLine] = useState<CsvLineRequest | null>(null);

  return {
    isOpen,
    setIsOpen,
    page,
    line,
    showPage: (number: number) => {
      setIsOpen(true);
      setPage({ page: number, at: Date.now() });
    },
    showLine: (number: number) => {
      setIsOpen(true);
      setLine({ line: number, at: Date.now() });
    },
    reset: () => {
      setIsOpen(false);
      setPage(null);
      setLine(null);
    },
  };
}

export type Comparison = ReturnType<typeof useComparison>;
