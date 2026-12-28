import assert from 'node:assert/strict';
import { finish, test } from './harness.mts';
import reducer, { createAgentRun } from '../src/features/agent/store/agentSlice.ts';
import { agentAction } from '../src/features/websocket/agentRoom.ts';

const BUDGET = 'b1';
const CHAT = 'c1';
const event = (type: string, message: unknown, id = 'm1') => ({
  eventName: 'pennywise::agent::chat::stream',
  budgetId: BUDGET,
  streamId: CHAT,
  roomId: `${BUDGET}:u1:chat/${CHAT}`,
  data: JSON.stringify({ id, message, type, runId: 'r1' })
});

/** The chat after "Hi" was sent and these events came in. */
function chatAfter(...events: ReturnType<typeof event>[]) {
  let state = reducer(undefined, createAgentRun.pending('q', { message: 'Hi' }));
  state = reducer(state, createAgentRun.fulfilled({ id: 'r1', agentKey: 'chat', conversationId: CHAT, status: 'QUEUED' }, 'q', { message: 'Hi' }));
  for (const item of events) {
    const action = agentAction(item);
    if (action) state = reducer(state, action);
  }
  return state;
}

await test('thinking, the end of the run and the title are not messages', async () => {
  const state = chatAfter(
    event('reasoning_delta', 'The'),
    event('reasoning_delta', ' user'),
    event('reasoning_delta', ' greets me.'),
    event('text_delta', 'Hello! '),
    event('text_delta', "I'm Penny."),
    event('run_completed', { runId: 'r1', stopReason: 'end_turn' }),
    event('title_update', 'Starting a Budget Conversation', '')
  );
  assert.equal(state.messages.length, 2, 'the question and one answer');
  assert.equal(state.messages[1].text, "Hello! I'm Penny.");
  assert.deepEqual(state.messages[1].parts, [
    { type: 'REASONING', content: 'The user greets me.' },
    { type: 'TEXT', content: "Hello! I'm Penny." }
  ]);
  assert.equal(state.chatHistoryById[CHAT].title, 'Starting a Budget Conversation');
});

await test('text and tools keep their order', async () => {
  const state = chatAfter(
    event('text_delta', 'Let me look.'),
    event('tool_call_start', { id: 't1', displayName: 'Finding' }),
    event('tool_call', { id: 't1', displayName: 'Found', summary: '3 payments' }),
    event('reasoning_delta', 'Three.'),
    event('text_delta', 'You made 3.')
  );
  assert.equal(state.messages.length, 2);
  assert.deepEqual(state.messages[1].parts?.map((part) => part.type), ['TEXT', 'TOOL_CALL', 'REASONING', 'TEXT']);
});

await test('an error reads as an error, and unknown events are left out', async () => {
  const state = chatAfter(event('something_new', { a: 1 }), event('error', 'Penny timed out.'));
  assert.equal(state.messages.length, 2);
  assert.equal(state.messages[1].eventName, 'agent::chat::error');
  assert.equal(state.messages[1].text, 'Penny timed out.');
});

finish();
