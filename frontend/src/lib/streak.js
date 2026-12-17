export const STREAK_DOT_COUNT = 7;

export function formatDateKey(date) {
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

export function computeConsecutiveStreak(days, referenceDate = new Date()) {
  const countsByDate = new Map();
  for (const entry of days || []) {
    if (!entry?.date) continue;
    const count = Number(entry.count) || 0;
    countsByDate.set(entry.date, (countsByDate.get(entry.date) || 0) + count);
  }

  const cursor = new Date(
    referenceDate.getFullYear(),
    referenceDate.getMonth(),
    referenceDate.getDate(),
  );
  const todayCount = countsByDate.get(formatDateKey(cursor)) || 0;
  const completedToday = todayCount > 0;

  if (!completedToday) {
    // Allow an active streak from yesterday to stay intact until today ends.
    cursor.setDate(cursor.getDate() - 1);
    if ((countsByDate.get(formatDateKey(cursor)) || 0) <= 0) {
      return {
        count: 0,
        activeDots: 0,
        completedToday: false,
        isMilestone: false,
      };
    }
  }

  let count = 0;
  while ((countsByDate.get(formatDateKey(cursor)) || 0) > 0) {
    count += 1;
    cursor.setDate(cursor.getDate() - 1);
  }

  return {
    count,
    activeDots: Math.min(count, STREAK_DOT_COUNT),
    completedToday,
    isMilestone: count >= STREAK_DOT_COUNT,
  };
}
