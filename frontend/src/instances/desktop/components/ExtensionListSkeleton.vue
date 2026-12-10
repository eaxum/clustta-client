<template>
  <div class="extension-skeleton-list" role="status" aria-busy="true">
    <template v-for="(row, index) in skeletonRows" :key="index">
      <div
        class="extension-skeleton-row"
        aria-hidden="true"
        :style="{
          animationDelay: `${index * ROW_ANIMATION_DELAY_SECONDS}s`,
          animationDuration: `${animationDuration}s`,
        }"
      >
        <div class="extension-skeleton-icon"></div>

        <div class="extension-skeleton-copy">
          <div class="extension-skeleton-title-row">
            <div class="extension-skeleton-title" :style="{ width: row.titleWidth }"></div>
            <div v-if="variant === 'installed'" class="extension-skeleton-badge"></div>
          </div>
          <div class="extension-skeleton-description" :style="{ width: row.descriptionWidth }"></div>
          <div class="extension-skeleton-meta"></div>
        </div>

        <div class="extension-skeleton-action">
          <div v-if="variant === 'installed'" class="extension-skeleton-toggle"></div>
          <div v-else class="extension-skeleton-button"></div>
        </div>
      </div>

      <div v-if="index < skeletonRows.length - 1" class="extension-skeleton-divider"></div>
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue';

const DEFAULT_SKELETON_COUNT = 5;
const ROW_ANIMATION_DELAY_SECONDS = 0.2;
const BASE_ANIMATION_DURATION_SECONDS = 3;
const TITLE_WIDTHS = ['28%', '36%', '24%', '32%', '30%'];
const DESCRIPTION_WIDTHS = ['62%', '74%', '55%', '68%', '60%'];

const props = defineProps({
  count: {
    type: Number,
    default: DEFAULT_SKELETON_COUNT,
  },
  variant: {
    type: String,
    default: 'installed',
  },
});

const skeletonRows = computed(() => Array.from(
  { length: Math.max(1, props.count) },
  (_, index) => ({
    titleWidth: TITLE_WIDTHS[index % TITLE_WIDTHS.length],
    descriptionWidth: DESCRIPTION_WIDTHS[index % DESCRIPTION_WIDTHS.length],
  }),
));

const animationDuration = computed(() => Math.max(
  BASE_ANIMATION_DURATION_SECONDS,
  (skeletonRows.value.length + 1) * ROW_ANIMATION_DELAY_SECONDS,
));
</script>

<style scoped>
.extension-skeleton-list {
  display: flex;
  flex-direction: column;
  width: 100%;
  box-sizing: border-box;
}

.extension-skeleton-row {
  display: flex;
  align-items: center;
  gap: .65rem;
  min-height: 54px;
  padding: .45rem 1rem;
  box-sizing: border-box;
  opacity: 0;
  animation: fadeInFadeOut infinite ease-in-out;
}

.extension-skeleton-icon {
  flex: 0 0 20px;
  width: 20px;
  height: 20px;
  border-radius: var(--small-radius);
  background-color: var(--surface-3);
}

.extension-skeleton-copy {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  gap: .35rem;
}

.extension-skeleton-title-row {
  display: flex;
  align-items: center;
  gap: .45rem;
}

.extension-skeleton-title {
  height: 14px;
  border-radius: var(--small-radius);
  background-color: var(--surface-3);
}

.extension-skeleton-badge {
  width: 64px;
  height: 16px;
  border-radius: var(--small-radius);
  background-color: var(--surface-3);
}

.extension-skeleton-description {
  height: 11px;
  border-radius: var(--small-radius);
  background-color: var(--surface-3);
}

.extension-skeleton-meta {
  width: 120px;
  height: 9px;
  border-radius: var(--small-radius);
  background-color: var(--surface-3);
}

.extension-skeleton-action {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: flex-end;
  min-width: 150px;
}

.extension-skeleton-toggle {
  width: 36px;
  height: 20px;
  border-radius: var(--normal-radius);
  background-color: var(--surface-3);
}

.extension-skeleton-button {
  width: 78px;
  height: 28px;
  border-radius: var(--normal-radius);
  background-color: var(--surface-3);
}

.extension-skeleton-divider {
  width: auto;
  margin: 0 1rem;
  border-bottom: var(--transparent-line);
}

@media (max-width: 680px) {
  .extension-skeleton-row {
    align-items: flex-start;
    flex-wrap: wrap;
  }

  .extension-skeleton-action {
    width: 100%;
    padding-left: 1.8rem;
  }
}

@keyframes fadeInFadeOut {
  from {
    opacity: 0;
  }
  20% {
    opacity: 1;
  }
  70% {
    opacity: 1;
  }
  80% {
    opacity: 0;
  }
  to {
    opacity: 0;
  }
}
</style>
