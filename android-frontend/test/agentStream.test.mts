import assert from 'node:assert/strict';
import { finish, test } from './harness.mts';
import reducer, { cancelAgentRun, clearAgentChat, createAgentRun, fetchAgentConversationMessages, selectAgentConversation } from '../src/features/agent/store/agentSlice.ts';
import { agentAction, isOwnAgentMessage, type WebSocketMessage } from '../src/features/websocket/agentRoom.ts';

const BUDGET = 'b1';
const CHAT = 'c1';
const event = (type: string, message: unknown, id = 'm1', chat = CHAT, runId = 'r1'): WebSocketMessage => ({
  eventName: 'pennywise::agent::chat::stream',
  budgetId: BUDGET,
  roomId: `${BUDGET}:u1:chat/${chat}`,
  data: JSON.stringify({ id, message, type, runId })
});

type State = ReturnType<typeof reducer>;
const receive = (state: State, ...events: WebSocketMessage[]) =>
  events.reduce((next, item) => {
    const action = agentAction(item);
    return action ? reducer(next, action) : next;
  }, state);
const askIn = (state: State, chat: string, runId: string, message: string) => {
  const asked = reducer(state, createAgentRun.pending('q', { message }));
  return reducer(asked, createAgentRun.fulfilled({ id: runId, agentKey: 'chat', conversationId: chat, status: 'QUEUED' }, 'q', { message }));
};
const saved = (state: State, chat: string, messages: { role: 'USER' | 'ASSISTANT'; text: string; runId: string }[]) =>
  reducer(state, fetchAgentConversationMessages.fulfilled({
    conversationId: chat,
    messages: messages.map((message, sequence) => ({
      id: `s${sequence}`, conversationId: chat, sequence, runId: message.runId, role: message.role,
      content: message.text ? [{ type: 'TEXT', content: message.text }] : [], createdAt: '', updatedAt: ''
    }))
  }, 'f', chat));
const texts = (state: State) => state.messages.map((message) => message.text);

/** The chat after "Hi" was sent and these events came in. */
const chatAfter = (...events: WebSocketMessage[]) =>
  receive(askIn(reducer(undefined, { type: 'start' }), CHAT, 'r1', 'Hi'), ...events);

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

await test('Stop ends the answer once, whichever says so first', async () => {
  const arg = { conversationId: CHAT, runId: 'r1' };
  const stopped = (status: 'CANCELLED' | 'COMPLETED') => cancelAgentRun.fulfilled({ status }, 'q', arg);
  const writing = chatAfter(event('text_delta', 'You spent'));
  const told = event('run_cancelled', { runId: 'r1' });
  for (const state of [receive(reducer(writing, stopped('CANCELLED')), told), reducer(receive(writing, told), stopped('CANCELLED'))]) {
    assert.deepEqual(texts(state), ['Hi', 'You spent', 'This answer was stopped.']);
    assert.equal(state.runs[CHAT]?.isActive, false);
  }
  const late = receive(reducer(writing, stopped('CANCELLED')), event('text_delta', ' more'));
  assert.equal(late.messages[1].text, 'You spent', 'words still on their way are left out');
  assert.deepEqual(texts(reducer(writing, stopped('COMPLETED'))), ['Hi', 'You spent'], 'it had just finished');
});

await test('a note goes under the answer and is not part of its text', async () => {
  const state = chatAfter(event('text_delta', 'You have ₹5,200 left.'), event('note', "₹5,200 isn't a figure Penny looked up."));
  assert.equal(state.messages.length, 2);
  assert.equal(state.messages[1].text, 'You have ₹5,200 left.');
  assert.deepEqual(state.messages[1].parts?.map((part) => part.type), ['TEXT', 'NOTE']);
});

await test('a tool with nothing to add still finishes', async () => {
  const start = event('tool_call_start', { id: 't1', displayName: 'Checking' });
  assert.equal(chatAfter(start).messages[1].parts?.[0].isPending, true);
  const parts = chatAfter(start, event('tool_call', { id: 't1', displayName: 'Checked', summary: '' })).messages[1].parts;
  assert.equal(parts?.length, 1);
  assert.equal(parts?.[0].isPending, false);
});

await test('an error reads as an error, and unknown events are left out', async () => {
  const state = chatAfter(event('something_new', { a: 1 }), event('error', 'Penny timed out.'));
  assert.equal(state.messages.length, 2);
  assert.equal(state.messages[1].eventName, 'agent::chat::error');
  assert.equal(state.messages[1].text, 'Penny timed out.');
});

await test('two chats are answered at once, each in its own', async () => {
  let state = askIn(reducer(chatAfter(event('text_delta', 'One, ')), clearAgentChat()), 'c2', 'r2', 'Second?');
  state = receive(state, event('text_delta', 'two', 'm2', 'c2', 'r2'), event('text_delta', 'and more.'), event('text_delta', '!', 'm2', 'c2', 'r2'));
  assert.deepEqual(texts(state), ['Second?', 'two!']);

  // Opened again before its answer is saved: nothing that came in is lost.
  state = saved(reducer(state, selectAgentConversation(CHAT)), CHAT, [
    { role: 'USER', text: 'Hi', runId: 'r1' }, { role: 'ASSISTANT', text: '', runId: 'r1' }
  ]);
  assert.deepEqual(texts(state), ['Hi', 'One, and more.']);
  state = receive(state, event('text_delta', ' Done.'), event('run_completed', { runId: 'r1' }));
  assert.deepEqual(texts(state), ['Hi', 'One, and more. Done.']);
  assert.equal(state.runs[CHAT].isActive, false);
  assert.equal(state.runs.c2.isActive, true);
});

await test('a saved answer replaces the streamed one, and late words do not repeat it', async () => {
  let state = saved(chatAfter(event('text_delta', 'Half')), CHAT, [
    { role: 'USER', text: 'Hi', runId: 'r1' }, { role: 'ASSISTANT', text: 'Half and half.', runId: 'r1' }
  ]);
  state = receive(state, event('text_delta', ' and half.'));
  assert.deepEqual(texts(state), ['Hi', 'Half and half.']);
});

await test('an answer that failed in another chat still says so there', async () => {
  let state = receive(reducer(chatAfter(), clearAgentChat()), event('error', 'Penny timed out.'));
  assert.deepEqual(texts(state), []);
  state = saved(reducer(state, selectAgentConversation(CHAT)), CHAT, [{ role: 'USER', text: 'Hi', runId: 'r1' }]);
  assert.deepEqual(texts(state), ['Hi', 'Penny timed out.']);
});

await test("only the user's own chats are heard", async () => {
  assert.equal(isOwnAgentMessage(event('text_delta', 'x'), BUDGET, 'u1'), true);
  assert.equal(isOwnAgentMessage(event('text_delta', 'x'), BUDGET, 'u2'), false);
  assert.equal(isOwnAgentMessage(event('text_delta', 'x'), 'b2', 'u1'), false);
});

finish();
