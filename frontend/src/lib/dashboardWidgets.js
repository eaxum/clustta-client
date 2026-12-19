export const DASHBOARD_WIDGETS = ['message', 'date', 'timer'];
export const DEFAULT_FOCUS_MINUTES = 25;
export const DEFAULT_BREAK_MINUTES = 5;
export const MAX_FOCUS_MINUTES = 120;
export const MAX_BREAK_MINUTES = 60;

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
