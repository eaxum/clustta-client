<template>
  <div ref="popUpMenu" class="filter-menu-container">

    <ActionButton v-if="canOpenInCodeEditor && !settingsStore.openTextFilesInClustta" :icon="getAppIcon('code-bracket')" :showLabel="true" :fullWidth="true"
      :label="$t('common.openInClustta')" :buttonFunction="openInCodeEditor" />
    <ActionButton v-else-if="canOpenInCodeEditor" :icon="getAppIcon('launch')" :showLabel="true" :fullWidth="true"
      :label="$t('common.openExternally')" :buttonFunction="launchAssetWithCommand" />
    <ActionButton v-else-if="!platformStore.isWeb && userStore.canDo('pull_chunk') && !isWebLinkAsset" :icon="getAppIcon('launch')" :showLabel="true" :fullWidth="true"
      :label="$t('common.openWith')" :buttonFunction="launchAssetWithCommand" />

    <span v-if="!platformStore.isWeb && userStore.canDo('pull_chunk') && !isWebLinkAsset" class="menu-divider"></span>

    <ActionButton v-if="canUpdateAsset" :icon="getAppIcon('edit')" :showLabel="true" :fullWidth="true"
      :label="$t('common.rename')" shortcut="rename" :buttonFunction="renameAsset" />

    <ActionButton v-if="canUpdateAsset" :icon="getAppIcon('switches')" :showLabel="true"
      :fullWidth="true" :label="$t('common.edit')" shortcut="edit" :buttonFunction="editAsset" />

    <ActionButton v-if="!hideOnFilter && canCreateAsset && !isWebLinkAsset" :icon="getAppIcon('duplicate')" :showLabel="true"
      :fullWidth="true" :label="$t('common.duplicate')" shortcut="duplicate" :buttonFunction="duplicateAsset" />

    <ActionButton v-if="!platformStore.isWeb && canCreateAsset" :icon="getAppIcon('copy')" :showLabel="true"
      :fullWidth="true" :label="$t('menus.copyAsset')" shortcut="copy" :buttonFunction="copyAsset" />

    <ActionButton v-if="!platformStore.isWeb && canUpdateAsset" :icon="getAppIcon('scissors')" :showLabel="true"
      :fullWidth="true" :label="$t('menus.cutAsset')" shortcut="cut" :buttonFunction="cutAsset" />

    <!-- Copy to Project -->
    <ActionButton v-if="!platformStore.isWeb && canCreateAsset && canCopyToOtherProject" 
      :icon="getAppIcon('briefcase')" :showLabel="true"
      :fullWidth="true" :label="$t('menus.copyToProject')" :buttonFunction="copyToProject" />

    <!-- Move to Collection -->
    <ActionButton v-if="!hideOnFilter && !platformStore.isWeb && canUpdateAsset && !isWebLinkAsset"
      :icon="getAppIcon('folder-arrow-in')" :showLabel="true"
      :fullWidth="true" :label="$t('common.move')" :buttonFunction="moveToCollection" />

    <ActionButton v-if="isRemoteProject && !platformStore.isWeb && userStore.canDo('pull_chunk') && (asset.dependencies.length || asset.collection_dependencies.length)" :icon="getAppIcon('fetch')" :showLabel="true"
      :fullWidth="true" :label="$t('menus.buildWithDependencies')" :buttonFunction="buildWithDependencies" />

    <ActionButton v-if="isRemoteProject && canManageDependencies && !isWebLinkAsset" :icon="getAppIcon('dependency')" :showLabel="true"
      :fullWidth="true" :label="$t('menus.dependencyGraph')" :buttonFunction="goToDependencyGraph" />

    <!-- Go to Location -->
    <ActionButton v-if="hideOnFilter" :icon="getAppIcon('file-search')" :showLabel="true" :fullWidth="true"
      :label="$t('menus.goToAsset')" :buttonFunction="goToLocation" />

    <!-- Reveal in Explorer -->
    <span v-if="!platformStore.isWeb && !isWebLinkAsset" class="horizontal-flex">
      <ActionButton :icon="getAppIcon('folder-arrow-up-right')" :showLabel="true" :fullWidth="true" :label="showLabel"
        :buttonFunction="revealInExplorer" />
      <ActionButton :icon="getAppIcon('copy')" :showLabel="false" :fullWidth="false" @click="copyAssetPath('asset')"
        v-tooltip="$t('common.copyPath')" />
    </span>

    <!-- Copy Clustta deep link (dev/test) -->
    <ActionButton v-if="!isWebLinkAsset" :icon="getAppIcon('copy')" :showLabel="true" :fullWidth="true"
      :label="$t('menus.copyClusttaLink')" :buttonFunction="copyDeepLink" />

    <!-- Copy link asset URL -->
    <ActionButton v-if="isWebLinkAsset" :icon="getAppIcon('copy')" :showLabel="true" :fullWidth="true"
      :label="$t('menus.copyUrl')" :buttonFunction="copyAssetUrl" />

    <!-- Extract Archive -->
    <ActionButton v-if="!platformStore.isWeb && isArchive" :icon="getAppIcon('unarchive')" :showLabel="true" :fullWidth="true" 
      :label="$t('common.extract')" :buttonFunction="extractArchive" />

    <!-- Checkpoints -->
    <ActionButton v-if="!platformStore.isWeb && isAssetModified" :noFilter="true" :icon="getAppIcon('revert')" :confirmIcon="getAppIcon('info')" :useAlert="true" :showLabel="true" :fullWidth="true" :confirmInline="true" confirmationId="asset-revert"
      :label="$t('menus.revertFile')" :buttonFunction="revertAsset" />

    <!-- Sync Asset -->
    <ActionButton v-if="isRemoteProject && !asset.synced" :icon="getAppIcon('cloud-up')" :showLabel="true" :fullWidth="true"
      :label="$t('menus.syncAsset')" :buttonFunction="syncAsset" />

    <span v-if="canDeleteAsset || !isNotOnDisk" class="menu-divider"></span>

    <!-- Watch / Unwatch Asset -->
    <ActionButton v-if="isRemoteProject && asset?.id" :icon="getAppIcon(isAssetWatched ? 'eye' : 'eye-cancel')" :isActive="isAssetWatched" :showLabel="true" :fullWidth="true"
      :label="isAssetWatched ? $t('menus.unwatch') : $t('menus.watch')" :buttonFunction="toggleWatchAsset" />

    <!-- Free space -->
    <ActionButton :icon="getAppIcon('star')" :isActive="isAssetFavorited" :showLabel="true" :fullWidth="true"
      :label="isAssetFavorited ? $t('menus.unfavorite') : $t('menus.favorite')" :buttonFunction="toggleFavoriteAsset" />

    <ActionButton :icon="getAppIcon('two-drives')" :confirmIcon="getAppIcon('info')" v-if="!platformStore.isWeb && !isNotOnDisk" :showLabel="true" :fullWidth="true" :confirmInline="true" confirmationId="asset-free-space"
      :label="$t('common.freeUpSpace')" shortcut="freeUpSpace" :buttonFunction="freeUpSpace" />

    <!-- Delete Asset -->
    <ActionButton :icon="getAppIcon('trash')" :confirmIcon="getAppIcon('info')" :showLabel="true" :fullWidth="true" :label="$t('common.delete')" :confirmInline="true" confirmationId="asset-delete"
      v-if="canDeleteAsset" shortcut="delete" :buttonFunction="deleteAsset" />

  </div>

