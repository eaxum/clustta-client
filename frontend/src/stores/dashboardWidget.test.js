import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { computed, ref, watch } from 'vue';
import * as widgets from '../lib/dashboardWidgets.js';
import { DEFAULT_NOTIFICATION_SOUND, resolveNotificationSound } from '../lib/notificationSounds.js';

const source = readFileSync(new URL('./dashboardWidget.js', import.meta.url), 'utf8')
  .replace(/^import .*;\r?\n/gm, '')
  .replace('export const useDashboardWidgetStore', 'const useDashboardWidgetStore');

function createHarness(saved = {}) {
  const storage = new Map(Object.entries(saved));
  const user = ref({ id: 'alice' });
  const played = [];
  const notifications = [];
  let now = 0;
  let tick;
  const context = {
    ...widgets,
    DEFAULT_NOTIFICATION_SOUND,
    resolveNotificationSound,
    computed, ref, watch,
    defineStore: (_, setup) => setup,
    useUserStore: () => ({ get user() { return user.value; } }),
    useNotificationStore: () => ({ addNotification: (...args) => notifications.push(args) }),
    t: key => key,
    Date: { now: () => now },
    localStorage: {
      getItem: key => storage.get(key),
      setItem: (key, value) => storage.set(key, value),
    },
    setInterval: callback => { tick = callback; },
    onScopeDispose: () => {},
    prepareNotificationAudio: () => {},
    playNotificationSound: id => played.push(id),
    console,
  };
  runInNewContext(`${source}\nthis.store = useDashboardWidgetStore();`, context);
  return {
    store: context.store,
    user,
    played,
    notifications,
    storage,
    advance: milliseconds => { now += milliseconds; tick(); },
  };
}

test('timer completions use the saved sound exactly once for focus and break', () => {
  const h = createHarness();
  h.store.configure('timer', { focusMinutes: 1, breakMinutes: 1 });
  h.store.setNotificationSound('glass');
  assert.deepEqual(h.played, ['glass']);
  h.store.toggleTimer();
  h.advance(60_000);
  h.advance(1000);
  assert.equal(h.store.state.value.phase, 'break');
  h.store.toggleTimer();
  h.advance(60_000);
  h.advance(1000);
  assert.deepEqual(h.played, ['glass', 'glass', 'glass']);
  assert.equal(h.notifications.length, 2);
  assert.ok(h.notifications.every(notification => notification[4].playSound === false));
});

test('sound preferences persist per account and older saves get the default', () => {
  const h = createHarness({ 'clustta.dashboardWidget.alice': JSON.stringify({ widget: 'timer' }) });
  assert.equal(DEFAULT_NOTIFICATION_SOUND, 'confirmation-2');
  assert.equal(h.store.state.value.notificationSound, DEFAULT_NOTIFICATION_SOUND);
  h.store.setNotificationSound('none');
  h.user.value = { id: 'bob' };
  assert.equal(h.store.state.value.notificationSound, DEFAULT_NOTIFICATION_SOUND);
  h.store.setNotificationSound('bong');
  h.user.value = { id: 'alice' };
  assert.equal(h.store.state.value.notificationSound, 'none');
  assert.equal(JSON.parse(h.storage.get('clustta.dashboardWidget.bob')).notificationSound, 'bong');
  assert.equal(resolveNotificationSound('unknown').id, DEFAULT_NOTIFICATION_SOUND);
});
