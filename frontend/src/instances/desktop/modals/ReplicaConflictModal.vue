<template>
  <div class="modal-container large-modal replica-conflict-modal" ref="modalContainer" v-stop-propagation v-esc="closeModal">
    <HeaderArea :title="$t('modals.replicaConflicts.title')" :icon="getAppIcon('alert')" :showSearch="false" />

    <div class="general-container">
      <div class="risk-banner">
        <img class="risk-icon small-icons" :src="getAppIcon('alert')" alt="" />
        <span>{{ $t('modals.replicaConflicts.description') }}</span>
      </div>

      <div class="preview-header">
        <div class="conflict-tabs">
          <PaneHeaderTabs
            :dataTypes="filterTabs"
            :selectedTab="selectedFilter"
            :compactTabs="true"
            @filter="handleFilterChange"
          />
        </div>

        <div class="preview-controls">
          <ActionButton
            :icon="getAppIcon('collapse-up')"
            :ariaLabel="$t('menus.collapseAll')"
            v-tooltip="$t('menus.collapseAll')"
            :buttonFunction="collapseAll"
            :isDisabled="!hasExpandedItems || isLoading || isResolvingAll"
          />
          <ActionButton
            :icon="getAppIcon('refresh')"
            :ariaLabel="$t('modals.replicaConflicts.refresh')"
            v-tooltip="$t('modals.replicaConflicts.refresh')"
            :buttonFunction="loadConflicts"
            :isDisabled="isLoading || isResolvingAll"
          />
        </div>
      </div>

      <div v-if="isLoading" class="loading-state" role="status" :aria-label="$t('modals.replicaConflicts.loading')"
        :style="{ height: `${skeletonHeight}px` }">
        <ListSkeleton :height="skeletonHeight" :itemHeight="rowHeight" />
      </div>

      <div v-else-if="loadError" class="error-state" role="alert">
        <strong>{{ $t('modals.replicaConflicts.loadError') }}</strong>
        <span>{{ loadError }}</span>
        <GeneralButton :label="$t('common.retry')" :buttonFunction="loadConflicts" />
      </div>

      <div v-else-if="!filteredConflicts.length" class="empty-state">
        <PageState
          :message="conflicts.length ? $t('modals.replicaConflicts.emptyFiltered') : $t('modals.replicaConflicts.empty')"
          :illustration="'/page-states/resources.png'"
        />
      </div>

      <div v-else class="items-scroll">
        <div class="items-list">
          <div
            v-for="item in filteredConflicts"
            :key="conflictKey(item)"
            class="conflict-card"
            :class="{ 'is-resolving': resolvingKey === conflictKey(item), 'is-collapsed': isCollapsed(item) }"
          >
            <div
              class="item-top-row"
              role="button"
              tabindex="0"
              :aria-expanded="!isCollapsed(item)"
              :aria-label="isCollapsed(item) ? $t('modals.replicaConflicts.expandCard') : $t('modals.replicaConflicts.collapseCard')"
              @click="toggleCollapse(item)"
              @keydown.enter.prevent="toggleCollapse(item)"
              @keydown.space.prevent="toggleCollapse(item)"
            >
              <img
                class="collapse-chevron theme-icon"
                :src="getAppIcon(isCollapsed(item) ? 'chevron-right' : 'chevron-down')"
                alt=""
              />

              <div class="item-entity-icon-slot">
                <img
                  class="item-entity-icon"
                  :class="{ 'no-filter': hasResolvedAssetIcon(item), 'theme-icon': !hasResolvedAssetIcon(item) }"
                  :src="cardEntityIcon(item)"
                  alt=""
                />
              </div>

              <div class="item-content">
                <div class="item-line">
                  <span class="item-name">{{ item.display_name || item.entity_id }}</span>
                </div>
              </div>

              <div class="item-change-badges">
                <span v-if="item.remote_deleted" class="operation-badge badge-delete">
                  {{ $t('modals.replicaConflicts.deletedRemotely') }}
                </span>
                <span
                  v-else
                  v-for="badge in changeBadges(item)"
                  :key="badge"
                  class="operation-badge badge-update"
                >
                  {{ badge }}
                </span>
              </div>
            </div>

            <div v-if="!isCollapsed(item)" class="version-rows">
              <div
                v-for="entry in versionEntries(item)"
                :key="entry.choice"
                class="version-row"
                :class="{
                  'is-selected': selectedChoice(item) === entry.choice,
                  'is-dimmed': isDimmed(item, entry.choice),
                  'is-deleted-row': entry.deleted,
                }"
                role="radio"
                tabindex="0"
                :aria-checked="selectedChoice(item) === entry.choice"
                @click="selectChoice(item, entry.choice)"
                @keydown.enter.prevent="selectChoice(item, entry.choice)"
                @keydown.space.prevent="selectChoice(item, entry.choice)"
              >
                <input
                  class="version-radio-input"
                  type="radio"
                  :name="conflictKey(item)"
                  :value="entry.choice"
                  :checked="selectedChoice(item) === entry.choice"
                  tabindex="-1"
                  @change="selectChoice(item, entry.choice)"
                />
                <span class="version-radio" :class="{ checked: selectedChoice(item) === entry.choice }"></span>

                <div class="version-entity-icon">
                  <img
                    v-if="entry.usesAssetIcon"
                    class="large-icons no-filter"
                    :src="entry.iconSrc"
                    alt=""
                  />
                  <img
                    v-else
                    class="small-icons theme-icon"
                    :src="entry.iconSrc"
                    alt=""
                  />
                </div>

                <div class="version-content">
                  <div class="version-main-line">
                    <span class="version-title" :class="{ 'deleted-text': entry.deleted }">{{ entry.title }}</span>
                    <span class="version-pill" :class="entry.pillClass">{{ entry.pillLabel }}</span>
                  </div>
                  <div v-if="entry.subtitle" class="version-subtitle" :title="entry.subtitle">
                    {{ entry.subtitle }}
                  </div>
                </div>

                <div v-if="hasTrailing(entry)" class="version-trailing">
                  <span v-if="entry.configEmoji" class="version-emoji" v-tooltip="entry.title">{{ entry.configEmoji }}</span>
                  <span v-else-if="entry.configValue" class="version-config-value" :title="entry.configValue">{{ entry.configValue }}</span>
                  <div v-if="entry.typeIcon" class="version-type-icon" v-tooltip="entry.typeName">
                    <img class="small-icons theme-icon" :src="getAppIcon(entry.typeIcon)" alt="" />
                  </div>
                  <div
                    v-if="entry.assigneeId"
                    class="version-assignee-avatar"
                    v-tooltip="entry.assigneeName || entry.assigneeId"
                  >
                    <ProfilePhoto
                      :assigneeId="entry.assigneeId"
                      :userPhoto="userStore.userProfilePhoto(entry.assigneeId)"
                    />
                  </div>
                  <div
                    v-if="entry.statusShortName || entry.statusName"
                    class="version-status-pill"
                    :style="{ backgroundColor: entry.statusColor || 'var(--surface-4)' }"
                    v-tooltip="entry.statusName"
                  >
                    {{ entry.statusShortName || entry.statusName }}
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <p v-if="actionError" class="inline-error" role="alert">{{ actionError }}</p>

      <div class="pop-up-actions" :class="{ 'pop-up-actions-end': !hasConflicts }">
        <template v-if="hasConflicts">
          <GeneralButton
            :label="$t('modals.replicaConflicts.keepAllMine')"
            :fullWidth="true"
            :colored="false"
            :isActive="!isResolvingAll && !resolvingKey"
            :loading="isResolvingAll && bulkChoice === RESOLUTION_KEEP_LOCAL"
            :buttonFunction="() => resolveAll(RESOLUTION_KEEP_LOCAL)"
          />
          <GeneralButton
            v-if="selectedCount > 0"
            :label="$t('modals.replicaConflicts.applySelected', { count: selectedCount })"
            :fullWidth="true"
            :colored="true"
            :isActive="!isResolvingAll && !resolvingKey"
            :loading="isResolvingAll && bulkChoice === RESOLUTION_APPLY_SELECTED"
            :buttonFunction="applySelected"
          />
          <GeneralButton
            :label="$t('modals.replicaConflicts.useAllTheirs')"
            :fullWidth="true"
            :colored="selectedCount === 0"
            :isActive="!isResolvingAll && !resolvingKey"
            :loading="isResolvingAll && bulkChoice === RESOLUTION_USE_REMOTE"
            :buttonFunction="() => resolveAll(RESOLUTION_USE_REMOTE)"
          />
        </template>
        <GeneralButton
          v-else
          :label="$t('common.done')"
          :fullWidth="true"
          :colored="true"
          :isActive="true"
          :buttonFunction="closeModal"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import emitter from '@/lib/mitt';