</template>

<script setup>
// imports
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { Clipboard } from '@wailsio/runtime';
import emitter from '@/lib/mitt';
import { navigateToBrowserItem } from '@/lib/itemNavigation';
import { canActOnAsset } from '@/lib/permissions';
import { isValidWeblink } from '@/lib/pointer';
import { useI18n } from 'vue-i18n';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';

// composables
import { useRevealLabel } from '@/composables/useRevealLabel';

// services
import { AssetService, CheckpointService, DashboardService, FSService, SyncService } from "@/services";
// stores
import { useAssetStore } from '@/stores/assets';
import { useCollectionStore } from '@/stores/collections';
import { useCommonStore } from '@/stores/common';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { useNotificationStore } from '@/stores/notifications';
import { usePaneStore } from '@/stores/panes';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useUserStore } from '@/stores/users';
import { useStudioStore } from '@/stores/studio';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useDashboardStore } from '@/stores/dashboard';
import { useSettingsStore } from '@/stores/settings';

const assetStore = useAssetStore();
const collectionStore = useCollectionStore();
const commonStore = useCommonStore();
const iconStore = useIconStore();
const menu = useMenu();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const panes = usePaneStore();
const platformStore = usePlatformStore();
const projectStore = useProjectStore();
const stage = useStageStore();
const userStore = useUserStore();
const studioStore = useStudioStore();
const codeEditor = useCodeEditorStore();
const dashboardStore = useDashboardStore();
const settingsStore = useSettingsStore();
const { t } = useI18n();
const { showLabel } = useRevealLabel();

