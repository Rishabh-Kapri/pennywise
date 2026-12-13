export enum LoadingState {
  IDLE = 'idle',
  PENDING = 'pending',
  SUCCESS = 'success',
  ERROR = 'error'
}

export interface PaginationResponse<T> {
  data: T;
  pagination: {
    nextCursor?: string | null;
  };
  total: number;
  /** Money in and out across everything the query matches, not just this page. */
  totals?: AmountTotals;
}

export interface AmountTotals {
  inflow: number;
  outflow: number;
  /** points card statements printed for the matching transactions; absent when none had any */
  rewardPoints?: number;
  /** how many of them came with points */
  rewardPointsCount?: number;
}
