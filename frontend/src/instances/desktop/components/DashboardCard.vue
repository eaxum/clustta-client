<template>
  <section class="dashboard-card" :class="{ 'is-maximized': expanded }">
    <header class="dashboard-card-header">
      <slot name="heading"><h2 v-if="title">{{ title }}</h2></slot>
      <slot name="summary" />
      <div class="dashboard-card-actions">
        <slot name="actions" />
        <ActionButton v-if="expandable" :icon="iconStore.getAppIcon(expanded ? 'arrow-minimize' : 'arrow-maximize')"
          :ariaLabel="$t(expanded ? 'dashboard.restoreCard' : 'dashboard.expandCard')"
          v-tooltip="$t(expanded ? 'dashboard.restoreCard' : 'dashboard.expandCard')"
          :buttonFunction="() => emit('toggle-expand')" :allowDeactivate="true" />
      </div>
    </header>
    <div class="dashboard-card-body app-scrollbar">
      <slot />
    </div>
  </section>
</template>

<script setup>
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useIconStore } from '@/stores/icons';

defineProps({
  title: String,
  expanded: Boolean,
  expandable: { type: Boolean, default: true },
});
const emit = defineEmits(['toggle-expand']);
const iconStore = useIconStore();
</script>

<style scoped>
.dashboard-card {
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  padding: .7rem 1rem;
  gap: .5rem;
  background: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: var(--very-large-radius);
}

.dashboard-card.is-maximized {
  position: absolute;
  inset: 0;
  z-index: 3;
}

.dashboard-card-header {
  display: flex;
  align-items: center;
  gap: .5rem;
  min-height: 30px;
  flex-shrink: 0;
}

.dashboard-card-header h2 {
  margin: 0;
  font-size: var(--font-size-emphasis);
  font-weight: 600;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dashboard-card-header :deep(.tab-button) {
  min-width: 0;
  flex-shrink: 1;
}

.dashboard-card-header :deep(.tab-content) {
  min-width: 0;
  font-size: var(--font-size-emphasis);
}

.dashboard-card-header :deep(.tab-content img) {
  flex-shrink: 0;
}

.dashboard-card-header :deep(.selected-tab-button-text) {
  font-weight: 500;
}

.dashboard-card-header :deep(.selected-tab-button .selected-tab-button-text) {
  font-weight: 600;
}

.dashboard-card-actions {
  margin-left: auto;
  display: flex;
  align-items: center;
  flex-shrink: 0;
  gap: .2rem;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease;
}

.dashboard-card:hover .dashboard-card-actions,
.dashboard-card:focus-within .dashboard-card-actions {
  opacity: 1;
  pointer-events: auto;
}

.dashboard-card-body {
  flex: 1;
  min-height: 0;
  min-width: 0;
  overflow: auto;
}

@media (hover: none) {
  .dashboard-card-actions {
    opacity: 1;
    pointer-events: auto;
  }
}
</style>