// refs
const popUpMenu = ref(null);
const canOpenInCodeEditor = ref(false);
const isAssetWatched = ref(false);

// props
const props = defineProps({
  top: Number,
  left: Number,
});

const emit = defineEmits(['clicked']);

// computed
// Returns the selected asset.
const asset = computed(() => {
  return assetStore.selectedAsset;
});

// Asset actions require both the role capability and parent collection scope.
const canUpdateAsset = computed(() => canActOnAsset('update_asset', asset.value));
const canCreateAsset = computed(() => canActOnAsset('create_asset', asset.value));
const canDeleteAsset = computed(() => canActOnAsset('delete_asset', asset.value));
const canManageDependencies = computed(() => canActOnAsset('manage_dependencies', asset.value));

// Checks if the asset can be copied to other projects.
const canCopyToOtherProject = computed(() => {
  const hasOtherDownloadedProjects = projectStore.projects.filter(project => 
    project.is_downloaded && 
    project.uri !== projectStore.activeProject?.uri
  ).length > 0;
  const assetIsNormal = asset.value?.file_status === 'normal';
  return hasOtherDownloadedProjects && assetIsNormal && studioStore.isStudioAdmin;
});

// Checks if any filters are active.
const filtersActive = computed(() => {
  const assigneeFilters = commonStore.hasAssignees || commonStore.noAssignees;
  const collectionFilters = commonStore.collectionFilters.length > 0;
  const assetFilters = commonStore.assetFilters.length > 0;
  const resourceFilters = commonStore.resourceFilters.length > 0;
  const generalFilter = isFilterActive('general');
  return assigneeFilters || collectionFilters || assetFilters || resourceFilters || generalFilter;
});

const hideOnFilter = computed(() => commonStore.viewSearchQuery || filtersActive.value);

// Checks if there are collections to move to or the asset is in a collection (can move to root).
const hasCollections = computed(() => {
  const collectionsExist = collectionStore.getCollections.length > 0;
  const assetHasParent = !!asset.value?.parent_id;
  return collectionsExist || assetHasParent;
});

// Checks if the selected asset is an archive.
const isArchive = computed(() => {
  const archiveFormats = ['.zip', '.rar', '.7z', '.tar', '.gz', '.bz2'];
  const extension = asset.value?.extension?.toLowerCase() || '';
  return archiveFormats.includes(extension);
});

// Checks if the asset has been modified.
const isAssetModified = computed(() => {
  return assetStore.selectedAsset.file_status === 'modified';
});

// Checks if the asset is not on disk.
const isNotOnDisk = computed(() => {
  return asset.value?.file_status === 'fetchable';
});

// Checks if the selected asset points to a web URL.
const isWebLinkAsset = computed(() => {
  return !!asset.value?.is_link && isValidWeblink(asset.value.pointer);
});

// Checks if the active project is remote.
const isRemoteProject = computed(() => {
  return projectStore.activeProject?.has_remote;
});

const isAssetFavorited = computed(() => (
  dashboardStore.isFavorite(asset.value?.id, projectStore.activeProject?.id || '')
));

