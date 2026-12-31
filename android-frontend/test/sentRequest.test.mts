import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { finish, test } from './harness.mts';
import { nothingSentText, requestParts, splitHidden } from '../src/features/jobs/sentRequest.ts';

await test('marks what the filter hid, and nothing else', async () => {
  const text = 'Rs. 640 at [name 2] from [account 1 ending 6789] by person1@okbank, [amount hidden] [x]';
  const pieces = splitHidden(text);
  assert.equal(pieces.map((p) => p.text).join(''), text);
  assert.deepEqual(pieces.filter((p) => p.hidden).map((p) => p.text), ['[name 2]', '[account 1 ending 6789]', 'person1@okbank', '[amount hidden]']);
  assert.deepEqual(splitHidden('plain'), [{ text: 'plain', hidden: false }]);
});

await test('shows the message first and the rest on request', async () => {
  const parts = [{ role: 'instructions', text: 'Read it' }, { role: 'message', text: 'Rs. 640' }, { role: 'questions', text: '{}' }];
  const shown = requestParts({ provider: 'ollama', model: 'm', cloud: false, status: 'ok', filter: 'exact', sentAt: '', parts });
  assert.equal(shown.message, 'Rs. 640');
  assert.deepEqual(shown.others.map((p) => p.title), ['instructions', 'questions and choices']);
});

await test('says why there is nothing', async () => {
  assert.match(nothingSentText('message.lookup', 0), /sent nothing/);
  assert.match(nothingSentText('message.extract', 1), /Run the message again/);
  assert.match(nothingSentText('bill.read', 1), /isn't kept/);
});

await test('both apps share the file', async () => {
  const read = (app: string) => readFileSync(new URL(`../../${app}/src/features/jobs/sentRequest.ts`, import.meta.url), 'utf8');
  assert.equal(read('android-frontend'), read('react-frontend'));
});

finish();
