/**
 * Requests the page's HTML sent before the app's code had downloaded
 * (`src/app/early.ts`). `apiClient` takes each answer once in place of sending
 * the same request again.
 */
export interface EarlyAnswer {
  /** The budget it was asked for; undefined for a request that isn't about one. */
  budgetId?: string;
  response: Promise<Response>;
}

declare global {
  interface Window {
    __earlyAnswers?: { startedAt: number; sessionId: string; answers: Record<string, EarlyAnswer> };
  }
}

/** Past this the answer is no longer what the server would say now. */
const MAX_AGE_MS = 10_000;

export function takeEarlyAnswer(endpoint: string, budgetId: string | undefined, sessionId: string | null | undefined): Promise<Response> | null {
  const early = window.__earlyAnswers;
  const answer = early?.answers[endpoint];
  if (!early || !answer || early.sessionId !== sessionId) return null;
  delete early.answers[endpoint];
  if (Date.now() - early.startedAt > MAX_AGE_MS) return null;
  if (answer.budgetId && answer.budgetId !== budgetId) return null;
  return answer.response;
}
