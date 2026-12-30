import { expect, type Page } from '@playwright/test';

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
  /** For calls that may be refused: the status and the raw answer. */
  const send = async (method: string, path: string, data?: unknown) => {
    const answer = await page.request.fetch(`/api/${path}`, { method, headers, data });
    return { status: answer.status(), text: await answer.text() };
  };
  const call = async (method: string, path: string, data?: unknown) => {
    const { status, text } = await send(method, path, data);
    expect(status, `${method} ${path}: ${text}`).toBeLessThan(400);
    return text ? JSON.parse(text) : undefined;
  };
  const accounts = await call('GET', 'accounts');
  return {
    budgetId: headers['X-Budget-ID'] as string,
    send,
    get: (path: string) => call('GET', path),
    post: (path: string, data: unknown) => call('POST', path, data),
    put: (path: string, data: unknown) => call('PUT', path, data),
    checking: accounts.find((a: { name: string }) => a.name === 'HDFC Checking') as { id: string; name: string },
  };
}

/** A day in the month `back` months ago, YYYY-MM-DD. */
export const day = (back: number, date = 1) => {
  const now = new Date();
  return new Date(Date.UTC(now.getFullYear(), now.getMonth() - back, date)).toISOString().slice(0, 10);
};
