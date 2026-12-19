<template>
  <div class="dashboard-list-item" :class="{ 'is-highlighted': highlighted }" :tabindex="interactive ? 0 : undefined">
    <div class="dashboard-list-item-main">
      <slot name="leading" />
      <div class="dashboard-list-item-body">
        <div class="dashboard-list-item-title">
          <slot name="title" />
        </div>
        <div v-if="$slots.meta" class="dashboard-list-item-meta">
          <slot name="meta" />
        </div>
      </div>
      <slot name="status" />
      <div v-if="$slots.actions" class="dashboard-list-item-actions" v-stop-propagation>
        <slot name="actions" />
      </div>
    </div>
    <slot name="extra" />
  </div>
</template>

<script setup>
defineProps({
  highlighted: { type: Boolean, default: false },
  interactive: { type: Boolean, default: false },
});
</script>

<style scoped>
.dashboard-list-item {
  position: relative;
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: .25rem;
  background: transparent;
  border-radius: var(--small-radius);
  border-bottom: 1px solid var(--border);
  box-sizing: border-box;
  min-height: var(--dashboard-row-height);
  padding: .35rem .3rem;
  transition: background var(--motion-duration-fast) ease;
}

.dashboard-list-item:hover,
.dashboard-list-item:focus-within,
.dashboard-list-item.is-highlighted {
  background: var(--hover);
}

.dashboard-list-item.is-highlighted {
  cursor: pointer;
}

.dashboard-list-item:last-child {
  border-bottom: none;
}

.dashboard-list-item-main {
  display: flex;
  align-items: center;
  gap: .65rem;
  width: 100%;
  min-width: 0;
}

.dashboard-list-item-body {
  flex: 1;
  min-width: 0;
}

.dashboard-list-item-title {
  font-size: var(--font-size-interface);
  font-weight: 500;
  line-height: 1.35;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dashboard-list-item-meta {
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 500;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dashboard-list-item-actions {
  position: absolute;
  right: .2rem;
  top: 50%;
  transform: translateY(-50%);
  display: flex;
  align-items: center;
  gap: .25rem;
  background: var(--surface-2);
  border-radius: var(--small-radius);
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease;
}

.dashboard-list-item-actions:empty {
  display: none;
}

.dashboard-list-item:hover .dashboard-list-item-actions,
.dashboard-list-item:focus-within .dashboard-list-item-actions {
  opacity: 1;
  pointer-events: auto;
}

@media (hover: none) {
  .dashboard-list-item-actions {
    opacity: 1;
    pointer-events: auto;
  }
}
</style>
