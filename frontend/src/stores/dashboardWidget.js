import { computed, onScopeDispose, ref, watch } from 'vue';
import { defineStore } from 'pinia';
import { useUserStore } from './users';
import { useNotificationStore } from './notifications';
import { t } from '@/i18n';
import { DASHBOARD_WIDGETS, DEFAULT_FOCUS_MINUTES, DEFAULT_BREAK_MINUTES, MAX_FOCUS_MINUTES, MAX_BREAK_MINUTES } from '@/lib/dashboardWidgets';
import { DEFAULT_NOTIFICATION_SOUND, playNotificationSound, prepareNotificationAudio, resolveNotificationSound } from '@/lib/notificationSounds';

const STORAGE_PREFIX = 'clustta.dashboardWidget.';
const SECONDS_PER_MINUTE = 60;
const TICK_INTERVAL = 1000;

const defaultState = () => ({
  widget: 'message',
  message: '',
  subtext: '',
  focusMinutes: DEFAULT_FOCUS_MINUTES,
  breakMinutes: DEFAULT_BREAK_MINUTES,
  notificationSound: DEFAULT_NOTIFICATION_SOUND,
  phase: 'focus',
  remaining: DEFAULT_FOCUS_MINUTES * SECONDS_PER_MINUTE,
  endsAt: 0,
  completed: 0,
});

const validMinutes = (value, fallback, maximum) => {
  const minutes = Number(value);
  return Number.isInteger(minutes) && minutes >= 1 && minutes <= maximum ? minutes : fallback;
};

export const useDashboardWidgetStore = defineStore('dashboardWidget', () => {
  const users = useUserStore();
  const notifications = useNotificationStore();
  const state = ref(defaultState());
  const now = ref(Date.now());
  const accountKey = computed(() => users.user?.id ? `${STORAGE_PREFIX}${users.user.id}` : '');
  const duration = computed(() => (state.value.phase === 'focus' ? state.value.focusMinutes : state.value.breakMinutes) * SECONDS_PER_MINUTE);
  const running = computed(() => state.value.endsAt > 0);
  const remaining = computed(() => running.value ? Math.max(0, Math.ceil((state.value.endsAt - now.value) / 1000)) : state.value.remaining);
  const progress = computed(() => Math.max(0, Math.min(1, 1 - remaining.value / duration.value)));

  const save = () => {
    if (!accountKey.value) return;
    try {
      localStorage.setItem(accountKey.value, JSON.stringify(state.value));
    } catch (error) {
      console.warn('Unable to save dashboard widget:', error);
    }
  };

  const tick = () => {
    now.value = Date.now();
    if (!running.value || remaining.value > 0) return;
    const wasFocus = state.value.phase === 'focus';
    if (wasFocus) state.value.completed++;
    state.value.phase = wasFocus ? 'break' : 'focus';
    state.value.endsAt = 0;
    state.value.remaining = duration.value;
    save();
    void playNotificationSound(state.value.notificationSound);
    notifications.addNotification(t(wasFocus ? 'dashboardWidgets.focusComplete' : 'dashboardWidgets.breakComplete'),
      t(wasFocus ? 'dashboardWidgets.readyForBreak' : 'dashboardWidgets.readyForFocus'), 'success', false, { playSound: false });
  };

  const load = () => {
    state.value = defaultState();
    if (!accountKey.value) return;
    try {
      const saved = JSON.parse(localStorage.getItem(accountKey.value) || '{}') || {};
      const focusMinutes = validMinutes(saved.focusMinutes, DEFAULT_FOCUS_MINUTES, MAX_FOCUS_MINUTES);
      const breakMinutes = validMinutes(saved.breakMinutes, DEFAULT_BREAK_MINUTES, MAX_BREAK_MINUTES);
      const phase = saved.phase === 'break' ? 'break' : 'focus';
      const maximum = (phase === 'focus' ? focusMinutes : breakMinutes) * SECONDS_PER_MINUTE;
      state.value = {
        widget: DASHBOARD_WIDGETS.includes(saved.widget) ? saved.widget : 'message',
        message: typeof saved.message === 'string' ? saved.message : '',
        subtext: typeof saved.subtext === 'string' ? saved.subtext : '',
        focusMinutes, breakMinutes, phase,
        notificationSound: resolveNotificationSound(saved.notificationSound).id,
        remaining: Number.isFinite(saved.remaining) ? Math.max(0, Math.min(maximum, Math.ceil(saved.remaining))) : maximum,
        endsAt: Number.isFinite(saved.endsAt) && saved.endsAt > 0 ? saved.endsAt : 0,
        completed: Number.isSafeInteger(saved.completed) && saved.completed >= 0 ? saved.completed : 0,
      };
      tick();
    } catch (error) {
      console.warn('Unable to load dashboard widget:', error);
    }
  };

  const configure = (widget, options = {}) => {
    if (!DASHBOARD_WIDGETS.includes(widget)) return;
    const previousDuration = duration.value;
    state.value.widget = widget;
    if (widget === 'message') {
      state.value.message = '';
      state.value.subtext = '';
    }
    if (widget === 'timer') {
      state.value.focusMinutes = validMinutes(options.focusMinutes, state.value.focusMinutes, MAX_FOCUS_MINUTES);
      state.value.breakMinutes = validMinutes(options.breakMinutes, state.value.breakMinutes, MAX_BREAK_MINUTES);
      if (duration.value !== previousDuration) {
        state.value.endsAt = 0;
        state.value.remaining = duration.value;
      }
    }
    save();
  };

  const toggleTimer = () => {
    tick();
    if (running.value) {
      state.value.remaining = remaining.value;
      state.value.endsAt = 0;
    } else {
      void prepareNotificationAudio();
      if (!state.value.remaining) state.value.remaining = duration.value;
      state.value.endsAt = Date.now() + state.value.remaining * 1000;
    }
    tick();
    save();
  };

  const resetTimer = () => {
    state.value.endsAt = 0;
    state.value.remaining = duration.value;
    save();
  };

  const setNotificationSound = (id) => {
    state.value.notificationSound = resolveNotificationSound(id).id;
    save();
    void playNotificationSound(state.value.notificationSound);
  };

  watch(accountKey, load, { immediate: true, flush: 'sync' });
  const ticker = setInterval(tick, TICK_INTERVAL);
  onScopeDispose(() => clearInterval(ticker));

  return { state, now, running, remaining, progress, configure, toggleTimer, resetTimer, setNotificationSound };
});
