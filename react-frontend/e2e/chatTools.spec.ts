import { expect, test } from '@playwright/test';
import { demo } from './support';

// A saved chat, as a stand-in: the demo budget has no model to ask.
test('a tool in the chat shows what it looked at, and nothing empty', async ({ page }) => {
  await demo(page);
  const tool = (id: string, displayName: string, summary?: string, result?: unknown) =>
    ({ type: 'TOOL_CALL', id, displayName, summary, result });
  await page.route('**/api/agent/conversations', (route) => route.fulfill({ json: [{ id: 'c1', title: 'Groceries' }] }));
  await page.route('**/api/agent/conversations/c1/messages', (route) => route.fulfill({ json: [
    { id: 'm1', role: 'USER', content: [{ type: 'TEXT', content: 'What did I buy at BigBasket?' }] },
    { id: 'm2', role: 'ASSISTANT', content: [
      tool('1', 'Found transactions', 'Found 2 transactions'),
      tool('2', 'Opened the payment', 'BigBasket · 26 Dec 2026'),
      tool('3', 'Looked at your budget'),
      tool('4', 'Checked your goals', 'Checked your goals', {}), // as older chats were saved
      { type: 'TEXT', content: 'You paid BigBasket twice this month.' },
    ] },
  ] }));

  await page.goto('/dashboard');
  await page.getByRole('button', { name: 'Ask Penny' }).click();
  await page.getByRole('button', { name: 'Open chat history' }).click();
  await page.getByRole('menuitem', { name: 'Groceries' }).click();
  await expect(page.getByText('You paid BigBasket twice')).toBeVisible();
  await expect(page.getByText('BigBasket · 26 Dec 2026')).toBeVisible();
  await expect(page.getByText('Checked your goals')).toHaveCount(1);
  await expect(page.getByText('{}')).toHaveCount(0);
  await page.screenshot({ path: 'test-results/chat-tools.png' });
});