import { refreshFromReplica } from '@/lib/sync';
import { decodeEmoji } from '@/services/utils';

import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import ListSkeleton from '@/instances/desktop/components/ListSkeleton.vue';
import PageState from '@/instances/common/components/PageState.vue';
import PaneHeaderTabs from '@/instances/common/components/PaneHeaderTabs.vue';
import ProfilePhoto from '@/instances/common/components/ProfilePhoto.vue';

import { SyncService } from '@/services';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useUserStore } from '@/stores/users';

const RESOLUTION_KEEP_LOCAL = 'keep_local';
const RESOLUTION_USE_REMOTE = 'use_remote';
const RESOLUTION_APPLY_SELECTED = 'apply_selected';
const skeletonHeight = 240;
const rowHeight = 48;

const { t } = useI18n();
const iconStore = useIconStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const userStore = useUserStore();

const conflicts = ref([]);
const isLoading = ref(false);
const isResolvingAll = ref(false);
const bulkChoice = ref('');
const resolvingKey = ref('');
const loadError = ref('');
const actionError = ref('');
const selectedFilter = ref('all');
const selectedChoices = ref({});
const collapsedKeys = ref(new Set());
const resolvedAssetIcons = ref({});

const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);
const conflictKey = (item) => `${item.scope}:${item.entity_id}`;
const isBusy = (item) => isResolvingAll.value || resolvingKey.value === conflictKey(item);
const hasConflicts = computed(() => conflicts.value.length > 0);
const projectPath = computed(() => projectStore.activeProject?.uri || '');
const selectedCount = computed(() => (
  conflicts.value.filter(item => Boolean(selectedChoices.value[conflictKey(item)])).length
));
const hasExpandedItems = computed(() => conflicts.value.some(item => !isCollapsed(item)));

