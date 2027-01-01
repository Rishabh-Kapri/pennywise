import { expect, test } from '@playwright/test';
import { demo } from './support';

// Finishes setup for the demo budget, so later specs can't count on the wizard.
test('setup keeps its skipped steps once and the time it was first finished', async ({ page }) => {
  const api = await demo(page);
  await api.patch('onboarding', { step: 'done', skippedSteps: ['email', 'email'], checklistDismissed: true });
  const first = await api.get('onboarding');
  expect(first.checklistDismissed).toBe(true);
  expect(first.skippedSteps.filter((s: string) => s === 'email')).toHaveLength(1);
  expect(first.completedAt).toBeTruthy();

  expect((await api.send('PATCH', 'onboarding', { skippedSteps: ['done'] })).status()).toBe(400);
  await api.patch('onboarding', { step: 'done', checklistDismissed: false });
  const second = await api.get('onboarding');
  expect(second.completedAt).toEqual(first.completedAt);
  expect(second.checklistDismissed).toBeFalsy();
  // Leave the checklist closed, as it was before setup finished.
  await api.patch('onboarding', { checklistDismissed: true });
});
