<template>
  <div class="extension-skeleton-list" role="status" aria-busy="true">
    <div v-for="row in 2" :key="row" class="extension-skeleton-row" aria-hidden="true">
      <div class="extension-skeleton-block extension-skeleton-icon"></div>
      <div class="extension-skeleton-copy">
        <div class="extension-skeleton-block extension-skeleton-title"></div>
        <div class="extension-skeleton-block extension-skeleton-description"></div>
      </div>
      <div
        class="extension-skeleton-block extension-skeleton-action"
        :class="{ 'extension-skeleton-toggle': variant === 'installed' }"
      ></div>
    </div>
  </div>
</template>

<script setup>
defineProps({
  variant: {
    type: String,
    default: 'installed',
  },
});
</script>

<style scoped>
.extension-skeleton-list {
  display: grid;
  gap: .4rem;
  width: 100%;
  padding: .45rem 1rem;
  box-sizing: border-box;
}

.extension-skeleton-row {
  display: flex;
  align-items: center;
  gap: .65rem;
  min-height: 54px;
  padding: .5rem .65rem;
  box-sizing: border-box;
  border: 1px solid var(--border);
  border-radius: var(--large-radius);
  background-color: var(--surface-2);
}

.extension-skeleton-block {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
  animation: extension-skeleton-pulse 2s ease-in-out infinite alternate;
}

.extension-skeleton-icon {
  flex: 0 0 24px;
  height: 24px;
}

.extension-skeleton-copy {
  display: flex;
  flex: 1;
  min-width: 0;
  flex-direction: column;
  gap: .35rem;
}

.extension-skeleton-title {
  width: 40%;
  height: 14px;
}

.extension-skeleton-description {
  width: 75%;
  height: 10px;
}

.extension-skeleton-action {
  flex: 0 0 72px;
  height: 26px;
}

.extension-skeleton-toggle {
  flex-basis: 36px;
  height: 20px;
  border-radius: var(--pill-radius);
}

@keyframes extension-skeleton-pulse {
  from { opacity: .65; }
  to { opacity: 1; }
}

@media (prefers-reduced-motion: reduce) {
  .extension-skeleton-block {
    animation: none;
  }
}
</style>
