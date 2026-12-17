<template>
  <div class="contribution-streak">
    <div class="streak-summary">
      <span class="streak-title">{{ $t('dashboard.contributions') }}</span>
      <span class="streak-count" :class="{ 'is-active': streak.count > 0 }">
        {{ streakLabel }}
      </span>
    </div>

    <div
      class="streak-timeline"
      role="img"
      :aria-label="streakLabel"
    >
      <template v-for="dotIndex in STREAK_DOT_COUNT" :key="dotIndex">
        <div
          v-if="dotIndex > 1"
          class="streak-connector"
          :class="{ 'is-active': isConnectorActive(dotIndex - 1) }"
          :style="connectorStyle(dotIndex - 1)"
        ></div>
        <div
          class="streak-dot"
          :class="{
            'is-active': isDotActive(dotIndex - 1),
            'is-milestone': dotIndex === STREAK_DOT_COUNT && streak.isMilestone,
            'is-final-dot': dotIndex === STREAK_DOT_COUNT,
          }"
          :style="dotStyle(dotIndex - 1)"
        >
          <svg
            v-if="dotIndex === STREAK_DOT_COUNT"
            class="streak-star-icon"
            viewBox="0 0 16 16"
            aria-hidden="true"
          >
            <path
              d="M8 1.4l1.94 3.93 4.34.63-3.14 3.06.74 4.32L8 11.3l-3.88 2.04.74-4.32L1.72 5.96l4.34-.63L8 1.4z"
              fill="currentColor"
            />
          </svg>
        </div>
      </template>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { computeConsecutiveStreak, STREAK_DOT_COUNT } from '@/lib/streak';

const STREAK_DOT_COLORS = [
  '#9be9a8',
  '#7be090',
  '#5bd379',
  '#40c463',
  '#33a753',
  '#298a45',
  '#216e39',
];

const props = defineProps({
  days: {
    type: Array,
    default: () => [],
  },
});

const { t } = useI18n();

const streak = computed(() => computeConsecutiveStreak(props.days));

const streakLabel = computed(() => (
  streak.value.count > 0
    ? t('dashboard.streakDays', { count: streak.value.count })
    : t('dashboard.noStreak')
));

const isDotActive = (zeroBasedIndex) => zeroBasedIndex < streak.value.activeDots;

const isConnectorActive = (segmentIndex) => segmentIndex < streak.value.activeDots;

const dotStyle = (zeroBasedIndex) => {
  if (!isDotActive(zeroBasedIndex)) return undefined;
  const color = STREAK_DOT_COLORS[zeroBasedIndex] || STREAK_DOT_COLORS[STREAK_DOT_COLORS.length - 1];
  return {
    backgroundColor: color,
    borderColor: color,
  };
};

const connectorStyle = (segmentIndex) => {
  if (!isConnectorActive(segmentIndex)) return undefined;
  const startColor = STREAK_DOT_COLORS[segmentIndex - 1] || STREAK_DOT_COLORS[0];
  const endColor = STREAK_DOT_COLORS[segmentIndex] || STREAK_DOT_COLORS[STREAK_DOT_COLORS.length - 1];
  return {
    background: `linear-gradient(90deg, ${startColor}, ${endColor})`,
  };
};
</script>

<style scoped>
.contribution-streak {
  width: 100%;
  height: 100%;
  display: flex;
  align-items: center;
  gap: 1.25rem;
  min-width: 0;
}

.streak-summary {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  gap: 0.1rem;
  flex-shrink: 0;
  line-height: 1.2;
}

.streak-title {
  font-size: var(--font-size-emphasis);
  font-weight: 600;
  color: var(--text);
}

.streak-count {
  font-size: var(--font-size-compact);
  color: var(--text-muted);
  white-space: nowrap;
}

.streak-count.is-active {
  color: var(--text);
  font-weight: 500;
}

.streak-timeline {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
}

.streak-connector {
  flex: 1;
  height: 3px;
  min-width: 12px;
  background-color: var(--surface-3);
  border-radius: 999px;
  transition: background 0.2s ease;
}

.streak-dot {
  width: 14px;
  height: 14px;
  border-radius: 50%;
  flex-shrink: 0;
  background-color: var(--surface-4);
  border: 1px solid var(--surface-4);
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-muted);
  transition: transform 0.2s ease, background-color 0.2s ease, box-shadow 0.2s ease;
}

.streak-dot.is-final-dot {
  width: 20px;
  height: 20px;
}

.streak-dot.is-active {
  box-shadow: 0 0 0 2px rgba(64, 196, 99, 0.16);
}

.streak-dot.is-milestone {
  color: #ffffff;
  box-shadow: 0 0 0 3px rgba(64, 196, 99, 0.28);
}

.streak-star-icon {
  width: 11px;
  height: 11px;
  display: block;
}

@media (max-width: 640px) {
  .streak-count {
    display: none;
  }
}
</style>