const bucketForScope = (scope) => {
  if (scope === 'asset' || scope === 'asset_checkpoint' || scope === 'asset_tag' || scope === 'asset_dependency' || scope === 'asset_checkpoint_tag') {
    return 'assets';
  }
  if (scope === 'collection' || scope === 'collection_assignee' || scope === 'collection_dependency') {
    return 'collections';
  }
  return 'other';
};

const scopeIcon = (scope) => {
  const bucket = bucketForScope(scope);
  if (bucket === 'assets') return 'file';
  if (bucket === 'collections') return 'folder';
  if (scope === 'config') return 'cog';
  return 'tag';
};

const changeBadges = (item) => (item.fields || []).map(field => field.label || field.field);

const normalizeExtension = (ext) => String(ext || '').toLowerCase().replace(/^\./, '');

const resolvedIconForSide = (item, version) => {
  const ext = normalizeExtension(version?.extension || item.local?.extension || item.remote?.extension);
  if (!ext) return '';
  return resolvedAssetIcons.value[`${conflictKey(item)}:${ext}`] || '';
};

const hasResolvedAssetIcon = (item) => Boolean(resolvedIconForSide(item, item.remote || item.local));

const cardEntityIcon = (item) => {
  const resolved = resolvedIconForSide(item, item.remote || item.local);
  if (resolved) return resolved;
  return getAppIcon(scopeIcon(item.scope));
};

const isCollapsed = (item) => collapsedKeys.value.has(conflictKey(item));

const toggleCollapse = (item) => {
  const key = conflictKey(item);
  const next = new Set(collapsedKeys.value);
  if (next.has(key)) {
    next.delete(key);
  } else {
    next.add(key);
  }
  collapsedKeys.value = next;
};

