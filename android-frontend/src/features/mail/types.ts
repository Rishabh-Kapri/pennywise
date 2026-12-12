// Mirrors react-frontend features/mail (useMailConnections.ts, EmailBackfill.tsx).

export interface MailConnection {
  id: string;
  provider: string;
  account: string;
  status: 'active' | 'needs_reconnect' | 'error';
  lastSyncAt?: string;
  lastError?: string;
  pausedAt?: string;
}

export interface BackfillCandidate {
  externalId: string;
  sender: string;
  subject: string;
  receivedAt: string;
}

/** How far back an import reaches. */
export const BACKFILL_DAYS = 30;
