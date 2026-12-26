/** What a widget tap can open besides the app itself. */
export type WidgetTarget = 'scan-bill' | 'add-transaction' | 'bills';

const TARGETS: readonly string[] = ['scan-bill', 'add-transaction', 'bills'] satisfies WidgetTarget[];
/** The app's scheme (`app.config.ts`), which Google sign-in also comes back on. */
const PREFIX = 'dev.pennywise.cloud://widget/';

/**
 * The link behind a tap. `drawn` tells one drawing of a widget from the next:
 * see `WidgetTaps` for why the app needs that.
 */
export const widgetLink = (target: WidgetTarget, drawn = Date.now()) => `${PREFIX}${target}?drawn=${drawn}`;

/** The target of a widget link; null for any other link. */
export function widgetTarget(url: string | null | undefined): WidgetTarget | null {
  if (!url?.startsWith(PREFIX)) return null;
  const target = url.slice(PREFIX.length).split('?')[0];
  return TARGETS.includes(target) ? (target as WidgetTarget) : null;
}

/** Enough for every widget to be tapped a few times before a redraw. */
const KEEP = 20;

/** Whether `url` is missing from the saved list of opened links, and the list with it added. */
export function isNewLink(url: string, saved: string | null): { isNew: boolean; opened: string } {
  let list: string[] = [];
  try {
    const parsed: unknown = JSON.parse(saved ?? '[]');
    if (Array.isArray(parsed)) list = parsed as string[];
  } catch {
    // start the list over
  }
  return { isNew: !list.includes(url), opened: JSON.stringify([...list.filter((l) => l !== url), url].slice(-KEEP)) };
}
