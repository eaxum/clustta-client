import assert from 'node:assert/strict';
import test from 'node:test';
import { computeConsecutiveStreak, formatDateKey, STREAK_DOT_COUNT } from './streak.js';

function daysAgoKey(referenceDate, offsetDays) {
  const date = new Date(
    referenceDate.getFullYear(),
    referenceDate.getMonth(),
    referenceDate.getDate() - offsetDays,
  );
  return formatDateKey(date);
}

test('empty or zero-count contribution history yields zero streak', () => {
  const ref = new Date(2026, 11, 17);
  assert.deepEqual(computeConsecutiveStreak([], ref), {
    count: 0,
    activeDots: 0,
    completedToday: false,
    isMilestone: false,
  });

  assert.deepEqual(
    computeConsecutiveStreak([
      { date: daysAgoKey(ref, 0), count: 0 },
      { date: daysAgoKey(ref, 1), count: 0 },
    ], ref),
    {
      count: 0,
      activeDots: 0,
      completedToday: false,
      isMilestone: false,
    },
  );
});

test('counts consecutive days ending today', () => {
  const ref = new Date(2026, 11, 17);
  const days = [
    { date: daysAgoKey(ref, 0), count: 2 },
    { date: daysAgoKey(ref, 1), count: 4 },
    { date: daysAgoKey(ref, 2), count: 1 },
  ];

  assert.deepEqual(computeConsecutiveStreak(days, ref), {
    count: 3,
    activeDots: 3,
    completedToday: true,
    isMilestone: false,
  });
});

test('preserves active streak ending yesterday when today has no activity yet', () => {
  const ref = new Date(2026, 11, 17);
  const days = [
    { date: daysAgoKey(ref, 0), count: 0 },
    { date: daysAgoKey(ref, 1), count: 3 },
    { date: daysAgoKey(ref, 2), count: 2 },
    { date: daysAgoKey(ref, 3), count: 1 },
    { date: daysAgoKey(ref, 4), count: 5 },
  ];

  assert.deepEqual(computeConsecutiveStreak(days, ref), {
    count: 4,
    activeDots: 4,
    completedToday: false,
    isMilestone: false,
  });
});

test('breaks streak when a day is missed', () => {
  const ref = new Date(2026, 11, 17);
  const withToday = [
    { date: daysAgoKey(ref, 0), count: 2 },
    { date: daysAgoKey(ref, 2), count: 5 },
    { date: daysAgoKey(ref, 3), count: 3 },
  ];
  assert.deepEqual(computeConsecutiveStreak(withToday, ref), {
    count: 1,
    activeDots: 1,
    completedToday: true,
    isMilestone: false,
  });

  const withoutToday = [
    { date: daysAgoKey(ref, 2), count: 5 },
    { date: daysAgoKey(ref, 3), count: 3 },
  ];
  assert.deepEqual(computeConsecutiveStreak(withoutToday, ref), {
    count: 0,
    activeDots: 0,
    completedToday: false,
    isMilestone: false,
  });
});

test('caps activeDots at 7 and marks milestone when streak reaches 7 or more days', () => {
  const ref = new Date(2026, 11, 17);
  const days = Array.from({ length: 9 }, (_, index) => ({
    date: daysAgoKey(ref, index),
    count: 1,
  }));

  assert.deepEqual(computeConsecutiveStreak(days, ref), {
    count: 9,
    activeDots: STREAK_DOT_COUNT,
    completedToday: true,
    isMilestone: true,
  });
});
