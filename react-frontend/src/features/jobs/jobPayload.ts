import type { JobDetail, MessageReview } from './types/job.types';

/** The email a pipeline job carries: on its own, or under `message`. */
export function jobMessage(detail?: JobDetail): { sender?: string; receivedAt?: string; reason?: string } {
  if (!detail?.payload || typeof detail.payload !== 'object') return {};
  const payload = detail.payload as {
    message?: { sender?: string; receivedAt?: string };
    sender?: string;
    receivedAt?: string;
    reason?: string;
  };
  const message = payload.message ?? payload;
  return { sender: message.sender, receivedAt: message.receivedAt, reason: payload.reason };
}

/** What a parked message's report carries for the person reviewing it. */
export function jobReview(detail?: JobDetail): MessageReview | undefined {
  if (!detail?.payload || typeof detail.payload !== 'object') return undefined;
  return (detail.payload as { review?: MessageReview }).review;
}
