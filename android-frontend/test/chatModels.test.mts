import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { chosenModel, modelKey, shortModelName } from '../src/features/agent/chatModels.ts';

const local = { provider: 'ollama', name: 'gemma4:12b', isDefault: true };
const cloud = { provider: 'openrouter', name: 'anthropic/claude-haiku-4.5', isDefault: false };

await test('the picked model answers, else the default', async () => {
  assert.equal(chosenModel([local, cloud], modelKey(cloud)), cloud);
  assert.equal(chosenModel([local, cloud], ''), local);
  assert.equal(chosenModel([local], modelKey(cloud)), local);
  assert.equal(chosenModel([], modelKey(cloud)), undefined);
});

await test('names stay whole in the key and short on the button', async () => {
  assert.equal(modelKey(cloud), 'openrouter/anthropic/claude-haiku-4.5');
  assert.equal(shortModelName(cloud), 'claude-haiku-4.5');
  assert.equal(shortModelName(local), 'gemma4:12b');
});

await test('both apps share the file', async () => {
  const read = (app: string) => readFileSync(new URL(`../../${app}/src/features/agent/chatModels.ts`, import.meta.url), 'utf8');
  assert.equal(read('android-frontend'), read('react-frontend'));
});

finish();