const toggleFavoriteAsset = async () => {
  const item = asset.value;
  if (!item?.id) return;
  const project = projectStore.activeProject;
  const studio = projectStore.selectedStudio;
  await dashboardStore.toggleFavorite({
    id: item.id,
    item_type: 'asset',
    studio_id: studio?.id || (studio?.name === 'Personal' ? 'personal' : ''),
    studio_name: studio?.name || 'Personal',
    project_id: project?.id || '',
    project_name: project?.name || '',
    name: item.name ? `${item.name}${item.extension || ''}` : 'Untitled',
    local_path: item.pointer || item.file_path || '',
    remote_uri: project?.uri || '',
  });
  menu.hideContextMenu();
};

const loadAssetWatchState = async () => {
  const projectId = projectStore.activeProject?.id || '';
  const assetId = asset.value?.id || '';
  if (!isRemoteProject.value || !projectId || !assetId) {
    isAssetWatched.value = false;
    return;
  }
  try {
    const sub = await DashboardService.GetAssetSubscription(projectId, assetId);
    const assigned = asset.value?.assignee_id && asset.value.assignee_id === userStore.user?.id;
    isAssetWatched.value = Boolean(sub?.subscribed || (assigned && !sub?.muted));
  } catch {
    isAssetWatched.value = false;
  }
};

const toggleWatchAsset = async () => {
  const projectId = projectStore.activeProject?.id || '';
  const assetId = asset.value?.id || '';
  if (!projectId || !assetId) return;
  const nextSubscribed = !isAssetWatched.value;
  const assigned = asset.value?.assignee_id && asset.value.assignee_id === userStore.user?.id;
  const muted = !nextSubscribed && Boolean(assigned);
  isAssetWatched.value = nextSubscribed;
  try {
    await DashboardService.SetAssetSubscription(projectId, assetId, nextSubscribed, muted);
  } catch (error) {
    isAssetWatched.value = !nextSubscribed;
    notificationStore.errorNotification(t('common.error'), error);
  }
  menu.hideContextMenu();
};

// methods
// Emits asset data updates to Browser and VirtuaItem components.
const emitAssetUpdates = (assetId, updates) => {
  const updateData = { itemId: assetId, updates };
  emitter.emit('update-root-data', updateData);
};

// Builds the asset with all its transitive dependencies (assets and collections),
// resolved on the backend so the full graph is expanded and de-duplicated.
const buildWithDependencies = () => {
  if (!userStore.canDo('pull_chunk')) return;
  const rootAssetId = asset.value?.id;
  if (!rootAssetId) return;
  menu.hideContextMenu();
  modals.openDependencyBuildPlan(rootAssetId);
};

// Copies the asset path to clipboard.
const copyAssetPath = async (pathType) => {
  let asset = assetStore.selectedAsset;
  let assetPath = asset.file_path;
  assetPath = assetPath.replace(/\\/g, '/');
  let assetDir = assetPath.split('/').slice(0, -1).join('/');
  let resourcesFolder = assetDir + '/resources';
  let outputPath = assetDir + '/output';
  if (pathType === 'resources') {
    assetPath = resourcesFolder;
  } else if (pathType === 'output') {
    assetPath = outputPath;
  }
  await Clipboard.SetText(assetPath);
  notificationStore.addNotification(t('notifications.pathCopied'), "", "success");
  menu.hideContextMenu();
};

// Shows the copy to project sub-menu.
const copyToProject = () => {
  menu.showSubMenu('assetMenu', {
    type: 'projects',
    title: t('menus.selectProject')
  });
};

// Copies the selected asset into the internal item clipboard.
const copyAsset = () => {
  if (platformStore.isWeb || !canCreateAsset.value) return;
  stage.cutItems = [];
  stage.copiedItems = [asset.value];
  menu.hideContextMenu();
};

// Cuts the selected asset into the internal item clipboard.
const cutAsset = () => {
  if (platformStore.isWeb || !canUpdateAsset.value) return;
  stage.copiedItems = [];
  stage.cutItems = [asset.value];
  menu.hideContextMenu();
};

