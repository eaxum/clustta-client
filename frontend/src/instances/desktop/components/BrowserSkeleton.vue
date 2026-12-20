<template>
  <div class="dash-board-root absolute-pane browser-skeleton" role="status" aria-busy="true" :aria-label="$t('common.loading')">
    <div class="dash-board-filter" aria-hidden="true">
      <div class="skeleton-breadcrumbs">
        <span class="skeleton-button"><span class="skeleton-icon"></span></span>
        <span class="skeleton-block skeleton-path"></span>
        <div v-if="!kanbanView && !platformStore.isWeb" class="skeleton-breadcrumb-actions">
          <span v-for="index in BREADCRUMB_ACTION_COUNT" :key="index" class="skeleton-button"><span class="skeleton-icon"></span></span>
        </div>
      </div>
      <span v-if="!kanbanView" class="skeleton-button"><span class="skeleton-icon"></span></span>
      <div class="skeleton-search">
        <span class="skeleton-block skeleton-search-label"></span>
      </div>
    </div>

    <div class="dash-board-header" aria-hidden="true">
      <div class="skeleton-create-actions">
        <span v-for="index in createActionCount" :key="index" class="skeleton-button"><span class="skeleton-icon"></span></span>
      </div>
      <div class="view-options">
        <div class="skeleton-view-actions">
          <span v-for="index in VIEW_MODE_COUNT" :key="index" class="skeleton-button"><span class="skeleton-icon"></span></span>
        </div>
        <template v-if="!kanbanView">
          <div class="view-options-divider"></div>
          <span v-for="index in VIEW_ACTION_COUNT" :key="index" class="skeleton-button"><span class="skeleton-icon"></span></span>
          <span class="skeleton-button wide-screen-only"><span class="skeleton-icon"></span></span>
        </template>
      </div>
    </div>

    <div v-if="kanbanView" class="browser-root-container kanban-container" aria-hidden="true">
      <div class="skeleton-kanban">
        <div v-for="column in kanbanColumnCount" :key="column" class="skeleton-kanban-column">
          <div class="skeleton-column-title skeleton-block"></div>
          <div v-for="card in KANBAN_CARD_COUNT" :key="card" class="skeleton-kanban-card skeleton-block"></div>
        </div>
      </div>
    </div>
    <div v-else class="browser-root-container" aria-hidden="true">
      <div class="browser-root-content">
        <div class="left-column">
          <GridSkeleton v-if="commonStore.useGrid" class="skeleton-grid" />
          <div v-else-if="commonStore.useColumns" class="skeleton-columns">
            <div class="skeleton-column-grid">
              <div v-for="column in MAX_COLUMN_COUNT" :key="column" class="skeleton-column">
                <div v-if="column === 1" class="skeleton-column-title skeleton-block"></div>
                <ListSkeleton v-if="column === 1" :itemHeight="COLUMN_ITEM_HEIGHT" />
              </div>
            </div>
          </div>
          <ListSkeleton v-else class="skeleton-list" :itemHeight="commonStore.listItemHeight" />
        </div>
        <div v-if="projectStore.getProjects.length" class="details-pane-root wide-screen-only">
          <div class="details-pane-inner">
            <div class="details-pane-container absolute-pane">
              <div class="pane-header-tabs">
                <div class="skeleton-tabs">
                  <span class="skeleton-active-tab skeleton-block"></span>
                  <span v-for="tab in DETAIL_TAB_COUNT" :key="tab" class="skeleton-button"><span class="skeleton-icon"></span></span>
                </div>
                <div class="menu-divider"></div>
              </div>
              <div class="skeleton-details">
                <div v-for="field in DETAIL_CONTROL_COUNT" :key="field" class="skeleton-detail-control">
                  <span class="skeleton-block skeleton-detail-label"></span>
                  <span class="skeleton-block skeleton-detail-input"></span>
                </div>
                <div v-for="field in DETAIL_FIELD_COUNT" :key="field" class="skeleton-detail-row">
                  <span class="skeleton-block skeleton-detail-label"></span>
                  <span class="skeleton-block skeleton-detail-value"></span>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import GridSkeleton from '@/instances/desktop/components/GridSkeleton.vue';
import ListSkeleton from '@/instances/desktop/components/ListSkeleton.vue';
import { useCommonStore } from '@/stores/common';
import { useIntegrationStore } from '@/stores/integrations';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useStatusStore } from '@/stores/status';

const BREADCRUMB_ACTION_COUNT = 2;
const VIEW_MODE_COUNT = 4;
const VIEW_ACTION_COUNT = 2;
const WEB_CREATE_ACTION_COUNT = 4;
const DESKTOP_CREATE_ACTION_COUNT = 6;
const KANBAN_FILTER_COUNT = 4;
const DEFAULT_KANBAN_COLUMN_COUNT = 6;
const KANBAN_CARD_COUNT = 3;
const MAX_COLUMN_COUNT = 5;
const COLUMN_ITEM_HEIGHT = 40;
const DETAIL_TAB_COUNT = 4;
const DETAIL_CONTROL_COUNT = 2;
const DETAIL_FIELD_COUNT = 8;

const commonStore = useCommonStore();
const integrationStore = useIntegrationStore();
const platformStore = usePlatformStore();
const projectStore = useProjectStore();
const statusStore = useStatusStore();

const kanbanView = computed(() => commonStore.viewMode === 'kanban');
const createActionCount = computed(() => {
  if (kanbanView.value) return KANBAN_FILTER_COUNT;
  const baseCount = platformStore.isWeb ? WEB_CREATE_ACTION_COUNT : DESKTOP_CREATE_ACTION_COUNT;
  return baseCount + Number(!!integrationStore.linkedIntegration);
});
const kanbanColumnCount = computed(() => statusStore.statuses.length || DEFAULT_KANBAN_COLUMN_COUNT);
</script>

