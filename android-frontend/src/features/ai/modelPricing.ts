// Copy of react-frontend features/onboarding/modelPricing.ts; keep the two in step.
import type { AIModel, AIModelPricing } from './llmSetup';

/** The price fields of the model form, as typed: US dollars, '' for no price. */
export interface PriceFields {
  perCall: string;
  inputPerMillion: string;
  outputPerMillion: string;
}

export const EMPTY_PRICES: PriceFields = { perCall: '', inputPerMillion: '', outputPerMillion: '' };

const toMicros = (usd: string): number | undefined =>
  usd.trim() === '' ? undefined : Math.round(Number(usd) * 1_000_000);

const toUsd = (micros?: number): string => (micros === undefined || micros === null ? '' : String(micros / 1_000_000));

export function priceFields(model: AIModel): PriceFields {
  return {
    perCall: toUsd(model.pricePerCallMicros),
    inputPerMillion: toUsd(model.priceInputPerMTokMicros),
    outputPerMillion: toUsd(model.priceOutputPerMTokMicros),
  };
}

/** A number of dollars that isn't negative, or empty. */
export function pricesValid(fields: PriceFields): boolean {
  return Object.values(fields).every((v) => v.trim() === '' || (Number.isFinite(Number(v)) && Number(v) >= 0));
}

export function toPricing(fields: PriceFields): AIModelPricing {
  return {
    pricePerCallMicros: toMicros(fields.perCall),
    priceInputPerMTokMicros: toMicros(fields.inputPerMillion),
    priceOutputPerMTokMicros: toMicros(fields.outputPerMillion),
  };
}

export function samePricing(a: AIModelPricing, b: AIModelPricing): boolean {
  return (
    (a.pricePerCallMicros ?? null) === (b.pricePerCallMicros ?? null) &&
    (a.priceInputPerMTokMicros ?? null) === (b.priceInputPerMTokMicros ?? null) &&
    (a.priceOutputPerMTokMicros ?? null) === (b.priceOutputPerMTokMicros ?? null)
  );
}

const usd = (micros: number) => `$${Number((micros / 1_000_000).toPrecision(6))}`;

/** "$0.001 a call · $0.15 in / $0.6 out per 1M tokens", or '' with no price. */
export function describePricing(model: AIModelPricing): string {
  const parts: string[] = [];
  if (model.pricePerCallMicros != null) parts.push(`${usd(model.pricePerCallMicros)} a call`);
  const input = model.priceInputPerMTokMicros;
  const output = model.priceOutputPerMTokMicros;
  if (input != null || output != null) {
    parts.push(`${input != null ? usd(input) : '—'} in / ${output != null ? usd(output) : '—'} out per 1M tokens`);
  }
  return parts.join(' · ');
}
