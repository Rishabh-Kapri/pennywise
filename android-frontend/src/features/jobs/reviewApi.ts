import { ApiError, NOT_JSON, apiClient } from '../../utils/api';
import type { InboundMessage, InboundMessageList, PipelineCatalog, RerunInput, RerunResult, ReviewChoice } from './types';

/** The most messages Review loads at once. */
export const REVIEW_LIMIT = 100;

/** An app update can reach a phone before the server has these routes. */
async function post<T>(path: string, body: unknown): Promise<T> {
  try {
    return await apiClient.post<T>(path, body);
  } catch (err) {
    if (err instanceof ApiError && err.status === 404 && err.code === NOT_JSON) {
      throw new Error("The server doesn't have this yet. It needs the latest Pennywise API.");
    }
    throw err;
  }
}

export const fetchReviewInbox = (limit: number) =>
  apiClient.get<InboundMessageList>(`messages?status=needs_review&limit=${limit}`);

/** Makes the transaction from a person's choice. */
export const createFromReview = (message: InboundMessage, choice: ReviewChoice) =>
  post<{ status: string }>(`messages/${message.id}/create`, choice);

/** Carries on with what the pipeline had, past the step that parked it. */
export const continueMessage = (message: InboundMessage) => post<{ status: string }>(`messages/${message.id}/continue`, {});

/** It is the payment it was matched to: recorded there, nothing added. */
export const samePayment = (message: InboundMessage) => post<{ status: string }>(`messages/${message.id}/same`, {});

/** Not a transaction: it leaves Review for good. */
export const dismissMessage = (message: InboundMessage) => post<{ status: string }>(`messages/${message.id}/dismiss`, {});

export const rerunMessages = (input: RerunInput) => post<RerunResult>('messages/rerun', input);

export const fetchPipelines = () => apiClient.get<PipelineCatalog>('pipelines');
