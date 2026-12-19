export const DASHBOARD_WIDGETS = ['message', 'date', 'timer'];
export const DEFAULT_FOCUS_MINUTES = 25;
export const DEFAULT_BREAK_MINUTES = 5;
export const MAX_FOCUS_MINUTES = 120;
export const MAX_BREAK_MINUTES = 60;
export const FOCUS_TIMER_PRESETS = [
  { id: 'classic', labelKey: 'dashboardWidgets.presetClassic', focusMinutes: 25, breakMinutes: 5 },
  { id: 'deepWork', labelKey: 'dashboardWidgets.presetDeepWork', focusMinutes: 50, breakMinutes: 10 },
  { id: 'shortSprint', labelKey: 'dashboardWidgets.presetShortSprint', focusMinutes: 15, breakMinutes: 3 },
  { id: 'custom', labelKey: 'dashboardWidgets.presetCustom', focusMinutes: null, breakMinutes: null },
];

export function findFocusPresetIndex(focusMinutes, breakMinutes) {
  const index = FOCUS_TIMER_PRESETS.findIndex(
    (preset) => preset.focusMinutes === focusMinutes && preset.breakMinutes === breakMinutes,
  );
  return index >= 0 ? index : FOCUS_TIMER_PRESETS.length - 1;
}

export function formatDashboardDate(date, locale) {
  if (locale?.split('-')[0] !== 'en') {
    return new Intl.DateTimeFormat(locale, { day: 'numeric', weekday: 'long' }).format(date);
  }
  const suffixes = { one: 'st', two: 'nd', few: 'rd', other: 'th' };
  const suffix = suffixes[new Intl.PluralRules(locale, { type: 'ordinal' }).select(date.getDate())];
  const weekday = new Intl.DateTimeFormat(locale, { weekday: 'long' }).format(date);
  return `${date.getDate()}${suffix} ${weekday}`;
}

export function formatFocusTime(seconds) {
  const minutes = Math.floor(seconds / 60);
  const remainder = seconds % 60;
  return `${String(minutes).padStart(2, '0')}:${String(remainder).padStart(2, '0')}`;
}
