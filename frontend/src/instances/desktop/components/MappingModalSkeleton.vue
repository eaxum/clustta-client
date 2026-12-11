<template>
  <div class="mapping-skeleton" role="status">
    <span class="mapping-skeleton-status">{{ $t('common.loading') }}</span>

    <div v-if="directory" class="mapping-skeleton-stack" aria-hidden="true">
      <div class="mapping-skeleton-pair mapping-skeleton-animated">
        <div v-for="field in 2" :key="field" class="mapping-skeleton-stack">
          <div class="mapping-skeleton-block mapping-skeleton-label"></div>
          <div class="mapping-skeleton-block mapping-skeleton-field"></div>
        </div>
      </div>
      <div class="mapping-skeleton-block mapping-skeleton-label mapping-skeleton-animated"
        style="animation-delay: 200ms"></div>
      <div v-for="row in 2" :key="row" class="mapping-skeleton-panel mapping-skeleton-template mapping-skeleton-animated"
        :style="{ animationDelay: `${(row + 1) * 200}ms` }">
        <div class="mapping-skeleton-block mapping-skeleton-label"></div>
        <div class="mapping-skeleton-block mapping-skeleton-field"></div>
        <div class="mapping-skeleton-block mapping-skeleton-label mapping-skeleton-preview"></div>
      </div>
    </div>

    <div v-else class="mapping-skeleton-stack" aria-hidden="true">
      <div class="mapping-skeleton-intro">
        <div class="mapping-skeleton-stack">
          <div class="mapping-skeleton-block mapping-skeleton-label"></div>
          <div class="mapping-skeleton-block mapping-skeleton-label"></div>
        </div>
        <div class="mapping-skeleton-block mapping-skeleton-field"></div>
      </div>
      <div class="mapping-skeleton-panel">
        <div class="mapping-skeleton-pair mapping-skeleton-header">
          <div v-for="column in 2" :key="column" class="mapping-skeleton-block mapping-skeleton-label"></div>
        </div>
        <div v-for="row in 3" :key="row" class="mapping-skeleton-pair mapping-skeleton-row mapping-skeleton-animated"
          :style="{ animationDelay: `${(row - 1) * 200}ms` }">
          <div class="mapping-skeleton-block mapping-skeleton-label"></div>
          <div class="mapping-skeleton-block mapping-skeleton-field"></div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
defineProps({
  directory: Boolean,
});
</script>

<style scoped>
.mapping-skeleton {
  width: 100%;
}

.mapping-skeleton-status {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.mapping-skeleton-stack {
  display: grid;
  gap: .5rem;
}

.mapping-skeleton-pair,
.mapping-skeleton-intro {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: center;
  gap: .75rem;
}

.mapping-skeleton-intro {
  grid-template-columns: minmax(0, 1fr) 64px;
  padding-block: .25rem;
}

.mapping-skeleton-intro .mapping-skeleton-label:first-child {
  width: 90%;
}

.mapping-skeleton-panel {
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: var(--large-radius);
  background-color: var(--surface-2);
}

.mapping-skeleton-template {
  display: grid;
  gap: .5rem;
  padding: .75rem;
}

.mapping-skeleton-header,
.mapping-skeleton-row {
  padding: .65rem .85rem;
}

.mapping-skeleton-header {
  background-color: var(--bg);
}

.mapping-skeleton-row {
  border-top: 1px solid var(--border);
}

.mapping-skeleton-block {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.mapping-skeleton-animated {
  animation: mapping-skeleton-fade 3s ease-in-out infinite both;
}

.mapping-skeleton-label {
  width: 55%;
  max-width: 9rem;
  height: 12px;
}

.mapping-skeleton-intro .mapping-skeleton-label {
  max-width: none;
}

.mapping-skeleton-preview {
  max-width: none;
}

.mapping-skeleton-field {
  height: 30px;
}

@keyframes mapping-skeleton-fade {
  from, 80%, to { opacity: 0; }
  20%, 70% { opacity: 1; }
}

@media (prefers-reduced-motion: reduce) {
  .mapping-skeleton-animated {
    animation: none;
  }
}
</style>
