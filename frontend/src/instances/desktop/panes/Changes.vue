<template>
  <div class="general-pane-root">
      <div class="changelog-actions">
        <ActionButton :icon="getAppIcon('revert')" :label="$t('panes.discardAllChanges')" :showLabel="true" :buttonFunction="prepDiscardAll" :useDanger="true" :useOutline="true" :fullWidth="true" :useBackground="false" :isDisabled="isLoading || !hasChanges" />
        <ActionButton :icon="getAppIcon(getCloudIcon)" :label="$t('panes.syncNow')" :showLabel="true" :buttonFunction="syncNow" :useOutline="true" :fullWidth="true" :useBackground="false" :isDisabled="isLoading" />
      </div>
    <div v-if="hasChanges" class="changelog-scroll-container">

      <div v-if="summary.assets.length" class="changelog-group">
        <div class="changelog-group-header" @click="toggleGroup('assets')">
          <ActionButton :icon="getAppIcon('chevron-right')" :isMini="true" :isInactive="true" :class="{ 'chevron-expanded': expandedGroups.assets }" />
          <span class="changelog-group-title">{{ $t('panes.assets') }}</span>
          <span class="changelog-group-count">{{ summary.assets.length }}</span>
          <div class="menu-divider"></div>
        </div>

        <div v-if="expandedGroups.assets" class="changelog-group-items">
          <ChangeItem v-for="item in summary.assets" :key="item.id" :item="item" itemType="asset" :isLoading="isLoading" :activeOperationKey="activeOperationKey" @find="(id) => findItem(id, 'asset')" @discard="(id) => discardItem(id, 'asset')" @restore="(id) => restoreItem(id, 'asset')" @undoChild="undoChild" />
        </div>
      </div>

      <div v-if="summary.collections.length" class="changelog-group">
        <div class="changelog-group-header" @click="toggleGroup('collections')">
          <ActionButton :icon="getAppIcon('chevron-right')" :isMini="true" :isInactive="true" :class="{ 'chevron-expanded': expandedGroups.collections }" />
          <span class="changelog-group-title">{{ $t('panes.collections') }}</span>
          <span class="changelog-group-count">{{ summary.collections.length }}</span>
          <div class="menu-divider"></div>
        </div>

        <div v-if="expandedGroups.collections" class="changelog-group-items">
          <ChangeItem v-for="item in summary.collections" :key="item.id" :item="item" itemType="collection" :isLoading="isLoading" :activeOperationKey="activeOperationKey" @find="(id) => findItem(id, 'collection')" @discard="(id) => discardItem(id, 'collection')" @restore="(id) => restoreItem(id, 'collection')" @undoChild="undoChild" />
        </div>
      </div>

      <div v-if="summary.other.length" class="changelog-group">
        <div class="changelog-group-header" @click="toggleGroup('other')">
          <ActionButton :icon="getAppIcon('chevron-right')" :isMini="true" :isInactive="true" :class="{ 'chevron-expanded': expandedGroups.other }" />
          <span class="changelog-group-title">{{ $t('panes.other') }}</span>
          <span class="changelog-group-count">{{ summary.other.length }}</span>
          <div class="menu-divider"></div>
        </div>

        <div v-if="expandedGroups.other" class="changelog-group-items">
          <ChangeItem v-for="item in summary.other" :key="item.id" :item="item" itemType="other" :isLoading="isLoading" :activeOperationKey="activeOperationKey"
            @discard="() => discardOtherItem(item)" @restore="(id) => restoreItem(id, 'template')" />
        </div>
      </div>
    </div>

    <PageState v-else :message="emptyMessage" :illustration="illustration" />
  </div>
</template>

<script setup>
// imports
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import emitter from '@/lib/mitt';
import { navigateToBrowserItemById } from '@/lib/itemNavigation';
import { syncData } from '@/lib/sync';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import ChangeItem from '@/instances/desktop/components/ChangeItem.vue';
import PageState from '@/instances/common/components/PageState.vue';

// services
import { AssetService, CheckpointService, SyncService, TagService, TrashService } from '@/services';

// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useStudioStore } from '@/stores/studio';
import { useStageStore } from '@/stores/stages';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';

const iconStore = useIconStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const stage = useStageStore();
const studioStore = useStudioStore();
const trayStates = useTrayStates();
const userStore = useUserStore();

