import { expect, type Page, type WebSocketRoute } from '@playwright/test';

/** Signs in to the seeded demo budget and returns calls against the real API. */
export async function demo(page: Page) {
  await page.goto('/login');
  const response = page.waitForResponse((r) => r.url().endsWith('/api/auth/demo') && r.request().method() === 'POST');
  await page.getByRole('button', { name: 'Try Demo' }).click();
  const login = await (await response).json();
  await expect(page.getByRole('button', { name: 'Select active budget' })).toHaveText('Demo Budget');
  const auth = { Authorization: `Bearer ${login.accessToken}` };
  const budgets = await (await page.request.get('/api/budgets', { headers: auth })).json();
  const headers = { ...auth, 'X-Budget-ID': budgets.find((b: { name: string }) => b.name === 'Demo Budget').id };
  /** The raw answer, for calls that should be refused. */
  const send = (method: string, path: string, data?: unknown) =>
    page.request.fetch(`/api/${path}`, { method, headers, data });
  const call = async (method: string, path: string, data?: unknown) => {
    const answer = await send(method, path, data);
    const text = await answer.text();
    expect(answer.ok(), `${method} ${path}: ${text}`).toBeTruthy();
    return text ? JSON.parse(text) : undefined;
  };
  const accounts = await call('GET', 'accounts');
  return {
    budgetId: headers['X-Budget-ID'] as string,
    send,
    get: (path: string) => call('GET', path),
    post: (path: string, data: unknown) => call('POST', path, data),
    patch: (path: string, data: unknown) => call('PATCH', path, data),
    put: (path: string, data: unknown) => call('PUT', path, data),
    checking: accounts.find((a: { name: string }) => a.name === 'HDFC Checking') as { id: string; name: string },
  };
}

/** A day in the month `back` months ago, YYYY-MM-DD. */
export const day = (back: number, date = 1) => {
  const now = new Date();
  return new Date(Date.UTC(now.getFullYear(), now.getMonth() - back, date)).toISOString().slice(0, 10);
};

/**
 * Stands in for job updates, since the demo stack runs no jobs. Call it before
 * opening the page; the rest of the websocket is the real one.
 */
export async function jobUpdates(page: Page) {
  let socket: WebSocketRoute | undefined;
  await page.routeWebSocket(/\/ws\?/, (ws) => {
    ws.connectToServer();
    socket = ws;
  });
  return async (type: string, status: string) => {
    await expect.poll(() => Boolean(socket)).toBe(true);
    const budgetId = new URL(socket!.url()).searchParams.get('budgetId');
    const data = { jobId: '00000000-0000-4000-8000-000000000001', budgetId, type, status };
    socket!.send(JSON.stringify({ eventName: 'pennywise::jobs::update', budgetId, data }));
  };
}