const collapseAll = () => {
  collapsedKeys.value = new Set(conflicts.value.map(conflictKey));
};

const selectedChoice = (item) => selectedChoices.value[conflictKey(item)] || '';

const isDimmed = (item, choice) => {
  const active = selectedChoice(item);
  return Boolean(active && active !== choice);
};

const selectChoice = (item, choice) => {
  if (isBusy(item)) return;
  const key = conflictKey(item);
  selectedChoices.value = { ...selectedChoices.value, [key]: choice };
};

const formatConfigValue = (item, value) => {
  if (!value) return t('modals.replicaConflicts.emptyValue');
  if (item.scope === 'config' && item.entity_id === 'project_icon') {
    return decodeEmoji(value);
  }
  return value;
};

const summaryFieldsText = (item, side) => {
  const shown = new Set(['name', 'description', 'status_id', 'assignee_id', 'asset_type_id', 'collection_type_id', 'extension']);
  const extras = (item.fields || []).filter(field => !shown.has(field.field));
  if (!extras.length) return '';
  return extras
    .map(field => {
      const raw = side === RESOLUTION_USE_REMOTE ? field.remote_value : field.local_value;
      return `${field.label || field.field}: ${raw || t('modals.replicaConflicts.emptyValue')}`;
    })
    .join(' · ');
};

const hasTrailing = (entry) => Boolean(
  entry.configEmoji || entry.configValue || entry.typeIcon || entry.assigneeId || entry.statusShortName || entry.statusName
);

const buildVersionEntry = (item, side) => {
  const isRemote = side === RESOLUTION_USE_REMOTE;
  const version = isRemote ? item.remote : item.local;
  const deleted = Boolean(isRemote && (item.remote_deleted || version?.deleted));
  const changedFields = new Set((item.fields || []).map(field => field.field));
  const isConfig = item.scope === 'config';
  const isProjectIcon = isConfig && item.entity_id === 'project_icon';
  const rawConfigVal = isConfig ? (version?.value ?? '') : '';
  const configEmoji = isProjectIcon && !deleted && rawConfigVal ? decodeEmoji(rawConfigVal) : '';
  const configValue = isConfig && !isProjectIcon && !deleted ? formatConfigValue(item, rawConfigVal) : '';
  const resolvedIcon = !deleted ? resolvedIconForSide(item, version) : '';
  const typeChanged = !deleted && (changedFields.has('asset_type_id') || changedFields.has('collection_type_id'));
  const statusChanged = !deleted && changedFields.has('status_id');
  const assigneeChanged = !deleted && changedFields.has('assignee_id');
  const descriptionChanged = !deleted && changedFields.has('description');

  let title = version?.name || item.display_name || item.entity_id;
  let subtitle = '';
  if (deleted) {
    title = t('modals.replicaConflicts.deletedVersion');
    subtitle = t('modals.replicaConflicts.deletedRemotelyHint');
  } else if (isConfig) {
    title = item.display_name || item.entity_id;
  } else {
    const parts = [];
    if (descriptionChanged && version?.description) parts.push(version.description);
    const extras = summaryFieldsText(item, side);
    if (extras) parts.push(extras);
    subtitle = parts.join(' · ');
  }

  return {
    choice: side,
    deleted,
    pillLabel: isRemote ? t('modals.replicaConflicts.incoming') : t('modals.replicaConflicts.yours'),
    pillClass: isRemote ? 'pill-remote' : 'pill-local',
    title,
    subtitle,
    configEmoji,
    configValue,
    usesAssetIcon: Boolean(resolvedIcon),
    iconSrc: deleted ? getAppIcon('trash') : (resolvedIcon || getAppIcon(scopeIcon(item.scope))),
    typeIcon: typeChanged ? (version?.type_icon || '') : '',
    typeName: typeChanged ? (version?.type_name || '') : '',
    statusName: statusChanged ? (version?.status_name || '') : '',
    statusShortName: statusChanged ? (version?.status_short_name || '') : '',
    statusColor: statusChanged ? (version?.status_color || '') : '',
    assigneeId: assigneeChanged ? (version?.assignee_id || '') : '',
    assigneeName: assigneeChanged ? (version?.assignee_name || '') : '',
  };
};