const { t } = useI18n();

// refs
const activeOperationKey = ref('');
const expandedGroups = reactive({ assets: true, collections: true, other: true });
const isLoading = ref(false);
const summary = ref({ assets: [], collections: [], other: [], total_count: 0 });

// computed properties
const emptyMessage = computed(() => isLoading.value ? t('panes.loadingChanges') : t('panes.noPendingChanges'));

const getCloudIcon = computed(() => {
  if (!studioStore.appOnline || projectStore.getActiveProject?.is_offline) return 'cloud-cancel';
  return 'cloud-up';
});

const hasChanges = computed(() => summary.value.total_count > 0);

const illustration = computed(() => '/page-states/resources.png');

// methods

// Reverts project to the remote version as of the last sync.
const revertChanges = async () => {
  if (stage.operationActive) return;
  modals.disableAllModals();
  notificationStore.cancleFunction = SyncService.CancelSync;
  notificationStore.canCancel = true;
  stage.operationActive = true;
  isLoading.value = true;
  try {
    await SyncService.DiscardAllChanges(
      projectStore.activeProject.uri,
      projectStore.getActiveProjectUrl,
    );
    projectStore.activeProject.is_unsynced = false;
    await projectStore.reloadActiveProject();
    await userStore.reloadCurrentUser();
    trayStates.refreshData();
    emitter.emit('refresh-browser');
    emitter.emit('replica-conflicts-changed');
    await loadChanges();
  } catch (error) {
    console.error(error.message);
    notificationStore.errorNotification(t('notifications.errorDiscardingChanges'), error);
  } finally {
    isLoading.value = false;
    stage.operationActive = false;
  }
};

// Discards changes for a single item.
const discardItem = async (itemId, itemType) => {
  if (stage.operationActive) return;
  stage.operationActive = true;
  activeOperationKey.value = `${itemType}:${itemId}`;
  isLoading.value = true;
  try {
    await SyncService.DiscardChanges(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, [itemId], itemType);
    notificationStore.addNotification(t('notifications.changeDiscarded'), '', 'success', false);
    await afterItemDiscard();
  } catch (error) {
    console.error(error);
    notificationStore.errorNotification(t('notifications.errorDiscardingChange'), error);
  } finally {
    activeOperationKey.value = '';
    isLoading.value = false;
    stage.operationActive = false;
  }
};

const discardOtherItem = async (item) => {
  if (stage.operationActive) return;
  stage.operationActive = true;
  activeOperationKey.value = `${item.source}:${item.id}`;
  isLoading.value = true;
  try {
    await SyncService.DiscardChanges(
      projectStore.activeProject.uri,
      projectStore.getActiveProjectUrl,
      [item.id],
      item.source,
    );
    notificationStore.addNotification(t('notifications.changeDiscarded'), '', 'success', false);
    await afterItemDiscard();
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorDiscardingChange'), error);
  } finally {
    activeOperationKey.value = '';
    isLoading.value = false;
    stage.operationActive = false;
  }
};

const afterItemDiscard = async () => {
  await projectStore.refreshUnsyncedState();
  await userStore.reloadCurrentUser();
  trayStates.refreshData();
  emitter.emit('refresh-browser');
  emitter.emit('replica-conflicts-changed');
  await loadChanges();
};

// Navigates to the item in the browser view.
const findItem = async (itemId, itemType) => {
  try {
    await navigateToBrowserItemById(itemId, itemType, {
      enterCollection: false,
      scroll: true,
    });
  } catch (error) {
    console.error(error);
    notificationStore.errorNotification(t('notifications.errorNavigatingToItem'), error);
  }
};

// Returns the app icon path for the given icon name.
const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

// Restores a trashed item back to its original state.
const restoreItem = async (itemId, itemType) => {
  if (stage.operationActive) return;
  stage.operationActive = true;
  activeOperationKey.value = `${itemType}:${itemId}`;
  isLoading.value = true;
  try {
    await TrashService.Restore(projectStore.activeProject.uri, itemId, itemType);
    notificationStore.addNotification(t('components.trashItem.itemRestored'), '', 'success', false);
    emitter.emit('refresh-browser');
    await loadChanges();
  } catch (error) {
    console.error(error);
    notificationStore.errorNotification(t('components.trashItem.errorRestoringItem'), error);
  } finally {
    activeOperationKey.value = '';
    isLoading.value = false;
    stage.operationActive = false;
  }
};

