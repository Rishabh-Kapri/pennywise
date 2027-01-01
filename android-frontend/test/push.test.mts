import assert from 'node:assert/strict';
import { registerHooks } from 'node:module';
import { finish, test } from './harness.mts';

// The real registration code, with stand-ins for the phone and the network.
const modules = new Map([
  ['expo-device', 'export const isDevice = true'],
  ['react-native', 'export const Platform = { OS: "android" }'],
  ['expo-constants', 'export default { expoConfig: { extra: { eas: { projectId: "demo" } } } }'],
  ['../../utils/api', 'export const apiClient = globalThis.demo.api'],
  [
    'expo-notifications',
    `
    export const AndroidImportance = {HIGH: 4, DEFAULT: 3};
    export const setNotificationHandler = h => globalThis.demo.handler = h;
    export const getPermissionsAsync = async () => ({status: globalThis.demo.permission});
    export const requestPermissionsAsync = getPermissionsAsync;
    export const setNotificationChannelAsync = async (id, cfg) => globalThis.demo.channels.set(id, cfg.importance);
    export const getExpoPushTokenAsync = async () => globalThis.demo.token();
  `,
  ],
]);
registerHooks({
  resolve(id, ctx, next) {
    if (ctx.parentURL?.endsWith('/notifications/push.ts') && modules.has(id)) {
      return { url: 'data:text/javascript,' + encodeURIComponent(modules.get(id)!), shortCircuit: true };
    }
    return next(id, ctx);
  },
});
const calls: unknown[] = [];
const token = 'demo[one+two]';
const demo = {
  api: {
    scope: { session: 1 },
    post: async (...args: unknown[]) => calls.push(['POST', ...args]),
    delete: async (...args: unknown[]) => calls.push(['DELETE', ...args]),
  },
  channels: new Map(),
  permission: 'denied',
  token: () => ({ data: token }),
  handler: null as any,
};
Object.assign(globalThis, { demo });
const push = await import('../src/features/notifications/push.ts');

await test('without permission nothing is registered', async () => {
  await push.registerDevicePushToken();
  assert.deepEqual(calls, []);
});

await test('registers once, with its channels and a banner while open', async () => {
  demo.permission = 'granted';
  await push.registerDevicePushToken();
  await push.registerDevicePushToken();
  assert.deepEqual(calls, [['POST', 'devices/push-token', { expoPushToken: token, platform: 'android' }]]);
  assert.deepEqual(
    [...demo.channels],
    [
      ['default', 4],
      ['reminders', 3],
    ],
  );
  assert.equal((await demo.handler.handleNotification()).shouldShowBanner, true);
});

await test('signing out removes the saved token, and it can register again', async () => {
  await push.unregisterDevicePushToken();
  assert.deepEqual(calls[1], ['DELETE', 'devices/push-token?expoPushToken=' + encodeURIComponent(token)]);
  await push.registerDevicePushToken();
  assert.deepEqual(calls[2], calls[0]);
});

await test('a session that changes while the token is fetched is not registered', async () => {
  push.resetDevicePushToken();
  demo.token = () => {
    demo.api.scope.session++;
    return { data: token };
  };
  await push.registerDevicePushToken();
  assert.equal(calls.length, 3);
});

finish();