// Incoming (remote) row appears above Yours (local) row per user request.
const versionEntries = (item) => [
  buildVersionEntry(item, RESOLUTION_USE_REMOTE),
  buildVersionEntry(item, RESOLUTION_KEEP_LOCAL),
];

const countByBucket = (bucket) => conflicts.value.filter(item => bucketForScope(item.scope) === bucket).length;

const filterTabs = computed(() => [
  { name: 'all', nameKey: 'common.all', icon: 'list', badgeCount: conflicts.value.length },
  { name: 'assets', nameKey: 'panes.assets', icon: 'file', badgeCount: countByBucket('assets') },
  { name: 'collections', nameKey: 'panes.collections', icon: 'folder', badgeCount: countByBucket('collections') },
  { name: 'other', nameKey: 'modals.replicaConflicts.tabs.other', icon: 'cog', badgeCount: countByBucket('other') },
]);

const filteredConflicts = computed(() => {
  if (selectedFilter.value === 'all') return conflicts.value;
  return conflicts.value.filter(item => bucketForScope(item.scope) === selectedFilter.value);
});

const handleFilterChange = (tab) => {
  selectedFilter.value = tab;
};

const closeModal = () => {
  if (isResolvingAll.value || resolvingKey.value) return;
  modals.setModalVisibility('replicaConflictModal', false);
};

const pruneStateForConflicts = (items) => {
  const validKeys = new Set(items.map(conflictKey));
  const nextChoices = {};
  for (const [key, value] of Object.entries(selectedChoices.value)) {
    if (validKeys.has(key)) nextChoices[key] = value;
  }
  selectedChoices.value = nextChoices;

  const nextCollapsed = new Set();
  for (const key of collapsedKeys.value) {
    if (validKeys.has(key)) nextCollapsed.add(key);
  }
  collapsedKeys.value = nextCollapsed;
};

const loadConflicts = async () => {
  if (!projectPath.value) {
    conflicts.value = [];
    pruneStateForConflicts([]);
    return;
  }
  isLoading.value = true;
  loadError.value = '';
  actionError.value = '';
  try {
    const items = await SyncService.GetReplicaConflicts(projectPath.value);
    conflicts.value = Array.isArray(items) ? items : [];
    collapsedKeys.value = new Set(conflicts.value.map(conflictKey));
    pruneStateForConflicts(conflicts.value);
  } catch (err) {
    loadError.value = err?.message || String(err);
  } finally {
    isLoading.value = false;
  }
};

const applySelected = async () => {
  if (isResolvingAll.value || resolvingKey.value || !projectPath.value || selectedCount.value === 0) return;
  isResolvingAll.value = true;
  bulkChoice.value = RESOLUTION_APPLY_SELECTED;
  actionError.value = '';
  const targets = conflicts.value
    .map(item => ({ item, choice: selectedChoices.value[conflictKey(item)] }))
    .filter(entry => Boolean(entry.choice));
  let resolved = 0;
  try {
    for (const { item, choice } of targets) {
      await SyncService.ResolveReplicaConflict(projectPath.value, item.scope, item.entity_id, choice);
      const key = conflictKey(item);
      conflicts.value = conflicts.value.filter(c => conflictKey(c) !== key);
      pruneStateForConflicts(conflicts.value);
      resolved += 1;
    }
    emitter.emit('replica-conflicts-changed');
    await refreshFromReplica();
    notificationStore.addNotification(
      t('notifications.conflictsResolved'),
      conflicts.value.length === 0
        ? t('modals.replicaConflicts.allResolved')
        : t('modals.replicaConflicts.resolvedCount', { count: resolved }),
      'success'
    );
  } catch (err) {
    actionError.value = err?.message || String(err);
    await loadConflicts();
  } finally {
    isResolvingAll.value = false;
    bulkChoice.value = '';
  }
};