<style scoped src="@/assets/browser-layout.css"></style>
<style scoped src="@/assets/details-pane-layout.css"></style>

<style scoped>
.browser-skeleton {
  pointer-events: none;
  user-select: none;
}

.skeleton-block,
.skeleton-icon {
  display: block;
  background-color: var(--surface-3);
  border-radius: var(--small-radius);
  animation: browser-skeleton-pulse 1.2s ease-in-out infinite alternate;
}

.skeleton-button {
  display: flex;
  flex-shrink: 0;
  padding: .3rem;
  align-items: center;
  justify-content: center;
}

.skeleton-icon {
  width: 18px;
  height: 18px;
  margin: 2px;
}

.skeleton-breadcrumbs {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  width: 100%;
  min-width: 65%;
  max-width: 70%;
  padding: .2rem;
  overflow: hidden;
  border-radius: var(--large-radius);
  background-color: var(--surface-1);
}

.skeleton-path {
  width: 30%;
  height: 14px;
  margin-left: .5rem;
}

.skeleton-breadcrumb-actions {
  display: flex;
  margin-left: auto;
}

.skeleton-search {
  display: flex;
  align-items: center;
  box-sizing: border-box;
  width: 100%;
  height: 40px;
  min-height: 40px;
  padding: 0 10px;
  background-color: var(--bg);
  border-radius: var(--large-radius);
  outline: var(--transparent-line);
}

.skeleton-search-label {
  width: 40%;
  height: 14px;
}

.skeleton-list {
  max-height: 50%;
  padding-right: 5px;
}

.skeleton-grid {
  max-height: 50%;
  align-content: start;
  padding-right: calc(.4rem + 6px);
}

.skeleton-create-actions,
.skeleton-view-actions {
  display: flex;
  align-items: center;
  gap: .4rem;
}

.skeleton-view-actions {
  gap: .1rem;
}

.skeleton-tabs {
  display: flex;
  align-items: center;
  width: 100%;
  height: 34px;
  gap: .2rem;
}

.skeleton-active-tab {
  flex: 1;
  height: 100%;
  border-radius: var(--large-radius);
}

.skeleton-details {
  box-sizing: border-box;
  width: 100%;
  min-height: 0;
  padding: .2rem;
  overflow: hidden;
}

.skeleton-detail-control,
.skeleton-detail-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  box-sizing: border-box;
  gap: .5rem;
  min-height: 37px;
  padding: .4rem 0;
}

.skeleton-detail-input {
  width: 55%;
  max-width: 200px;
  height: 35px;
  border-radius: var(--large-radius);
}

.skeleton-detail-row {
  border-top: var(--transparent-line);
}

.skeleton-detail-label {
  width: 28%;
  height: 14px;
}

.skeleton-detail-value {
  width: 42%;
  height: 14px;
}

.skeleton-columns {
  container-type: inline-size;
  width: 100%;
  height: 100%;
}

.skeleton-column-grid {
  display: flex;
  height: 100%;
  gap: .8rem;
  padding: 1px;
  box-sizing: border-box;
}

.skeleton-column {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  padding: .35rem;
  border-radius: var(--very-large-radius);
  outline: var(--transparent-line);
  outline-offset: -1px;
}

.skeleton-column:nth-child(n + 4) {
  display: none;
}

.skeleton-column-title {
  flex-shrink: 0;
  height: 32px;
  width: 100%;
  margin-bottom: .5rem;
  border-radius: var(--very-large-radius);
}

.skeleton-column :deep(.virtua-skeleton-container) {
  max-height: 50%;
}

.skeleton-kanban {
  display: flex;
  gap: .8rem;
  width: 100%;
  height: 100%;
  overflow: hidden;
}

.skeleton-kanban-column {
  display: flex;
  flex-direction: column;
  flex: 0 0 260px;
  gap: .5rem;
  box-sizing: border-box;
  padding: 5px;
  outline: var(--transparent-line);
  outline-offset: -1px;
  border-radius: var(--very-large-radius);
}

.skeleton-kanban-card {
  width: 100%;
  height: 80px;
  flex-shrink: 0;
  border-radius: var(--large-radius);
}

.browser-skeleton :deep(.virtua-skeleton-item-launcher) {
  width: 26%;
  margin-right: auto;
}

.browser-skeleton :deep(.virtua-skeleton-wrapper),
.browser-skeleton :deep(.grid-skeleton-wrapper) {
  opacity: 1;
  animation: browser-skeleton-pulse 1.2s ease-in-out infinite alternate;
}

@keyframes browser-skeleton-pulse {
  from {
    opacity: 1;
  }
  to {
    opacity: .55;
  }
}

@container (min-width: 920px) {
  .skeleton-column:nth-child(4) {
    display: flex;
  }
}

@container (min-width: 1150px) {
  .skeleton-column:nth-child(5) {
    display: flex;
  }
}

@media (max-width: 999px) {
  .wide-screen-only {
    display: none;
  }
}

</style>

<style>
:root[data-motion="off"] .browser-skeleton :is(.skeleton-block, .skeleton-icon, .virtua-skeleton-wrapper, .grid-skeleton-wrapper) {
  animation: none;
}

@media (prefers-reduced-motion: reduce) {
  :root:not([data-motion="on"]) .browser-skeleton :is(.skeleton-block, .skeleton-icon, .virtua-skeleton-wrapper, .grid-skeleton-wrapper) {
    animation: none;
  }
}
</style>
