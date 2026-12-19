import test from 'node:test';
import assert from 'node:assert/strict';
import { formatDashboardDate, formatFocusTime } from './dashboardWidgets.js';

test('English dashboard dates use the day ordinal before the weekday', () => {
  assert.equal(formatDashboardDate(new Date(2026, 11, 19), 'en'), '19th Saturday');
  assert.equal(formatDashboardDate(new Date(2026, 2, 21), 'en-US'), '21st Saturday');
});

test('dashboard dates respect non-English locale conventions', () => {
  const date = new Date(2026, 11, 19);
  assert.equal(formatDashboardDate(date, 'fr'), new Intl.DateTimeFormat('fr', { day: 'numeric', weekday: 'long' }).format(date));
  assert.equal(formatDashboardDate(date, 'ja'), new Intl.DateTimeFormat('ja', { day: 'numeric', weekday: 'long' }).format(date));
});

test('focus timer formats minutes and seconds', () => {
  assert.equal(formatFocusTime(1500), '25:00');
  assert.equal(formatFocusTime(65), '01:05');
  assert.equal(formatFocusTime(0), '00:00');
});
