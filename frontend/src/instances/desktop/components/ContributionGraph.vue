<template>
  <div class="contribution-graph" :class="{ compact }">
    <div v-if="showSummary" class="graph-header">
      {{ $t('components.contributionGraph.activitySummary', { count: totalActivity, projects: projectsCount, studios: studiosCount }) }}
    </div>
    <div class="graph-container">
      <div class="calendar" :class="{ 'with-days': !compact }" :style="{ '--weeks': weeks.length }">
        <div class="months-labels">
          <span v-for="month in monthLabels" :key="month.column" :style="{ gridColumn: month.column }">{{ month.name }}</span>
        </div>
        <div v-if="!compact" class="day-labels">
          <span>{{ $t('components.contributionGraph.mon') }}</span>
          <span>{{ $t('components.contributionGraph.wed') }}</span>
          <span>{{ $t('components.contributionGraph.fri') }}</span>
        </div>
        <div class="weeks-container">
          <div v-for="(week, index) in weeks" :key="index" class="week-column">
            <template v-if="compact">
              <span class="day-cell" :class="getActivityClass(week.count, true)" v-tooltip="weekTooltip(week)" />
            </template>
            <template v-else>
              <span v-for="(day, dayIndex) in week.days" :key="dayIndex" class="day-cell"
                :class="[getActivityClass(day.count), { 'empty-cell': !day.date }]" v-tooltip="day.date ? dayTooltip(day) : ''" />
            </template>
          </div>
        </div>
      </div>
      <div v-if="!compact" class="graph-footer">
        <div class="legend">
          <span class="legend-label">{{ $t('components.contributionGraph.less') }}</span>
          <span v-for="level in LEVELS" :key="level" class="legend-cell" :class="`level-${level}`" />
          <span class="legend-label">{{ $t('components.contributionGraph.more') }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';

const props = defineProps({
  days: { type: Array, default: () => [] },
  projectsCount: { type: Number, default: 0 },
  studiosCount: { type: Number, default: 0 },
  year: { type: Number, default: 0 },
  compact: Boolean,
  showSummary: { type: Boolean, default: true },
});

const { t, locale } = useI18n();
const DAYS_PER_WEEK = 7;
const LEVELS = [0, 1, 2, 3];
const DAY_THRESHOLDS = [2, 5];
const WEEK_THRESHOLDS = [5, 15];

const toDateKey = (date) => {
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
};

const weeks = computed(() => {
  const counts = new Map(props.days.map(day => [day.date, Number(day.count) || 0]));
  const today = new Date();
  const start = props.year ? new Date(props.year, 0, 1) : new Date(today.getFullYear() - 1, today.getMonth(), today.getDate());
  const end = props.year && props.year < today.getFullYear() ? new Date(props.year, 11, 31) : today;
  const cursor = new Date(start);
  cursor.setDate(cursor.getDate() - (cursor.getDay() + DAYS_PER_WEEK - 1) % DAYS_PER_WEEK);
  const result = [];
  while (cursor <= end) {
    const days = [];
    for (let index = 0; index < DAYS_PER_WEEK; index++) {
      const date = cursor >= start && cursor <= end ? new Date(cursor) : null;
      days.push({ date, count: date ? counts.get(toDateKey(date)) || 0 : 0 });
      cursor.setDate(cursor.getDate() + 1);
    }
    result.push({ days, count: days.reduce((total, day) => total + day.count, 0) });
  }
  return result;
});

const totalActivity = computed(() => weeks.value.reduce((total, week) => total + week.count, 0));
const monthLabels = computed(() => {
  const labels = [];
  let previousMonth = null;
  weeks.value.forEach((week, index) => {
    const date = week.days.find(day => day.date)?.date;
    if (!date || date.getMonth() === previousMonth) return;
    previousMonth = date.getMonth();
    labels.push({ column: index + 1, name: date.toLocaleDateString(locale.value, { month: 'short' }) });
  });
  return labels;
});

const getActivityClass = (count, weekly = false) => {
  const [low, medium] = weekly ? WEEK_THRESHOLDS : DAY_THRESHOLDS;
  if (!count) return 'level-0';
  if (count <= low) return 'level-1';
  if (count <= medium) return 'level-2';
  return 'level-3';
};

const formatDate = (date) => date.toLocaleDateString(locale.value, { year: 'numeric', month: 'short', day: 'numeric' });
const dayTooltip = (day) => t('components.contributionGraph.contributionsOn', { count: day.count, date: formatDate(day.date) });
const weekTooltip = (week) => {
  const date = week.days.find(day => day.date)?.date;
  return date ? t('dashboard.contributionsInWeek', { count: week.count, date: formatDate(date) }) : '';
};
</script>

<style scoped>
.contribution-graph {
  width: 100%;
  min-width: 0;
  color: var(--text);
}

.graph-header {
  margin-bottom: 1rem;
  font-size: var(--font-size-compact);
}

.graph-container {
  display: flex;
  flex-direction: column;
  gap: .4rem;
}

.calendar {
  min-width: 0;
}

.calendar.with-days {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  column-gap: .4rem;
}

.with-days .months-labels {
  grid-column: 2;
}

.day-labels {
  display: flex;
  flex-direction: column;
  justify-content: space-evenly;
  padding-bottom: 10px;
  color: var(--text-muted);
  font-size: calc(var(--font-size-interface) - 3px);
}

.months-labels,
.weeks-container {
  display: grid;
  grid-template-columns: repeat(var(--weeks), minmax(0, 1fr));
  gap: 3px;
}

.months-labels {
  margin-bottom: .3rem;
  font-size: calc(var(--font-size-interface) - 3px);
  color: var(--text-muted);
  white-space: nowrap;
}

.week-column {
  display: flex;
  flex-direction: column;
  gap: 3px;
  align-items: center;
  min-width: 0;
}

.day-cell {
  width: 100%;
  max-width: 16px;
  aspect-ratio: 1;
  border-radius: var(--pill-radius);
}

.compact .day-cell {
  max-width: 13px;
}

.empty-cell {
  visibility: hidden;
}

.level-0 {
  background: var(--surface-4);
}

.level-1 {
  background: color-mix(in oklch, var(--accent) 40%, var(--surface-4));
}

.level-2 {
  background: color-mix(in oklch, var(--accent) 75%, var(--surface-4));
}

.level-3 {
  background: var(--accent);
}

.graph-footer,
.legend {
  display: flex;
  gap: .3rem;
  align-items: center;
}

.graph-footer {
  justify-content: space-between;
}

.legend {
  margin-left: auto;
}

.legend-label {
  font-size: calc(var(--font-size-interface) - 3px);
  color: var(--text-muted);
}

.legend-cell {
  width: 10px;
  height: 10px;
  border-radius: var(--pill-radius);
}
</style>