const resolveAll = async (choice) => {
  if (isResolvingAll.value || resolvingKey.value || !projectPath.value || !hasConflicts.value) return;
  isResolvingAll.value = true;
  bulkChoice.value = choice;
  actionError.value = '';
  try {
    const count = await SyncService.ResolveAllReplicaConflicts(projectPath.value, choice);
    conflicts.value = [];
    pruneStateForConflicts([]);
    emitter.emit('replica-conflicts-changed');
    await refreshFromReplica();
    notificationStore.addNotification(
      t('notifications.conflictsResolved'),
      t('modals.replicaConflicts.resolvedCount', { count }),
      'success'
    );
  } catch (err) {
    actionError.value = err?.message || String(err);
    await loadConflicts();
  } finally {
    isResolvingAll.value = false;
    bulkChoice.value = '';
  }
};

watch(conflicts, async (items) => {
  const icons = {};
  await Promise.all(items.map(async (item) => {
    const key = conflictKey(item);
    const exts = new Set([
      normalizeExtension(item.local?.extension),
      normalizeExtension(item.remote?.extension),
    ]);
    for (const ext of exts) {
      if (!ext) continue;
      icons[`${key}:${ext}`] = (await iconStore.getIcon(ext)) || '';
    }
  }));
  resolvedAssetIcons.value = icons;
}, { immediate: true });

onMounted(() => {
  void loadConflicts();
});
</script>

<style scoped>
.replica-conflict-modal {
  max-height: 80vh;
  max-width: 90vw;
  border: 1px solid var(--border);
  border-radius: var(--very-large-radius);
}

.replica-conflict-modal > .general-container {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 12px;
  width: 50vw;
  min-width: 600px;
  max-width: 900px;
  min-height: 460px;
  box-sizing: border-box;
  overflow: hidden;
  color: var(--text);
}

.risk-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border: 1px solid color-mix(in srgb, var(--warning) 45%, var(--border));
  border-radius: var(--normal-radius);
  background: color-mix(in srgb, var(--warning) 10%, var(--surface-2));
  color: var(--warning);
  font-size: 0.85rem;
}

.risk-icon {
  flex: 0 0 auto;
}

.preview-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding-bottom: 0.75rem;
  border-bottom: 1px solid var(--border);
}

.conflict-tabs {
  width: fit-content;
  max-width: 100%;
  flex: 0 1 auto;
  min-width: 0;
}

.conflict-tabs :deep(.header-tab-root) {
  width: max-content;
  justify-content: flex-start;
  gap: 0.25rem;
}

.conflict-tabs :deep(.selected-tab-button) {
  width: max-content;
  flex-shrink: 0;
}

.preview-controls {
  display: flex;
  align-items: center;
  gap: 0.75rem;
}

.loading-state {
  width: 100%;
  overflow: hidden;
}

.empty-state,
.error-state {
  min-height: 240px;
}

.error-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.75rem;
  color: var(--text-muted);
  text-align: center;
}

.error-state strong {
  color: var(--text);
}

.items-scroll {
  max-height: 52vh;
  overflow-y: auto;
  padding-right: 6px;
}

.items-scroll::-webkit-scrollbar {
  width: 6px;
}

.items-scroll::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.items-scroll::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
  background-color: transparent;
}

.items-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.conflict-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  background-color: var(--surface-1);
  outline: var(--transparent-line);
  outline-offset: -1px;
  border: 1px solid var(--border);
  border-radius: var(--large-radius);
  transition: border-color 0.15s ease, opacity 0.15s ease;
}

.conflict-card:hover {
  border-color: var(--border-strong);
}

.conflict-card.is-resolving {
  opacity: 0.6;
}

.conflict-card.is-collapsed {
  gap: 0;
}

.item-top-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  cursor: pointer;
  border-radius: var(--small-radius);
}

.item-top-row:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

.collapse-chevron {
  flex: 0 0 14px;
  width: 14px;
  height: 14px;
}

.item-entity-icon-slot {
  display: grid;
  place-items: center;
  flex: 0 0 24px;
  width: 24px;
  height: 24px;
}

.item-entity-icon {
  width: 18px;
  height: 18px;
}

.version-type-icon,
.version-entity-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 auto;
}

.version-emoji {
  font-size: 18px;
  line-height: 1;
}

.theme-icon {
  opacity: 0.85;
  filter: invert(100%);
}

