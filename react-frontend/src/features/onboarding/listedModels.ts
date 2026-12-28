// Picking models from a provider's own list, and their token limits. The same file as the other app's: a test compares them.

/** GET /ai-providers/:provider/models. A missing field is something the provider doesn't say. */
export interface ListedModel {
  slug: string;
  name?: string;
  tools?: boolean;
  images?: boolean;
  /** No host of it promises to keep nothing, so it can chat but gets no bank messages. */
  chatOnly?: boolean;
  contextTokens?: number;
  priceInputPerMTokMicros?: number;
  priceOutputPerMTokMicros?: number;
}

/** How many rows are drawn at once. OpenRouter lists hundreds. */
export const LISTED_AT_ONCE = 60;

/** The most the server adds in one go. */
export const MAX_PICKED = 50;

/** Every word typed must be in the model's name. The assistant works through tools, so models without them are left out at first. */
export function findListed(models: ListedModel[], query: string, all: boolean): ListedModel[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  return models.filter((model) => {
    const text = `${model.slug} ${model.name ?? ''}`.toLowerCase();
    return (all || model.tools !== false) && words.every((word) => text.includes(word));
  });
}

const usd = (micros: number) => `$${Number((micros / 1_000_000).toPrecision(3))}`;

/** 131072 is "131K", 1050000 is "1.05M". */
export const shortTokens = (tokens: number) =>
  tokens >= 1_000_000 ? `${Number((tokens / 1_000_000).toPrecision(3))}M` : `${Math.round(tokens / 1000)}K`;

/** "$0.15 in / $0.6 out per 1M · 200K context · reads pictures" */
export function describeListed(model: ListedModel): string {
  const { priceInputPerMTokMicros: input, priceOutputPerMTokMicros: output } = model;
  return [
    input === 0 && output === 0 ? 'free' : input != null && output != null && `${usd(input)} in / ${usd(output)} out per 1M`,
    !!model.contextTokens && `${shortTokens(model.contextTokens)} context`,
    model.images && 'reads pictures',
    model.tools === false && "can't run the assistant",
    model.chatOnly && 'chat only, not bank messages',
  ]
    .filter(Boolean)
    .join(' · ');
}

/** PUT /ai-models/:id/limits. Absent is no limit. */
export interface ModelLimits {
  maxOutputTokens?: number;
  contextWindow?: number;
}

/** The limits as typed; blank for none. */
export interface LimitFields {
  reply: string;
  context: string;
}

/** What Ollama gets when no context size is set. */
export const DEFAULT_CONTEXT = 16384;
export const MIN_CONTEXT = 8192;
const MAX_TOKENS = 2_000_000;

export const limitFields = (model?: ModelLimits): LimitFields => ({
  reply: model?.maxOutputTokens?.toString() ?? '',
  context: model?.contextWindow?.toString() ?? '',
});

/** Why the limits can't be saved, or '' when they can. */
export function limitsProblem({ reply, context }: LimitFields): string {
  const between = (text: string, least: number) =>
    !text.trim() || (/^\d+$/.test(text.trim()) && Number(text) >= least && Number(text) <= MAX_TOKENS);
  if (!between(reply, 1)) return 'The reply limit must be a whole number of tokens, or blank for no limit.';
  if (!between(context, MIN_CONTEXT)) return `The context size must be ${MIN_CONTEXT} tokens or more, or blank.`;
  return '';
}

export const toLimits = ({ reply, context }: LimitFields): ModelLimits => ({
  maxOutputTokens: reply.trim() ? Number(reply) : undefined,
  contextWindow: context.trim() ? Number(context) : undefined,
});

export const sameLimits = (a: ModelLimits, b: ModelLimits) =>
  (a.maxOutputTokens ?? 0) === (b.maxOutputTokens ?? 0) && (a.contextWindow ?? 0) === (b.contextWindow ?? 0);

/** "replies up to 4000 tokens · 32K context", or '' with no limits. */
export const describeLimits = (model: ModelLimits) =>
  [
    model.maxOutputTokens && `replies up to ${model.maxOutputTokens} tokens`,
    model.contextWindow && `${shortTokens(model.contextWindow)} context`,
  ]
    .filter(Boolean)
    .join(' · ');
