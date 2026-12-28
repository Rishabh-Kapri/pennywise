import { expect, test } from '@playwright/test';
import { demo } from './support';

// The demo budget has no AI keys, so the models and the run are stand-ins.
test('the chat offers the models saved in Settings and asks the picked one', async ({ page }) => {
  let models = [
    { provider: 'ollama', name: 'gemma4:12b', isDefault: true },
    { provider: 'openrouter', name: 'anthropic/claude-haiku-4.5', isDefault: false },
  ];
  const { get } = await demo(page);
  expect(Array.isArray(await get('agent/models'))).toBe(true);
  await page.route('**/api/agent/models', (route) => route.fulfill({ json: models }));
  const asked: Record<string, unknown>[] = [];
  await page.route('**/api/agent/runs', (route) => {
    asked.push(route.request().postDataJSON());
    return route.fulfill({ status: 400, json: { error: "gemma4:12b isn't set up for the assistant. Pick another model." } });
  });

  await page.goto('/dashboard');
  await page.getByRole('button', { name: 'Ask Penny' }).click();
  await page.getByRole('button', { name: 'gemma4:12b' }).click();
  await expect(page.getByRole('menuitemradio')).toHaveCount(2);
  await expect(page.getByRole('menuitemradio', { name: /gemma4:12b.*Ollama/ })).toHaveAttribute('aria-checked', 'true');
  await page.screenshot({ path: 'test-results/chat-models.png' });
  await page.getByRole('menuitemradio', { name: /claude-haiku/ }).click();
  await expect(page.getByRole('button', { name: 'claude-haiku-4.5' })).toBeVisible();

  const box = page.getByRole('textbox', { name: /penny/i }).or(page.getByPlaceholder(/penny/i)).first();
  await box.fill('How much did I spend?');
  await box.press('Enter');
  await expect(page.getByText('Pick another model')).toBeVisible();
  expect(asked[0]).toMatchObject({ modelProvider: 'openrouter', modelName: 'anthropic/claude-haiku-4.5' });

  models = [];
  await page.getByRole('button', { name: 'claude-haiku-4.5' }).click();
  await expect(page.getByText('No chat model is set up')).toBeVisible();
});
