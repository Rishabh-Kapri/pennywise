import type { ModelUsage } from '@/features/jobs/types/job.types';
import { formatTokens, formatUsd } from '@/utils/format';

/** "$0.0031 · 4.2k tokens", or the tokens alone when no cost was reported. */
export function usageText(usage: ModelUsage): string {
  const tokens = (usage.inputTokens ?? 0) + (usage.outputTokens ?? 0);
  const parts = [
    usage.costMicros !== undefined ? formatUsd(usage.costMicros) : null,
    tokens > 0 ? `${formatTokens(tokens)} tokens` : null,
  ].filter(Boolean);
  return parts.join(' · ');
}

export function usageTitle(usage: ModelUsage, what: string): string {
  const cost = usage.costMicros !== undefined ? formatUsd(usage.costMicros) : 'cost not reported';
  return `${what}: ${cost}, ${formatTokens(usage.inputTokens ?? 0)} in / ${formatTokens(usage.outputTokens ?? 0)} out over ${usage.calls} model calls${usage.model ? ` (${usage.model})` : ''}`;
}
