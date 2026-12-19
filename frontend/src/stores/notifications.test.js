import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { DEFAULT_ALERT_SOUND, SILENT_NOTIFICATION_SOUND, resolveNotificationSound } from '../lib/notificationSounds.js';
import { applyActivitySnapshot } from '../lib/activity.js';

function loadStore(file, name, context) {
  const source = readFileSync(new URL(file, import.meta.url), 'utf8')
    .replace(/^import .*;\r?\n/gm, '')
    .replace(`export const ${name}`, `const ${name}`);
  return runInNewContext(`${source}\n${name}`, {
    defineStore: (_, options) => Object.assign(options.state(), options.actions),
    console,
    ...context,
  });
}

function createHarness() {
  const played = [];
  const storage = new Map();
  let now = 1000;
  const notifications = loadStore('./notifications.js', 'useNotificationStore', {
    DEFAULT_ALERT_SOUND,
    SILENT_NOTIFICATION_SOUND,
    resolveNotificationSound,
    playNotificationSound: id => played.push(id),
    Date: { now: () => now },
    localStorage: {
      getItem: key => storage.get(key),
      setItem: (key, value) => storage.set(key, value),
    },
  });
  return { notifications, played, advance: value => { now += value; } };
}

test('alert preferences preview and persist independently per account', () => {
  const { notifications, played } = createHarness();
  notifications.loadAlertSound('alice');
  assert.equal(DEFAULT_ALERT_SOUND, 'glass');
  assert.equal(notifications.alertSound, DEFAULT_ALERT_SOUND);
  notifications.setAlertSound('confirmation-2');
  assert.deepEqual(played, ['confirmation-2']);
  notifications.loadAlertSound('bob');
  assert.equal(notifications.alertSound, DEFAULT_ALERT_SOUND);
  notifications.setAlertSound('none');
  notifications.loadAlertSound('alice');
  assert.equal(notifications.alertSound, 'confirmation-2');
  notifications.loadAlertSound('bob');
  assert.equal(notifications.alertSound, 'none');
});

test('alert events respect silent mode and timer-specific playback', () => {
  const { notifications, played, advance } = createHarness();
  notifications.handleAlertSound({ message: 'Timer ended', playSound: false });
  assert.deepEqual(played, []);
  notifications.handleAlertSound(JSON.stringify({ message: 'Alert' }));
  assert.deepEqual(played, [DEFAULT_ALERT_SOUND]);
  notifications.playAlertSound();
  assert.equal(played.length, 1);
  advance(1000);
  notifications.handleAlertSound({ message: 'New alert' });
  assert.equal(played.length, 2);
  notifications.alertSound = SILENT_NOTIFICATION_SOUND;
  advance(1000);
  notifications.handleAlertSound({ message: 'Silent alert' });
  assert.equal(played.length, 2);
});

test('new activity completions notify while restored and repeated snapshots stay silent', () => {
  const { notifications, played, advance } = createHarness();
  const activity = loadStore('./activity.js', 'useActivityStore', {
    applyActivitySnapshot,
    useNotificationStore: () => notifications,
    useBrowserTreeStore: () => ({ updatePendingTransfers() {} }),
    useProjectStore: () => ({ activeProject: null }),
  });
  const operation = (operation_id, status) => ({ operation_id, status, project_id: 'project' });
  activity.applySnapshot({ revision: 1, operations: [operation('old', 'completed'), operation('new', 'running')] }, true);
  assert.deepEqual(played, []);
  const completed = { revision: 2, operations: [operation('old', 'completed'), operation('new', 'completed')] };
  activity.applySnapshot(completed);
  assert.deepEqual(played, [DEFAULT_ALERT_SOUND]);
  advance(1000);
  activity.applySnapshot(completed);
  assert.equal(played.length, 1);
  activity.applySnapshot({ revision: 3, operations: [operation('cancelled', 'cancelled')] });
  assert.equal(played.length, 1);
});

test('dashboard alerts sound only for new unread notifications after the first load', async () => {
  const { notifications, played, advance } = createHarness();
  const user = { user: { id: 'alice' } };
  let items = [{ id: 'old', read_at: '' }];
  const dashboard = loadStore('./dashboard.js', 'useDashboardStore', {
    useUserStore: () => user,
    useNotificationStore: () => notifications,
    DashboardService: { GetNotifications: async () => ({ items, unread_count: items.length }) },
  });
  await dashboard.fetchNotifications();
  assert.deepEqual(played, []);
  items = [{ id: 'new', read_at: '' }, ...items];
  await dashboard.fetchNotifications();
  assert.deepEqual(played, [DEFAULT_ALERT_SOUND]);
  advance(1000);
  await dashboard.fetchNotifications();
  assert.equal(played.length, 1);
  user.user = { id: 'bob' };
  items = [{ id: 'other-account', read_at: '' }];
  await dashboard.fetchNotifications();
  assert.equal(played.length, 1);
});
