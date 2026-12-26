import { expect, test } from '@playwright/test';
import { demo } from './support';

// The demo account can't change AI settings, so this runs as someone else
// against a stand-in for the AI routes. The API's own tests cover the server.
test('choose what a model can see for each task', async ({ page }) => {
  let model = {
    id: 'm1', providerId: 'p1', provider: 'anthropic', kind: 'chat', slug: 'cloud-model',
    isDefault: true, enabled: true, priority: 0, privacy: {},
  };
  await page.route('**/api/ai-providers', (route) =>
    route.fulfill({ json: [{ id: 'p1', provider: 'anthropic', hasApiKey: true, enabled: true }] }),
  );
  await page.route('**/api/ai-models', (route) => route.fulfill({ json: [model] }));
  await page.route('**/api/ai-models/m1/privacy', (route) => {
    model = { ...model, privacy: route.request().postDataJSON().privacy };
    return route.fulfill({ json: model });
  });

  await demo(page);
  // Turn the signed-in session into someone who has finished setup.
  await page.route('**/api/budgets', async (route) => {
    const response = await route.fetch();
    const budgets = await response.json();
    await route.fulfill({
      response,
      json: budgets.map((b: object) => ({ ...b, onboarding: { step: 'done', completedAt: '2026-01-01T00:00:00Z' } })),
    });
  });
  await page.addInitScript(() => {
    for (const key of Object.keys(localStorage)) {
      const value = localStorage.getItem(key) ?? '';
      localStorage.setItem(key, value.replace('demo@pennywise.local', 'someone@example.com'));
    }
  });
  await page.goto('/settings?section=ai');
  await page.getByRole('button', { name: 'Privacy for cloud-model' }).click();
  const form = page.getByRole('form', { name: 'What cloud-model can see' });
  // Statements carry a name and address: no cloud model reads them.
  await expect(form.getByRole('combobox', { name: 'Reading statements' })).toBeDisabled();
  await expect(form.getByRole('combobox', { name: 'Reading statements' })).toHaveValue('off');
  await expect(form.getByRole('combobox', { name: 'Reading messages' }).getByRole('option')).toHaveText([
    'Redacted',
    "Don't use",
  ]);
  await expect(form.getByRole('combobox', { name: 'Choosing categories' }).getByRole('option')).toHaveText([
    'Redacted',
    'Redacted, no amounts',
    "Don't use",
  ]);
  await expect(form.getByRole('checkbox')).not.toBeChecked();
  await form.getByRole('combobox', { name: 'Assistant' }).selectOption('Totals only');
  await form.getByRole('combobox', { name: 'Reading messages' }).selectOption("Don't use");
  await expect(form.getByRole('checkbox')).toHaveCount(0);
  if (process.env.E2E_SHOTS) await page.screenshot({ path: `${process.env.E2E_SHOTS}/privacy.png` });
  await form.getByRole('button', { name: 'Save' }).click();

  await expect(page.getByText("Assistant: totals only · Reading messages: don't use")).toBeVisible();
  expect(model.privacy).toEqual({ assistant: { mode: 'aggregates' }, messages: { mode: 'off' } });
});
