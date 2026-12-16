<template>
  <div class="contribution-graph">
    <div class="graph-header">
      <span class="activity-count">{{ $t('components.contributionGraph.activitySummary', { count: totalActivity, projects: projectsCount, studios: studiosCount }) }}</span>
    </div>
    
    <div class="graph-container">
      <div class="months-labels">
        <span v-for="month in visibleMonths" :key="month" class="month-label">
          {{ month }}
        </span>
      </div>
      
      <div class="graph-grid">
        <div class="days-labels">
          <span class="day-label">{{ $t('components.contributionGraph.mon') }}</span>
          <span class="day-label">{{ $t('components.contributionGraph.wed') }}</span>
          <span class="day-label">{{ $t('components.contributionGraph.fri') }}</span>
        </div>
        
        <div class="weeks-container">
          <div v-for="(week, weekIndex) in weeks" :key="weekIndex" class="week-column">
            <div
              v-for="(day, dayIndex) in week"
              :key="dayIndex"
              class="day-cell"
              :class="getActivityClass(day.count)"
              :title="getTooltip(day)"
            ></div>
          </div>
        </div>
      </div>
      
      <div class="legend">
        <span class="legend-label">{{ $t('components.contributionGraph.less') }}</span>
        <div class="legend-cell level-0"></div>
        <div class="legend-cell level-1"></div>
        <div class="legend-cell level-2"></div>
        <div class="legend-cell level-3"></div>
        <span class="legend-label">{{ $t('components.contributionGraph.more') }}</span>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue';
import { useI18n } from 'vue-i18n';

const props = defineProps({
  days: {
    type: Array,
    default: () => [],
  },
  projectsCount: {
    type: Number,
    default: 0,
  },
  studiosCount: {
    type: Number,
    default: 0,
  },
  year: {
    type: Number,
    default: 0,
  },
});

const { t } = useI18n();

const weeks = ref([]);
const totalActivity = ref(0);

const visibleMonths = computed(() => [
  t('components.contributionGraph.jan'), t('components.contributionGraph.feb'),
  t('components.contributionGraph.mar'), t('components.contributionGraph.apr'),
  t('components.contributionGraph.may'), t('components.contributionGraph.jun'),
  t('components.contributionGraph.jul'), t('components.contributionGraph.aug'),
  t('components.contributionGraph.sep'), t('components.contributionGraph.oct'),
  t('components.contributionGraph.nov'), t('components.contributionGraph.dec')
]);

const toDateKey = (date) => {
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
};

// Build calendar heatmap grid from provided daily contribution counts (or empty 0-count scaffold).
const generateContributionData = () => {
  const countsByDate = new Map();
  for (const entry of props.days || []) {
    if (entry?.date) {
      countsByDate.set(entry.date, Number(entry.count) || 0);
    }
  }

  const weeksData = [];
  const today = new Date();
  const hasSpecificYear = props.year > 0;
  const startDate = hasSpecificYear
    ? new Date(props.year, 0, 1)
    : new Date(today.getFullYear() - 1, today.getMonth(), today.getDate());
  const endDate = hasSpecificYear && props.year < today.getFullYear()
    ? new Date(props.year, 11, 31)
    : today;

  const currentDate = new Date(startDate);
  let week = [];
  let total = 0;

  const dayOfWeek = currentDate.getDay();
  const diff = dayOfWeek === 0 ? 6 : dayOfWeek - 1;
  currentDate.setDate(currentDate.getDate() - diff);

  while (currentDate <= endDate) {
    const key = toDateKey(currentDate);
    const count = countsByDate.get(key) || 0;
    total += count;

    week.push({
      date: new Date(currentDate),
      count,
    });

    if (week.length === 7) {
      weeksData.push(week);
      week = [];
    }

    currentDate.setDate(currentDate.getDate() + 1);
  }

  if (week.length > 0) {
    while (week.length < 7) {
      week.push({ date: null, count: 0 });
    }
    weeksData.push(week);
  }

  weeks.value = weeksData;
  totalActivity.value = total;
};

const getActivityClass = (count) => {
  if (count === 0) return 'level-0';
  if (count <= 2) return 'level-1';
  if (count <= 5) return 'level-2';
  return 'level-3';
};

const getTooltip = (day) => {
  if (!day.date) return '';
  const dateStr = day.date.toLocaleDateString('en-US', { 
    year: 'numeric', 
    month: 'short', 
    day: 'numeric' 
  });
  return t('components.contributionGraph.contributionsOn', { count: day.count, date: dateStr });
};

watch(() => [props.days, props.year], generateContributionData, { deep: true });

onMounted(() => {
  generateContributionData();
});
</script>

<style scoped>
.contribution-graph {
  width: 100%;
  color: var(--text);
}

.graph-header {
  margin-bottom: 1rem;
}

.activity-count {
  font-size: 0.875rem;
  color: var(--text);
  opacity: 7;
}

.graph-container {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  overflow-x: auto;
  padding: 0.5rem 0;
}

.months-labels {
  display: flex;
  gap: 0.25rem;
  margin-left: 30px;
  margin-bottom: 0.25rem;
}

.month-label {
  font-size: 0.75rem;
  color: var(--text);
  opacity: .6;
  min-width: 60px;
  text-align: left;
}

.graph-grid {
  display: flex;
  gap: 0.5rem;
}

.days-labels {
  display: flex;
  flex-direction: column;
  justify-content: space-around;
  gap: 4px;
  padding-right: 0.5rem;
}

.day-label {
  font-size: 0.75rem;
  color: var(--text);
  opacity: .6;
  height: 12px;
  display: flex;
  align-items: center;
}

.weeks-container {
  display: flex;
  gap: 4px;
  flex: 1;
}

.week-column {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.day-cell {
  width: 12px;
  height: 12px;
  border-radius: 50%;
  cursor: pointer;
  transition: transform 0.1s;
}

.day-cell:hover {
  transform: scale(1.2);
}

.day-cell.level-0 {
  background-color: var(--surface-4);
}

.day-cell.level-1 {
  background-color: #9be9a8;
}

.day-cell.level-2 {
  background-color: #40c463;
}

.day-cell.level-3 {
  background-color: #216e39;
}

.legend {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-top: 0.5rem;
  justify-content: flex-end;
}

.legend-label {
  font-size: 0.75rem;
  color: var(--text);
  opacity: .6;
}

.legend-cell {
  width: 12px;
  height: 12px;
  border-radius: 50%;
}

/* Scrollbar styling */
.graph-container::-webkit-scrollbar {
  height: 6px;
}

.graph-container::-webkit-scrollbar-thumb {
  background-color: var(--surface-4);
  border-radius: var(--tiny-radius);
}

.graph-container::-webkit-scrollbar-track {
  background-color: var(--surface-2);
  border-radius: var(--tiny-radius);
}
</style>
