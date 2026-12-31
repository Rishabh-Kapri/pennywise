import { expect, test, type WebSocketRoute } from '@playwright/test';
import { demo } from './support';

// Two answers arrive mixed together, as the server would send them, to the rooms the page asked for.
test('a chat can be left while Penny answers, and each answer lands in its own', async ({ page }) => {
  await demo(page);
  const rooms = new Map<string, WebSocketRoute>();
  await page.routeWebSocket(/\/ws\?/, (socket) => {
    socket.onMessage((raw) => rooms.set(JSON.parse(String(raw)).roomId, socket));
  });
  const send = async (chat: string, type: string, message: unknown) => {
    const room = () => [...rooms.keys()].find((id) => id.endsWith(`:chat/${chat}`));
    await expect.poll(room, `the page follows chat ${chat}`).toBeTruthy();
    const roomId = room()!;
    rooms.get(roomId)!.send(JSON.stringify({
      eventName: 'pennywise::agent::chat::stream', budgetId: roomId.split(':')[0], roomId,
      data: JSON.stringify({ id: `m-${chat}`, runId: `r-${chat}`, type, message }),
    }));
  };

  const question = { c1: 'How much on food?', c2: 'Any bills due?' };
  const chats = ['c1', 'c2'] as const;
  let asked = 0;
  await page.route('**/api/agent/models', (route) => route.fulfill({ json: [{ provider: 'ollama', name: 'local', isDefault: true }] }));
  await page.route('**/api/agent/conversations', (route) =>
    route.fulfill({ json: chats.slice(0, asked).map((id) => ({ id, title: question[id] })) }));
  await page.route('**/api/agent/conversations/*/usage', (route) => route.fulfill({ json: { total: { calls: 0 }, runs: {} } }));
  // The question is saved from the start, the answer only once it's whole.
  await page.route('**/api/agent/conversations/*/messages', (route) => {
    const id = route.request().url().split('/').at(-2) as 'c1' | 'c2';
    return route.fulfill({ json: [
      { id: `q-${id}`, role: 'USER', runId: `r-${id}`, content: [{ type: 'TEXT', content: question[id] }] },
      { id: `m-${id}`, role: 'ASSISTANT', runId: `r-${id}`, content: [] },
    ] });
  });
  await page.route('**/api/agent/runs/*', (route) => route.fulfill({ json: { status: 'RUNNING' } }));
  await page.route('**/api/agent/runs', (route) => {
    const id = chats[asked++];
    return route.fulfill({ json: { id: `r-${id}`, conversationId: id, status: 'QUEUED' } });
  });

  await page.goto('/dashboard');
  await page.getByRole('button', { name: 'Ask Penny' }).click();
  const chat = page.locator('#agent-chat-panel');
  const box = chat.getByRole('textbox');
  const ask = async (text: string) => {
    await box.fill(text);
    await box.press('Enter');
  };
  const newChat = chat.getByRole('button', { name: 'Start new chat' });

  await ask(question.c1);
  await send('c1', 'text_delta', 'You spent ');
  await expect(chat.getByText('You spent')).toBeVisible();
  await expect(newChat).toBeEnabled();
  await newChat.click();
  await expect(chat.getByText('You spent')).toHaveCount(0);

  await ask(question.c2);
  await send('c2', 'text_delta', 'Rent is ');
  await send('c1', 'tool_call', { id: 't1', name: 'summarize_money', displayName: 'Added up money' });
  await send('c1', 'text_delta', '₹4,200 on food.');
  await send('c2', 'text_delta', 'due on Friday.');
  await expect(chat.getByText('Rent is due on Friday.')).toBeVisible();
  await expect(chat.getByText('₹4,200')).toHaveCount(0);

  await chat.getByRole('button', { name: 'Open chat history' }).click();
  await expect(chat.getByRole('menuitem').filter({ hasText: 'Answering…' })).toHaveCount(2);
  await expect(chat.getByRole('button', { name: `Delete ${question.c1}` })).toBeDisabled();
  await page.screenshot({ path: 'test-results/chat-switching.png' });
  await send('c2', 'run_completed', {});
  await expect(chat.getByRole('menuitem').filter({ hasText: 'Answering…' })).toHaveCount(1);

  await chat.getByRole('menuitem', { name: question.c1 }).click();
  await expect(chat.getByText('₹4,200 on food.')).toBeVisible();
  await expect(chat.getByText('You spent')).toBeVisible();
  await expect(chat.getByText('Rent is')).toHaveCount(0);
  await expect(chat.getByRole('button', { name: 'Stop' })).toBeVisible();
  await send('c1', 'note', "₹4,200 isn't a figure Penny looked up.");
  await expect(chat.getByRole('note')).toHaveText("₹4,200 isn't a figure Penny looked up.");
  await page.screenshot({ path: 'test-results/chat-note.png' });
  await send('c1', 'run_completed', {});
  await expect(chat.getByRole('button', { name: 'Stop' })).toHaveCount(0);
  await expect(chat.getByText('Finished')).toBeVisible();
});