[data-theme="dark"] .theme-icon {
  opacity: 1;
  filter: none;
}

.no-filter {
  filter: none;
}

.item-content {
  flex: 1 1 auto;
  min-width: 0;
}

.item-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
}

.item-change-badges {
  margin-left: auto;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 4px;
  flex-shrink: 0;
}

.item-name {
  font-weight: 600;
  color: var(--text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.operation-badge {
  flex: 0 0 auto;
  padding: 1px 6px;
  border-radius: var(--tiny-radius);
  font-size: 10px;
  font-weight: 600;
  text-transform: uppercase;
  white-space: nowrap;
}

.badge-update {
  background: var(--surface-3);
  color: var(--text-muted);
}

.badge-delete {
  background: color-mix(in srgb, var(--danger) 16%, transparent);
  color: var(--danger);
}

.version-rows {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.version-row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  min-height: 50px;
  padding: 6px 10px;
  box-sizing: border-box;
  background-color: var(--surface-2);
  outline: var(--transparent-line);
  outline-offset: -1px;
  border: 0;
  border-radius: var(--large-radius);
  cursor: pointer;
  transition: all 0.2s ease-out;
}

.version-row:hover {
  background-color: var(--surface-3);
  border-radius: var(--small-radius);
  outline: 1px solid var(--surface-4);
}

.version-row:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 1px;
}

.version-row.is-selected {
  background-color: var(--selected-soft);
  outline: 1px solid var(--accent);
  outline-offset: -1px;
}

.version-row.is-selected:hover {
  background-color: var(--selected);
}

.version-row.is-dimmed {
  opacity: 0.42;
  filter: saturate(0.35);
}

.version-row.is-deleted-row:not(.is-selected) {
  outline: 1px solid color-mix(in srgb, var(--danger) 35%, var(--border));
}

.version-radio-input {
  position: absolute;
  width: 1px;
  height: 1px;
  margin: -1px;
  padding: 0;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.version-radio {
  flex: 0 0 16px;
  width: 16px;
  height: 16px;
  box-sizing: border-box;
  border-radius: var(--pill-radius);
  border: 1.5px solid var(--border-strong);
  background: var(--surface-2);
  display: grid;
  place-items: center;
  transition: border-color 0.15s ease, background-color 0.15s ease;
}

.version-radio.checked {
  border-color: var(--accent);
  background: var(--surface-1);
}

.version-radio.checked::after {
  content: '';
  width: 8px;
  height: 8px;
  border-radius: var(--pill-radius);
  background: var(--accent);
}

.version-content {
  flex: 1 1 auto;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.version-main-line {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.version-pill {
  flex: 0 0 auto;
  padding: 1px 6px;
  border-radius: var(--tiny-radius);
  font-size: 10px;
  font-weight: 600;
  text-transform: uppercase;
  white-space: nowrap;
}

.pill-remote,
.pill-local {
  background: var(--surface-3);
  color: var(--text-muted);
}

.version-title {
  color: var(--text);
  font-size: 14px;
  font-weight: 400;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.version-title.deleted-text {
  color: var(--danger);
}

.version-config-value {
  color: var(--text-muted);
  font-size: 12px;
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.version-trailing {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 0.5rem;
  flex-shrink: 0;
}

.version-assignee-avatar {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.version-status-pill {
  display: flex;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  min-width: 60px;
  padding: 0.4rem 0.5rem;
  border-radius: var(--normal-radius);
  font-size: 12px;
  font-weight: 700;
  text-transform: uppercase;
  color: black;
  white-space: nowrap;
  transition: all 0.2s ease-out;
}

.version-status-pill:hover {
  border-radius: var(--small-radius);
}

.version-subtitle {
  color: var(--text-muted);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.inline-error {
  color: var(--danger);
  font-size: 0.85rem;
  margin: 0;
}

.pop-up-actions {
  display: flex;
  gap: 8px;
  width: 100%;
  flex-shrink: 0;
  margin-top: auto;
}

.pop-up-actions-end {
  justify-content: flex-end;
}

@media (max-width: 680px) {
  .preview-header,
  .item-top-row {
    flex-direction: column;
    align-items: flex-start;
  }
}
</style>
