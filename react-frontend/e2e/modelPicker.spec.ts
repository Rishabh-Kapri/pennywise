import { expect, test } from '@playwright/test';
import { demo } from './support';

// The demo account can't change AI settings, so this runs as someone else
// against a stand-in for the AI routes. The API's own tests cover the server.
test('pick models from the list, set what a key may see and limit a reply', async ({ page }) => {
  const key = { id: 'p1', provider: 'openrouter', hasApiKey: true, enabled: true, privacy: {} };
  const saved = { providerId: 'p1', provider: 'openrouter', kind: 'chat', enabled: true, privacy: {} };
  const models: Record<string, unknown>[] = [{ ...saved, id: 'm0', slug: 'maker/saved', isDefault: true, priority: 0 }];
  const listed = [
    { slug: 'maker/saved', tools: true },
    { slug: 'maker/fast', name: 'Maker: Fast', tools: true, images: true, contextTokens: 200000, priceInputPerMTokMicros: 150000, priceOutputPerMTokMicros: 600000 },
    { slug: 'maker/wise', tools: true, chatOnly: true },
    { slug: 'maker/plain', tools: false },
    ...Array.from({ length: 80 }, (_, i) => ({ slug: `other/model-${i}`, tools: true })),
  ];
  await page.route('**/api/ai-providers', (route) => route.fulfill({ json: [key] }));
  await page.route('**/api/ai-providers/openrouter/models', (route) => route.fulfill({ json: listed }));
  await page.route('**/api/ai-providers/openrouter/privacy', (route) => {
    key.privacy = route.request().postDataJSON().privacy;
    return route.fulfill({ json: key });
  });
  await page.route('**/api/ai-models', (route) => route.fulfill({ json: models }));
  await page.route('**/api/ai-models/listed', (route) => {
    const { slugs } = route.request().postDataJSON() as { slugs: string[] };
    const added = slugs.map((slug, i) => ({ ...saved, id: `n${i}`, slug, isDefault: false, priority: i + 1 }));
    models.push(...added);
    return route.fulfill({ status: 201, json: added });
  });
  await page.route('**/api/ai-models/m0/limits', (route) => {
    Object.assign(models[0], route.request().postDataJSON());
    return route.fulfill({ json: models[0] });
  });

  await demo(page);
  await page.route('**/api/budgets', async (route) => {
    const response = await route.fetch();
    const budgets = await response.json();
    await route.fulfill({
      response,
      json: budgets.map((b: object) => ({ ...b, onboarding: { step: 'done', completedAt: '2026-01-01T00:00:00Z' } })),
    });
  });
  await page.addInitScript(() => {
    for (const name of Object.keys(localStorage)) {
      localStorage.setItem(name, (localStorage.getItem(name) ?? '').replace('demo@pennywise.local', 'someone@example.com'));
    }
  });
  await page.goto('/settings?section=ai');

  await page.getByRole('button', { name: 'Add chat model' }).click();
  const picker = page.getByRole('region', { name: 'Add chat models' });
  const list = picker.getByRole('list', { name: 'OpenRouter models' });
  await expect(list.getByRole('checkbox', { name: /maker\/saved/ })).toBeDisabled();
  await expect(picker.getByText('Showing 60 of 83')).toBeVisible();
  await expect(list.getByText('maker/plain')).toHaveCount(0);
  await expect(list.getByText('$0.15 in / $0.6 out per 1M · 200K context · reads pictures')).toBeVisible();

  await picker.getByRole('searchbox').fill('maker');
  await picker.getByRole('button', { name: 'Works with the assistant' }).click();
  await expect(list.getByText("can't run the assistant")).toBeVisible();
  await list.getByRole('checkbox', { name: /maker\/fast/ }).check();
  await list.getByRole('checkbox', { name: /maker\/wise/ }).check();
  await page.screenshot({ path: 'test-results/model-picker.png' });
  await picker.getByRole('button', { name: 'Add 2 models' }).click();
  await expect(picker).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Edit maker/wise' })).toBeVisible();

  await page.getByRole('button', { name: 'Privacy for the OpenRouter key' }).click();
  const privacy = page.getByRole('form', { name: 'What every OpenRouter model can see' });
  await privacy.getByRole('combobox', { name: 'Assistant' }).selectOption('Totals only');
  await privacy.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Assistant: totals only')).toBeVisible();
  expect(key.privacy).toEqual({ assistant: { mode: 'aggregates' } });

  await page.getByRole('button', { name: 'Edit maker/saved' }).click();
  const reply = page.getByRole('textbox', { name: 'Longest reply (tokens)' });
  await expect(reply).toHaveValue('');
  await reply.fill('none');
  await page.getByRole('button', { name: 'Test and save' }).click();
  await expect(page.getByText('must be a whole number of tokens')).toBeVisible();
  await reply.fill('900');
  await page.getByRole('button', { name: 'Test and save' }).click();
  await expect(page.getByText('replies up to 900 tokens')).toBeVisible();

  // A name can still be typed.
  await page.getByRole('button', { name: 'Add chat model' }).click();
  await picker.getByRole('button', { name: 'Type a name instead' }).click();
  await expect(page.getByRole('textbox', { name: /^Model/ })).toBeVisible();
});