// Builds clustta://open?studio=...&project=...&asset=... and copies it to the clipboard.
const copyDeepLink = async () => {
  const selectedAsset = assetStore.selectedAsset;
  const project = projectStore.activeProject;
  if (!selectedAsset || !project) {
    menu.hideContextMenu();
    return;
  }

  const params = new URLSearchParams();
  const studioName = projectStore.selectedStudio?.name;
  if (studioName) params.set('studio', studioName);
  params.set('project', project.id);
  params.set('asset', selectedAsset.id);

  const deepLink = `clustta://open?${params.toString()}`;
  await Clipboard.SetText(deepLink);
  notificationStore.addNotification(t('notifications.pathCopied'), deepLink, 'success');
  menu.hideContextMenu();
};

// Copies the selected link asset's URL to clipboard.
const copyAssetUrl = async () => {
  const selectedAsset = assetStore.selectedAsset;
  if (!selectedAsset || !isValidWeblink(selectedAsset.pointer)) {
    menu.hideContextMenu();
    return;
  }

  await Clipboard.SetText(selectedAsset.pointer);
  notificationStore.addNotification(t('notifications.urlCopied'), selectedAsset.pointer, 'success');
  menu.hideContextMenu();
};

// Deletes the selected asset.
const deleteAsset = async () => {
  if (!canDeleteAsset.value) return;
  let assetId = assetStore.selectedAsset.id;
  let longMessage = t('notifications.movedToTrash', { item: assetStore.selectedAsset.name });
  panes.setPaneVisibility('projectDetails', true);
  menu.hideContextMenu();
  assetStore.selectedAsset = null;
  AssetService.DeleteAsset(projectStore.activeProject.uri, assetId, true)
    .then(async () => {
      assetStore.selectedAsset = null;
      stage.markedItems = [];
      projectStore.refreshActiveProject();
      emitter.emit('refresh-browser');
    })
    .catch((error) => {
      notificationStore.errorNotification(t('notifications.assetFailedToDelete'), error);
    });
  notificationStore.addNotification(t('notifications.movedToTrash', { item: 'Asset' }), longMessage, "success", true);
};

// Duplicates the selected asset.
const duplicateAsset = async () => {
  if (!canCreateAsset.value) return;
  menu.hideContextMenu();
  
  try {
    stage.operationActive = true;
    let selectedAsset = assetStore.selectedAsset;
    
    await AssetService.DuplicateAsset(projectStore.activeProject.uri, selectedAsset.id, '')
      .then(async (duplicatedAsset) => {
        if (selectedAsset.file_path && duplicatedAsset.file_path) {
          try {
            await FSService.DuplicateFile(selectedAsset.file_path, duplicatedAsset.file_path);
          } catch (fileError) {
            console.error('Error duplicating physical file:', fileError);
          }
        }
        
        emitter.emit('refresh-browser');
        assetStore.selectAsset(duplicatedAsset);
        stage.selectedItem = duplicatedAsset;
        stage.markedItems = [duplicatedAsset.id];
        stage.lastSelectedItemId = "";
        stage.firstSelectedItemId = duplicatedAsset.id;
        
        notificationStore.addNotification(t('notifications.assetDuplicated'), t('notifications.assetDuplicated'), 'success');
      });
  } catch (error) {
    console.error('Error duplicating asset:', error);
    notificationStore.errorNotification(t('notifications.failedToDuplicateAsset'), error);
  } finally {
    stage.operationActive = false;
  }
};

// Opens the edit asset modal.
const editAsset = () => {
  if (!canUpdateAsset.value) return;
  modals.setModalVisibility('editAssetModal', true);
  menu.hideContextMenu();
};

