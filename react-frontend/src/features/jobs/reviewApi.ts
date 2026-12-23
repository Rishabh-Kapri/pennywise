import { apiClient } from '@/utils/api';
import type { ReviewChoice, RerunInput, RerunResult } from './types/job.types';

/** The most messages Review loads at once. */
export const REVIEW_LIMIT = 100;

/** Makes the transaction from a person's choice. */
export const createFromReview = (messageId: string, choice: ReviewChoice) =>
  apiClient.post<{ status: string }, ReviewChoice>(`messages/${messageId}/create`, choice);

/** Carries on with what the pipeline had, past the step that parked it. */
export const continueMessage = (messageId: string) =>
  apiClient.post<{ status: string }, Record<string, never>>(`messages/${messageId}/continue`, {});

/** It is the payment it was matched to: recorded there, nothing added. */
export const samePayment = (messageId: string) =>
  apiClient.post<{ status: string }, Record<string, never>>(`messages/${messageId}/same`, {});

/** Not a transaction: it leaves Review for good. */
export const dismissMessage = (messageId: string) =>
  apiClient.post<{ status: string }, Record<string, never>>(`messages/${messageId}/dismiss`, {});

export const rerunMessages = (input: RerunInput) => apiClient.post<RerunResult, RerunInput>('messages/rerun', input);