// Undoes a child change (restore deleted or remove added).
const undoChild = async (child) => {
  if (stage.operationActive) return;
  stage.operationActive = true;
  activeOperationKey.value = `${child.source}:${child.id}`;
  isLoading.value = true;
  try {
    const uri = projectStore.activeProject.uri;
    if (child.source === 'asset_checkpoint') {
      if (child.change_type === 'deleted') {
        await TrashService.Restore(uri, child.id, 'asset_checkpoint');
      } else {
        await CheckpointService.DeleteCheckpoint(uri, child.id);
      }
    } else if (child.source === 'asset_dependency') {
      await SyncService.DiscardAssetDependencyChange(
        uri,
        projectStore.getActiveProjectUrl,
        child.id,
      );
    } else if (child.source === 'collection_dependency') {
      await AssetService.RemoveCollectionDependency(uri, child.parent_id, child.ref_id);
    } else if (child.source === 'asset_checkpoint_tag') {
      await CheckpointService.DeleteCheckpointTag(uri, child.id);
    } else if (child.source === 'asset_tag') {
      await TagService.RemoveTagFromAsset(uri, child.parent_id, child.ref_id);
    }
    notificationStore.addNotification(t('notifications.changeDiscarded'), '', 'success', false);
    await afterItemDiscard();
  } catch (error) {
    console.error(error);
    notificationStore.errorNotification(t('notifications.errorDiscardingChange'), error);
  } finally {
    activeOperationKey.value = '';
    isLoading.value = false;
    stage.operationActive = false;
  }
};

// Loads the pending change summary from the backend.
const loadChanges = async () => {
  if (!projectStore.activeProject?.uri) return;
  isLoading.value = true;
  try {
    summary.value = await SyncService.GetPendingChanges(projectStore.activeProject.uri);
  } catch (error) {
    console.error(error);
    summary.value = { assets: [], collections: [], other: [], total_count: 0 };
  }
  isLoading.value = false;
};

// Shows the discard all confirmation modal.
const prepDiscardAll = () => {
  trayStates.popUpModalIcon = 'revert';
  trayStates.popUpModalTitle = t('panes.discardAllChanges');
  trayStates.popUpModalMessage = t('confirmations.discardAllChanges');
  trayStates.popUpModalFunction = revertChanges;
  modals.setModalVisibility('popUpModal', true);
};

// Triggers a sync operation.
const syncNow = async () => {
  await syncData();
  await loadChanges();
};

// Toggles the expanded state of a changelog group.
const toggleGroup = (group) => {
  expandedGroups[group] = !expandedGroups[group];
};

// lifecycle hooks
onMounted(() => {
  loadChanges();
  emitter.on('refresh-browser', loadChanges);
  emitter.on('project-unsynced-changed', loadChanges);
});

onUnmounted(() => {
  emitter.off('refresh-browser', loadChanges);
  emitter.off('project-unsynced-changed', loadChanges);
});
</script>

<style scoped>

.changelog-actions {
  display: flex;
  gap: .5rem;
  padding: .5rem 0;
  width: 100%;
}

.changelog-group {
  display: flex;
  flex-direction: column;
}

.changelog-group-count {
  font-size: 12px;
  opacity: .5;
  white-space: nowrap;
}

.changelog-group-header {
  display: flex;
  align-items: center;
  gap: .5rem;
  padding: .4rem .2rem;
  cursor: pointer;
  opacity: .5;
  transition: opacity .2s ease;
}

.changelog-group-header:hover {
  opacity: 1;
}

.changelog-group-items {
  display: flex;
  flex-direction: column;
  gap: .2rem;
  padding: .2rem 0;
}

.changelog-group-title {
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
}

.chevron-expanded {
  transform: rotate(90deg);
}

.changelog-scroll-container {
  display: flex;
  flex-direction: column;
  gap: .3rem;
  overflow-y: auto;
  padding: 0 .5rem;
  width: 100%;
  color: var(--text);
}

.changelog-scroll-container::-webkit-scrollbar {
  width: 4px;
}

.changelog-scroll-container::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.changelog-scroll-container::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
}
</style>