// Extracts the archive file.
const extractArchive = async () => {
  menu.hideContextMenu();
  
  try {
    const selectedAsset = assetStore.selectedAsset;
    
    if (selectedAsset.file_status === 'fetchable') {
      notificationStore.errorNotification(t('notifications.cannotExtract'), t('notifications.fileMustBeDownloaded'));
      return;
    }
    
    const filePath = selectedAsset.file_path;
    
    if (!await FSService.Exists(filePath)) {
      notificationStore.errorNotification(t('notifications.cannotExtract'), t('notifications.archiveNotFound'));
      return;
    }
    
    await FSService.ExtractAll(filePath)
      .then(() => {
        notificationStore.addNotification(t('notifications.archiveExtracted'), t('notifications.archiveExtracted', { name: selectedAsset.name }), 'success');
      })
      .catch((error) => {
        console.error('Error extracting archive:', error);
        notificationStore.errorNotification(t('notifications.failedToExtractArchive'), error);
      });
  } catch (error) {
    console.error('Error extracting archive:', error);
    notificationStore.errorNotification(t('notifications.failedToExtractArchive'), error);
  }
};

// Frees up space by deleting the asset file.
const freeUpSpace = async () => {
  let asset = assetStore.selectedAsset;
  let assetDir = asset.file_path.replace(/\\/g, '/');
  if (!await codeEditor.prepareForDestructiveOperation([assetDir])) return;
  await FSService.DeleteFile(assetDir)
    .then(() => {
      asset.file_status = 'fetchable';
      assetStore.fetchableAssetsPath.push(asset.asset_path + asset.extension);
      assetStore.outdatedAssetsPath = assetStore.outdatedAssetsPath.filter(assetPath => assetPath !== asset.asset_path + asset.extension);
      assetStore.modifiedAssetsPath = assetStore.modifiedAssetsPath.filter(assetPath => assetPath !== asset.asset_path + asset.extension);
      emitter.emit('refresh-browser');
    })
    .catch((error) => {
      console.error(error);
    });
  menu.hideContextMenu();
};

// Returns the icon path for a given icon name.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Opens the dependency graph modal.
const goToDependencyGraph = () => {
  if (!canManageDependencies.value) return;
  modals.setModalVisibility('dependencyGraphModal', true);
  menu.hideContextMenu();
};

// Navigates to the asset's location in the browser.
const goToLocation = async () => {
  menu.hideContextMenu();
  const selectedAsset = assetStore.selectedAsset;
  if (!selectedAsset?.id) return;

  try {
    await navigateToBrowserItem(selectedAsset, {
      itemType: 'asset',
      scroll: true,
    });
  } catch (error) {
    console.error('Error navigating to location:', error);
    notificationStore.errorNotification(t('notifications.failedToNavigate'), error);
  }
};

// Checks if a specific filter type is active.
const isFilterActive = (filter) => {
  if (filter.includes('general')) {
    const isActive = commonStore.showCollections && commonStore.showAssets
      && commonStore.showUntracked && commonStore.showTasks
      && commonStore.showResources && commonStore.showChildCollections
      && commonStore.showChildAssets && commonStore.showDependencies && !commonStore.onlyAssets && !commonStore.onlyCollections;
    return !isActive;
  } else if (filter.includes('collection')) {
    return commonStore.collectionFilters.some((item) => item.type === filter);
  } else if (filter.includes('assignation')) {
    const assigneeFilters = commonStore.hasAssignees || commonStore.noAssignees;
    const assignationFilters = commonStore.assetFilters.some((item) => item.type === filter);
    return assigneeFilters || assignationFilters;
  } else {
    return commonStore.assetFilters.some((item) => item.type === filter);
  }
};

// Launches the asset with the system's default application.
const launchAssetWithCommand = async () => {
  let asset = assetStore.selectedAsset;
  if (asset.is_link && isValidWeblink(asset.pointer)) {
    Browser.OpenURL(asset.pointer);
  } else {
    let file_path = asset.pointer ? asset.pointer : asset.file_path;
    if (await FSService.Exists(file_path)) {
      FSService.LaunchFileWith(file_path);
    } else {
      CheckpointService.Revert(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, [asset.id])
        .then(async () => {
          let fileStatus = await assetStore.getAssetFileStatus(asset);
          asset.file_status = fileStatus;
          FSService.LaunchFileWith(file_path);
        })
        .catch((error) => {
          console.error(error);
          notificationStore.errorNotification("Error Fetching Asset", error);
        });
    }
  }
  menu.hideContextMenu();
};

const openInCodeEditor = async () => {
  const selectedAsset = assetStore.selectedAsset;
  await codeEditor.openDocument(selectedAsset.pointer || selectedAsset.file_path, selectedAsset, true);
  menu.hideContextMenu();
};

// Shows the move to collection sub-menu.
const moveToCollection = () => {
  if (!canUpdateAsset.value) return;
  menu.subMenuState.selectedAssetIds = [assetStore.selectedAsset.id];
  menu.subMenuState.startingCollectionId = assetStore.selectedAsset.collection_id || '';
  menu.showSubMenu('assetMenu', {
    type: 'move-to-collection',
    title: t('menus.selectCollection')
  });
};

// Emits event to rename the asset.
const renameAsset = () => {
  if (!canUpdateAsset.value) return;
  emitter.emit('renameAsset');
  menu.hideContextMenu();
};

// Reverts the asset to its last checkpointed state.
const revertAsset = async () => {
  const asset = assetStore.selectedAsset;
  if (!await codeEditor.prepareForDestructiveOperation([asset.file_path])) return;
  let assetId = asset.id;
  CheckpointService.Revert(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, [assetId])
    .then(() => {
      assetStore.selectedAsset.file_status = "normal";
    })
    .catch((error) => {
      notificationStore.errorNotification(t('notifications.failedToRevertAsset'), error);
    });
  menu.hideContextMenu();
};

// Syncs the selected asset (including checkpoints and chunks) to the server.
const syncAsset = () => {
  const assetId = assetStore.selectedAsset.id;
  if (!assetId || !projectStore.activeProject?.has_remote) return;
  menu.hideContextMenu();
  SyncService.SyncAsset(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, assetId)
    .then(() => {
      assetStore.selectedAsset.synced = true;
      emitAssetUpdates(assetId, [
        { property: 'synced', value: true }
      ]);
      notificationStore.addNotification(t('common.sync'), t('notifications.assetSyncedSuccessfully'), 'success');
    })
    .catch((error) => {
      console.error(error);
      notificationStore.errorNotification(t('notifications.errorSyncingAsset'), error);
    });
};

// Reveals the asset in the file explorer.
const revealInExplorer = async () => {
  menu.hideContextMenu();
  const assetId = assetStore.selectedAsset.id;

  if (assetStore.selectedAsset.file_status == "fetchable") {
    await CheckpointService.Revert(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, [assetId])
      .then(async () => {
        const selectedAsset = assetStore.selectedAsset;
        assetStore.fetchableAssetsPath = assetStore.fetchableAssetsPath.filter(assetPath => assetPath !== selectedAsset.asset_path + selectedAsset.extension);
        assetStore.outdatedAssetsPath = assetStore.outdatedAssetsPath.filter(assetPath => assetPath !== selectedAsset.asset_path + selectedAsset.extension);
        emitter.emit('get-project-data');
      })
      .catch((error) => {
        notificationStore.errorNotification(t('notifications.errorDownloadingAsset'), error);
        console.error(error);
      });
  }
  AssetService.RevealAsset(projectStore.activeProject.uri, assetStore.selectedAsset.id);
};

// lifecycle hooks
onMounted(async () => {
  menu.popUpMenuWidth = popUpMenu.value.getBoundingClientRect().width;
  menu.popUpMenu = popUpMenu.value;
  loadAssetWatchState();
  const selectedAsset = assetStore.selectedAsset;
  const filePath = selectedAsset?.pointer || selectedAsset?.file_path;
  if (!filePath || !await FSService.Exists(filePath)) return;
  const classification = await FSService.ClassifyCodeFile(
    projectStore.activeProject.uri,
    filePath,
  );
  canOpenInCodeEditor.value = classification.text;
});

onBeforeUnmount(() => {
  menu.popUpMenuWidth = popUpMenu.value.getBoundingClientRect().width;
  menu.popUpMenuHeight = popUpMenu.value.getBoundingClientRect().height;
});
</script>

<style scoped>
@import "@/assets/desktop.css";
@import "@/assets/menu.css";

</style>
