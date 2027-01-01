<template>
  
  <div v-if="contextAsset" class="general-pane-root">
    <div class="general-pane-container">

      <div v-if="showAssetThumbnail" class="collection-thumb-container asset-thumb-preview">
        <div class="collection-thumb">
          <img class="screenshot-thumb" :src="displayThumbnail">
        </div>
        <div class="asset-thumb-expand" v-stop-propagation>
          <ActionButton :icon="getAppIcon('arrows-expand')" v-tooltip="$t('common.viewImage')" :buttonFunction="openImageViewer" />
        </div>
      </div>

      <div class="pane-parameter-section">
        <div class="action-bar" v-if="canEditAssetDetails || (isRemoteProject && contextAsset?.id)">

          <div v-if="canUpdateAsset" class="action-bar-section">
            <ActionButton :isInactive="true" :icon="getAppIcon('file-plus')" :label="$t('panes.type')" />
            <DropDownBox :items="assetTypeOptions" :selectedItem="contextAsset?.asset_type_name"
              :onSelect="changeAssetType" :fixedWidth="true" />
          </div>

          <div v-if="canChangeAssetStatus && !contextAsset.is_resource" class="action-bar-section">
            <ActionButton :isInactive="true" :icon="getAppIcon('clock')" :label="$t('panes.status')" />
            <DropDownBox :items="projectStatuses" :selectedItem="contextAsset.status_short_name"
              :onSelect="setStatus" :fixedWidth="true" />
          </div>

          <div v-if="canUpdateAsset && !contextAsset.assignee_id" class="action-bar-section">
            <ActionButton :isInactive="true" :icon="getAppIcon('kanban')" :label="$t('panes.task')" />

            <ToggleSwitch v-tooltip="!contextAsset.is_resource ? $t('panes.unsetAsTask') : $t('panes.setAsTask')"
              @click="toggleIsTask" :switchValueProp="!contextAsset.is_resource" />
          </div>

          <div v-if="isRemoteProject && contextAsset?.id" class="action-bar-section">
            <ActionButton
              :icon="getAppIcon(isAssetWatched ? 'eye' : 'eye-cancel')"
              :label="isAssetWatched ? $t('menus.unwatch') : $t('menus.watch')"
              :showLabel="true"
              :isActive="isAssetWatched"
              :buttonFunction="toggleWatchAsset"
            />
          </div>

        </div>

        <span v-if="canEditAssetDetails || (isRemoteProject && contextAsset?.id)" class="menu-divider"></span>

        <div class="asset-details">
          <div v-if="latestCheckpoint?.source_checkpoint_id" class="pane-parameter-detail">
            <div class="simple-text-key">Source</div>
            <div v-if="sourceAsset" class="asset-source-actions">
              <AssetItem class="asset-source" :item="sourceAsset" :hideExtension="true"
                :showBadge="false" variant="compact" />
              <ActionButton :icon="getAppIcon('file-search')"
                v-tooltip="$t('menus.goToAsset')" :buttonFunction="goToSource" />
            </div>
            <div v-else class="simple-text-value">Source unavailable</div>
          </div>

          <div class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ $t('panes.parent') }}
            </div>
            <div class="simple-text-value">
              {{ contextAsset.collection_name }}
            </div>
          </div>

          <div v-if="assetIntegrationDetails" class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ assetIntegrationDetails.integration_name }}
            </div>
            <div v-if="!assetIntegrationDetails.mapped" class="simple-text-value">
              {{ $t('integrations.notLinked') }}
            </div>
            <div v-else class="pane-parameter-actions">
              <ActionButton v-if="assetIntegrationDetails.external_url" :icon="showInIntegrationIcon" :label="showInIntegrationLabel" :showLabel="true" v-tooltip="showInIntegrationLabel" :buttonFunction="openIntegrationLink" />
              <ActionButton v-if="userStore.canDo('manage_integrations')" :icon="getAppIcon('plug-cancel')" v-tooltip="$t('integrations.unlinkAssetTooltip', { integration: assetIntegrationDetails.integration_name })" :buttonFunction="confirmUnlinkIntegration" />
            </div>
          </div>

          <div v-if="!contextAsset.is_link" class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ $t('panes.extension') }}
            </div>
            <div class="simple-text-value">
              {{ contextAsset.extension }}
            </div>
          </div>

          <div v-if="imageResolution" class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ $t('panes.resolution') }}
            </div>
            <div class="simple-text-value">
              {{ imageResolution }}
            </div>
          </div>

          <div v-if="!contextAsset.is_resource" class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ $t('panes.assignedTo') }}
            </div>
            <div v-if="assignedUser" class="asset-assignee-actions">
              <AssigneeItem v-stop-propagation class="asset-assignee" :assigneeId="assignedUser.id"
                :name="userFullName" :userPhoto="assignedUser.photo" :avatarColor="assignedUserAvatarColor"
                :isLoading="isUnassigning" @click="showAllAssets" v-tooltip="$t('panes.seeAllAssets')" />
              <ActionButton v-if="canUnassignAsset" :icon="getAppIcon('person-minus')"
                :ariaLabel="`${$t('common.unassign')}: ${contextAsset.name}`"
                :buttonFunction="unassignAsset" v-tooltip="$t('common.unassign')" />
            </div>
            <div v-else class="simple-text-value">
              {{ userFullName }}
            </div>
          </div>

          <div v-if="!contextAsset.is_link" class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ $t('panes.checkpointComment') }}
            </div>
            <div class="simple-text-value">
              {{ checkpointVersionedLabel(lastCheckpoint.comment, lastCheckpoint.version_number) }}
            </div>
          </div>

          <div v-if="!contextAsset.is_link"
            class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ $t('panes.checkpointDate') }}
            </div>
            <div class="simple-text-value">
              {{ formatMtime(lastCheckpoint.created_at) }}
            </div>
          </div>
          

          <div v-if="!contextAsset.is_link" class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ $t('panes.location') }}
            </div>
              <div class="simple-text-value truncate-path" v-tooltip="contextAsset.file_path">
                {{ contextAsset.file_path }}
              </div>
              <div v-if="!platformStore.isWeb" class="pane-parameter-actions">
                <ActionButton :icon="getAppIcon('copy')" v-tooltip="$t('common.copyPath')" @click="copyAssetPath('asset')"/>
                <ActionButton :icon="getAppIcon('folder-arrow-up-right')" v-tooltip="revealLabel" :buttonFunction="revealInExplorer"/>
              </div>
          </div>

          <div v-if="!contextAsset.is_link" class="pane-parameter-detail">
            <div class="simple-text-key">
              {{ $t('panes.fileState') }}
            </div>
            <div class="simple-text-value">
              {{ contextAsset.file_status }}
            </div>
          </div>

          <div v-if="!contextAsset.is_link" class="pane-parameter-detail">
          <div class="simple-text-key">
          {{ $t('panes.size') }}
          </div>
          <div class="simple-text-value">
            {{  assetSize }}
          </div>
        </div>

          <div class="pane-parameter-detail">
            <div class="simple-text-key">
              ID
            </div>
            <div class="simple-text-value truncate-path" v-tooltip="contextAsset.id">
              {{ contextAsset.id }}
            </div>
            <div class="pane-parameter-actions">
              <ActionButton :icon="getAppIcon('copy')" v-tooltip="$t('common.copyId')" @click="copyAssetId" />
            </div>
          </div>

          <div class="pane-parameter-detail tag-parameter">
            <div class="simple-text-key tag-key">
              {{ $t('panes.tags') }}
            </div>
            

            <div class="tag-section">
              <div class="asset-tag-list">
                <Chip v-for="tag in assetTags" :key="tag.id" :label="tag.name" :readonly="!canUpdateAsset" :onRemove="() => removeTag(tag)" />
                <Chip v-if="canUpdateAsset && !showTagInput" :icon="getAppIcon('plus-circle')" :label="$t('panes.addTag')" :isStatic="false" :readonly="true" @click="openTagInput" />
                <span v-if="canUpdateAsset && showTagInput" class="tag-input-chip">
                  <input ref="tagInput" v-model="tagInputValue" class="tag-chip-input" type="text" :placeholder="$t('panes.addTag')" :size="Math.max(tagInputValue.length, 6)" @keydown.enter.prevent="addTag" @keydown.escape.prevent="closeTagInput" />
                  <ActionButton :icon="getAppIcon('check')" v-tooltip="$t('common.confirm')" @click="addTag" />
                  <ActionButton :icon="getAppIcon('close')" v-tooltip="$t('common.close')" @click="closeTagInput" />
                </span>
              </div>
            </div>

          </div>
        </div>

      </div>

      

    </div>
  </div>



</template>

<script setup>
// imports
import { ref, computed, onMounted, watch, onBeforeUnmount, nextTick } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRevealLabel } from '@/composables/useRevealLabel';
import { usePaneAssetContext } from '@/composables/usePaneItemContext';
import { FSService, TagService } from '@/services';
import { Browser, Clipboard } from '@wailsio/runtime';
import utils from '@/services/utils';
import { checkpointVersionedLabel } from '@/lib/checkpointVersion';
import emitter from '@/lib/mitt';
import { useAssetThumbnail, getFileTypeIcon } from '@/composables/useAssetThumbnail';
import { navigateToBrowserItem } from '@/lib/itemNavigation';
import { canActOnAsset } from '@/lib/permissions';

// store imports
import { useProjectStore } from '@/stores/projects';
import { useUserStore } from '@/stores/users';
import { useStageStore } from '@/stores/stages';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useAssetStore } from '@/stores/assets';
import { useStatusStore } from '@/stores/status';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useCommonStore } from '@/stores/common';
import { usePlatformStore } from '@/stores/platform';
import { useTagStore } from '@/stores/tags';
import { useTrayStates } from '@/stores/TrayStates';
import { useCodeEditorStore } from '@/stores/codeEditor';

// services
import { AssetService, CheckpointService, DashboardService, IntegrationService } from "@/services";

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import AssetItem from '@/instances/desktop/components/AssetItem.vue';
import Chip from '@/instances/common/components/Chip.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import AssigneeItem from '@/instances/common/components/AssigneeItem.vue';

// stores
const assetStore = useAssetStore();
const contextAsset = usePaneAssetContext();
const stage = useStageStore();
const userStore = useUserStore();
const modals = useDesktopModalStore();
const statusStore = useStatusStore();
const projectStore = useProjectStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const commonStore = useCommonStore();
const platformStore = usePlatformStore();
const tagStore = useTagStore();
const trayStates = useTrayStates();
const codeEditor = useCodeEditorStore();
const { t } = useI18n();
const { revealLabel } = useRevealLabel();

// refs
const assetTags = ref([]);
const assetIntegrationDetails = ref(null);
const multiStatusChange = ref(false);
const latestCheckpoint = ref(null);
const sourceAsset = ref(null);
const goToSource = async () => {
  const asset = sourceAsset.value;
  if (!asset) return;
  try {
    await navigateToBrowserItem(asset, { itemType: 'asset', scroll: true });
  } catch (error) {
    notificationStore.errorNotification('Unable to navigate to source', error);
  }
};
const numberOfSelectedAssets = ref(0);
const showTagInput = ref(false);
const tagInputValue = ref('');
const tagInput = ref(null);
const isUnassigning = ref(false);
const isAssetWatched = ref(false);

const isRemoteProject = computed(() => {
  const studio = projectStore.selectedStudio;
  if (studio?.name && studio.name !== 'Personal') return true;
  return Boolean(projectStore.activeProject?.has_remote);
});

const loadAssetWatchState = async () => {
  const projectId = projectStore.activeProject?.id || '';
  const assetId = contextAsset.value?.id || '';
  if (!isRemoteProject.value || !projectId || !assetId) {
    isAssetWatched.value = false;
    return;
  }
  try {
    const sub = await DashboardService.GetAssetSubscription(projectId, assetId);
    const assigned = contextAsset.value?.assignee_id && contextAsset.value.assignee_id === userStore.user?.id;
    isAssetWatched.value = Boolean(sub?.subscribed || (assigned && !sub?.muted));
  } catch {
    isAssetWatched.value = false;
  }
};

const toggleWatchAsset = async () => {
  const projectId = projectStore.activeProject?.id || '';
  const assetId = contextAsset.value?.id || '';
  if (!projectId || !assetId) return;
  const nextSubscribed = !isAssetWatched.value;
  const assigned = contextAsset.value?.assignee_id && contextAsset.value.assignee_id === userStore.user?.id;
  const muted = !nextSubscribed && Boolean(assigned);
  isAssetWatched.value = nextSubscribed;
  try {
    await DashboardService.SetAssetSubscription(projectId, assetId, nextSubscribed, muted);
    emitter.emit('activity-subscription-changed', { project_id: projectId });
  } catch (error) {
    isAssetWatched.value = !nextSubscribed;
    notificationStore.errorNotification(t('common.error'), error);
  }
};

// computed properties
const assetTypeOptions = computed(() => {
  return assetStore.getAssetTypes.map((type) => ({
    id: type.id,
    name: type.name,
    icon: type.icon ? getAppIcon(type.icon) : null,
  }));
});

const projectStatuses = computed(() => {
  return statusStore.statuses
    .filter((status) => status.short_name !== 'done' || userStore.canDo('set_done_asset'))
    .filter((status) => status.short_name !== 'retake' || userStore.canDo('set_retake_asset'))
    .map((status) => status.short_name.toUpperCase());
});

const canUpdateAsset = computed(() => {
  return canActOnAsset('update_asset', contextAsset.value);
});

const canChangeAssetStatus = computed(() => {
  return canActOnAsset('change_status', contextAsset.value);
});

const canEditAssetDetails = computed(() => {
  return canUpdateAsset.value || canChangeAssetStatus.value;
});

const showInIntegrationLabel = computed(() => {
  const integrationName = assetIntegrationDetails.value?.integration_name || 'integration';
  return `Show in ${integrationName}`;
});

const showInIntegrationIcon = computed(() => {
  return getAppIcon(assetIntegrationDetails.value?.integration_icon || 'website');
});

const singleAsset = computed(() => {
  numberOfSelectedAssets.value = stage.markedAssets.length;
  const isSingleAsset = stage.activeStage === 'codeEditor'
    ? !!contextAsset.value
    : stage.markedAssets.length <= 1 && !!contextAsset.value;
  return isSingleAsset
});

const selectedAssetName = computed(() => {
  if (contextAsset.value) {
    return singleAsset.value ? contextAsset.value.name : t('panes.multipleAssetsSelected')
  }
});

const selectedAssetIcon = computed(() => {
  if (contextAsset.value) {
    return singleAsset.value ? contextAsset.value.icon : '/icons/categories.svg'
  }
});

// Whether the selected asset is an image file (controls on-disk thumbnail loading).
const isImageAsset = computed(() => {
  const asset = contextAsset.value;
  return !!asset && singleAsset.value && getFileTypeIcon(asset) === 'image';
});

// Reactive on-disk thumbnail for image assets (embedded preview, else OS-generated).
const { displayThumbnail, isFallbackIcon } = useAssetThumbnail(
  () => contextAsset.value,
  { enabled: () => isImageAsset.value }
);

// Show the thumbnail only for image assets that have a real preview/thumbnail.
const showAssetThumbnail = computed(() => isImageAsset.value && !isFallbackIcon.value);

// On-disk pixel dimensions for image assets, formatted as "W x H".
const imageResolution = ref('');

// methods
const addTag = async () => {
  const name = tagInputValue.value.trim();
  if (!name || !canUpdateAsset.value) return;
  try {
    const assetId = contextAsset.value.id;
    const updatedNames = await tagStore.addTagToAsset(assetId, name);
    contextAsset.value.tags = updatedNames;
    emitAssetUpdates(assetId, [{ property: 'tags', value: updatedNames }]);
    await loadAssetTags();
    tagInputValue.value = '';
    showTagInput.value = false;
  } catch (error) {
    notificationStore.addNotification(t('notifications.failedToAddTag'), 'error');
  }
};

// Closes the tag input and resets the value.
const closeTagInput = () => {
  showTagInput.value = false;
  tagInputValue.value = '';
};

const getAppIcon = (iconName) => {
  const icon = iconStore.getAppIcon(iconName);
  return icon
};

const emitAssetUpdates = (assetId, updates) => {
  const updateData = { itemId: assetId, updates };
  
  emitter.emit('update-root-data', updateData);
};

const copyAssetPath = async (pathType) => {
  let asset = contextAsset.value;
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
  const message = t('notifications.pathCopied');
  notificationStore.addNotification(message, "", "success");
};

const copyAssetId = async () => {
  await Clipboard.SetText(contextAsset.value.id);
  notificationStore.addNotification(t('notifications.idCopied'), '', 'success');
};

const showAllAssets = () => {
  commonStore.activeWorkspace = 'Project'
  commonStore.resetFilters();
  commonStore.navigatorMode = false;
  if (contextAsset.value?.assignee_id) {
    const assignee = userStore.getUserData(contextAsset.value.assignee_id);
    if (assignee) {
      const assigneeFilter = {
        name: `${assignee.first_name} ${assignee.last_name}`,
        id: assignee.id,
        type: 'assignation',
        avatarColor: userStore.userProfileColor(assignee.id)
      };
      commonStore.assetFilters.push(assigneeFilter);
    }
  }
  commonStore.onlyAssets = true;
  commonStore.onlyCollections = false;
  emitter.emit('refresh-browser');
};

const unassignAsset = async () => {
  const asset = contextAsset.value;
  const projectPath = projectStore.activeProject?.uri;
  if (!asset?.id || !projectPath || !canUnassignAsset.value || isUnassigning.value) return;

  isUnassigning.value = true;
  try {
    const result = await AssetService.UnassignAsset(projectPath, asset.id);
    asset.assignee_id = null;

    const storedAsset = assetStore.findAsset(asset.id);
    if (storedAsset) storedAsset.assignee_id = null;

    emitAssetUpdates(asset.id, [{ property: 'assignee_id', value: null }]);
    notificationStore.notifyMetadataUpdate(result, t('notifications.assetUnassigned'));
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorUnassigningAsset'), error);
    console.error('Error unassigning asset:', error);
  } finally {
    isUnassigning.value = false;
  }
};

// Opens the tag input field and focuses it.
const openTagInput = () => {
  if (!canUpdateAsset.value) return;
  showTagInput.value = true;
  nextTick(() => {
    tagInput.value?.focus();
  });
};

// Opens the image viewer modal with the current asset, preferring the full-resolution file.
const openImageViewer = () => {
  if (!displayThumbnail.value) return;
  const asset = contextAsset.value;
  modals.openImageViewer(
    displayThumbnail.value,
    asset?.name || '',
    asset?.file_path || '',
    asset?.extension || '',
  );
};

const openIntegrationLink = () => {
  const externalURL = assetIntegrationDetails.value?.external_url;
  if (!externalURL) return;
  Browser.OpenURL(externalURL);
};

const confirmUnlinkIntegration = () => {
  const details = assetIntegrationDetails.value;
  const asset = contextAsset.value;
  const projectPath = projectStore.activeProject?.uri;
  if (!details?.mapped || !asset?.id || !projectPath) return;

  const integrationName = details.integration_name;
  trayStates.popUpModalTitle = t('integrations.unlinkAssetTitle', { integration: integrationName });
  trayStates.popUpModalMessage = t('integrations.unlinkAssetMessage', { integration: integrationName });
  trayStates.popUpModalIcon = 'plug-cancel';
  trayStates.popUpModalButtons = ['Cancel', t('integrations.unlinkAsset')];
  trayStates.popUpModalFunction = async () => {
    try {
      await IntegrationService.UnlinkAsset(projectPath, asset.id);
      modals.disableAllModals();
      await loadAssetIntegrationDetails();
      notificationStore.addNotification(
        t('integrations.assetUnlinked', { integration: integrationName }),
        '',
        'success',
      );
    } catch (error) {
      notificationStore.errorNotification(
        t('integrations.assetUnlinkFailed', { integration: integrationName }),
        error,
      );
    }
  };
  modals.setModalVisibility('popUpModal', true);
};

// Removes a tag from the selected asset.
const removeTag = async (tag) => {
  if (!canUpdateAsset.value) return;
  try {
    const assetId = contextAsset.value.id;
    const updatedNames = await tagStore.removeTagFromAsset(assetId, tag.id);
    contextAsset.value.tags = updatedNames;
    emitAssetUpdates(assetId, [{ property: 'tags', value: updatedNames }]);
    await loadAssetTags();
  } catch (error) {
    notificationStore.addNotification(t('notifications.failedToRemoveTag'), 'error');
  }
};

const revealInExplorer = async () => {
  const assetId = contextAsset.value.id;
  if(contextAsset.value.file_status == "fetchable"){
    if (!await codeEditor.prepareForDestructiveOperation([contextAsset.value.file_path])) return;
    await CheckpointService.Revert(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, [assetId])
    .then( async (response) => {
      const selectedAsset = contextAsset.value;
      assetStore.fetchableAssetsPath = assetStore.fetchableAssetsPath.filter(assetPath => assetPath !== selectedAsset.asset_path + selectedAsset.extension)
      assetStore.outdatedAssetsPath = assetStore.outdatedAssetsPath.filter(assetPath => assetPath !== selectedAsset.asset_path + selectedAsset.extension);
      emitter.emit('get-project-data')
    })
    .catch((error) => {
      notificationStore.errorNotification(t('notifications.errorDownloadingAsset'), error);
      console.error(error);
    });

  } 
  AssetService.RevealAsset(projectStore.activeProject.uri, contextAsset.value.id);
};

const toggleIsTask = async () => {
  if (!canUpdateAsset.value) return;
  stage.operationActive = true;
  const projectPath = projectStore.activeProject.uri;
  const targetIsTask = contextAsset.value.is_resource;
  let asset = contextAsset.value;
    
  await AssetService.BulkToggleIsTask(projectPath, [asset.id], targetIsTask)
    .then((result) => {
      notificationStore.notifyMetadataUpdate(result, 'Task status updated successfully', false);

      contextAsset.value.is_resource = !targetIsTask;
      emitAssetUpdates(asset.id, [
        { property: 'is_resource', value: !targetIsTask }
      ]);
      
    })
    .catch((error) => {
      console.error('Error:', error);
    });
    
    stage.operationActive = false;
};

const changeAssetType = async (assetTypeName) => {
  if (!canUpdateAsset.value) return;
  stage.operationActive = true;

  let newAssetType;
  const assetTypes = assetStore.getAssetTypes;
  newAssetType = assetTypes.find((item) => item.name === assetTypeName);

  const projectPath = projectStore.activeProject.uri;
  let asset = contextAsset.value;

  await AssetService.ChangeAssetType(projectPath, asset.id, newAssetType.id)
    .then((result) => {
      notificationStore.notifyMetadataUpdate(result, t('notifications.assetTypeUpdated'), false);
      asset.asset_type_name = newAssetType.name;
      asset.asset_type_icon = newAssetType.icon;
      asset.asset_type_id = newAssetType.id;
      
      emitAssetUpdates(asset.id, [
        { property: 'asset_type_name', value: newAssetType.name },
        { property: 'asset_type_icon', value: newAssetType.icon },
        { property: 'asset_type_id', value: newAssetType.id }
      ]);
      
    })
    .catch((error) => {
      console.error('Error:', error);
    });

  stage.operationActive = false;

};

const setStatus = async (statusName) => {
  if (!canChangeAssetStatus.value) return;
  const shortName = statusName.toLowerCase();
  if (shortName === 'done' && !userStore.canDo('set_done_asset')) return;
  if (shortName === 'retake' && !userStore.canDo('set_retake_asset')) return;

  const status = statusStore.statuses.find(item => item.short_name === shortName);
  if (!status) return;

  stage.operationActive = true;
  const projectPath = projectStore.activeProject.uri;
  let asset = contextAsset.value;
  
  await AssetService.ChangeStatus(projectPath, [asset.id], status.id)
    .then((result) => {
      notificationStore.notifyMetadataUpdate(result, 'Status updated successfully', false);
      asset.status_short_name = status.short_name;
      asset.status = status;
      
      emitAssetUpdates(asset.id, [
        { property: 'status_short_name', value: status.short_name },
        { property: 'status', value: status }
      ]);
      
    })
    .catch((error) => {
      console.error('Error:', error);
    });
    
  multiStatusChange.value = false;
  stage.operationActive = false;
};

const assignedUser = computed(() => {
  const assigneeId = contextAsset.value?.assignee_id;
  return assigneeId ? userStore.getUserData(assigneeId) : null;
});

const assignedUserAvatarColor = computed(() => {
  return assignedUser.value ? userStore.userProfileColor(assignedUser.value.id) : '';
});

const canUnassignAsset = computed(() => {
  return canActOnAsset('unassign_asset', contextAsset.value);
});

const userFullName = computed(() => {
  if (assignedUser.value) {
    return `${assignedUser.value.first_name} ${assignedUser.value.last_name}`;
  }
  return contextAsset.value?.assignee_id
    ? t('notifications.removedUser')
    : t('panes.nobody');
});

const lastCheckpoint = computed(() => {
  let asset = contextAsset.value;
  if (asset.is_link) return { comment: '', created_at: asset.created_at };
  
  if (latestCheckpoint.value) {
    return { 
      comment: latestCheckpoint.value.comment,
      version_number: latestCheckpoint.value.version_number,
      created_at: latestCheckpoint.value.created_at 
    };
  }
  
  return { comment: t('panes.noCheckpoints'), created_at: asset.created_at };
});

const loadLatestCheckpoint = async () => {
  sourceAsset.value = null;
  latestCheckpoint.value = null;
  
  if (!contextAsset.value || contextAsset.value.is_link) {
    return;
  }

  const assetId = contextAsset.value.id;
  try {
    const checkpoint = await CheckpointService.GetLatestCheckpoint(
      projectStore.activeProject.uri,
      assetId
    );
    if (contextAsset.value?.id !== assetId) return;
    latestCheckpoint.value = checkpoint;
    if (checkpoint.source_checkpoint_id) {
      try {
        const source = await CheckpointService.GetCheckpoint(projectStore.activeProject.uri, checkpoint.source_checkpoint_id);
        const asset = await AssetService.GetAssetByID(projectStore.activeProject.uri, source.asset_id);
        if (contextAsset.value?.id === assetId) sourceAsset.value = asset;
      } catch (error) {
        console.warn('Source checkpoint is unavailable:', error);
      }
    }
  } catch (error) {
    if (contextAsset.value?.id !== assetId) return;
    console.log('No checkpoint found or error:', error);
    latestCheckpoint.value = null;
  }
};

const formatMtime = (mtime) => {
  const date = new Date(mtime);
  const day = date.getDate();
  const monthNames = ["Jan", "Feb", "Mar", "Apr", "May", "Jun",
    "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  const month = monthNames[date.getMonth()];
  const year = date.getFullYear();

  return `${day} ${month} ${year}`;
};

const editAsset = () => {
  modals.setModalVisibility('editAssetModal', true);
};

// Loads full tag objects for the selected asset.
const loadAssetTags = async () => {
  if (!contextAsset.value) {
    assetTags.value = [];
    return;
  }
  const assetId = contextAsset.value.id;
  try {
    const tags = await TagService.GetAssetTags(projectStore.activeProject.uri, assetId);
    if (contextAsset.value?.id !== assetId) return;
    assetTags.value = tags;
  } catch (error) {
    if (contextAsset.value?.id !== assetId) return;
    assetTags.value = [];
  }
};

const loadAssetIntegrationDetails = async () => {
  assetIntegrationDetails.value = null;
  const asset = contextAsset.value;
  const projectPath = projectStore.activeProject?.uri;
  if (!asset?.id || !projectPath || !singleAsset.value) return;

  const assetID = asset.id;
  const assetTypeID = asset.asset_type_id;
  try {
    const details = await IntegrationService.GetAssetIntegrationDetails(projectPath, assetID);
    const selectedAsset = contextAsset.value;
    if (selectedAsset?.id !== assetID || selectedAsset.asset_type_id !== assetTypeID) return;
    assetIntegrationDetails.value = details?.integration_name ? details : null;
  } catch (error) {
    const selectedAsset = contextAsset.value;
    if (selectedAsset?.id !== assetID || selectedAsset.asset_type_id !== assetTypeID) return;
    assetIntegrationDetails.value = null;
  }
};

const assetSize = ref(0);

const assetPath = computed(() => {
  const path = contextAsset.value?.file_path;
  return path?.replace(/\\/g, '/')
});

const getAssetSize = async() => {
  const size = await FSService.FileStat(assetPath.value);
  assetSize.value = size.formattedSize;
}

// Loads the on-disk pixel dimensions for image assets the webview can decode.
const loadImageResolution = async () => {
  imageResolution.value = '';
  if (!isImageAsset.value) return;
  try {
    const { width, height } = await FSService.GetImageResolution(assetPath.value);
    if (width && height) {
      imageResolution.value = `${width} x ${height}`;
    }
  } catch (error) {
    imageResolution.value = '';
  }
}

const getProjectData = async () => {
  if (!contextAsset.value) {
    assetSize.value = 0;
    imageResolution.value = '';
    assetTags.value = [];
    latestCheckpoint.value = null;
    assetIntegrationDetails.value = null;
    return;
  }

  loadAssetTags();
  loadLatestCheckpoint();
  loadAssetIntegrationDetails();
  loadAssetWatchState();

  if (!assetPath.value || !await FSService.Exists(assetPath.value)){
    assetSize.value = t('panes.notOnDisk')
    imageResolution.value = '';
    return
  }
  getAssetSize();
  loadImageResolution();
}

watch(() => contextAsset.value, () => {
  assetSize.value = 0;
  imageResolution.value = '';
  getProjectData();
});

watch(() => contextAsset.value?.asset_type_id, () => {
  loadAssetIntegrationDetails();
});


const handleSubscriptionChanged = (payload) => {
  const projectId = projectStore.activeProject?.id || '';
  const assetId = contextAsset.value?.id || '';
  if (!projectId || !assetId) return;
  if (payload?.project_id && payload.project_id !== projectId) return;
  if (payload?.asset_id && payload.asset_id !== assetId) return;
  loadAssetWatchState();
};

// onMounted
onMounted(() => {
  stage.markedAssets = [];
  
  getProjectData();
	emitter.on('get-project-data', getProjectData);
	emitter.on('activity-subscription-changed', handleSubscriptionChanged);
});

onBeforeUnmount(() => {
	emitter.off('get-project-data', getProjectData);
	emitter.off('activity-subscription-changed', handleSubscriptionChanged);
});


</script>


<style scoped>

.asset-thumb-preview {
  position: relative;
  transition: box-shadow .2s ease-out;
}

.asset-thumb-preview:hover {
  box-shadow: 0 6px 14px rgba(0, 0, 0, 0.35);
}

.asset-thumb-expand {
  position: absolute;
  right: .4rem;
  bottom: .4rem;
  display: flex;
  opacity: 0;
  transition: opacity .2s ease-out;
  background-color: var(--bg);
  border-radius: var(--small-radius);
}

.asset-thumb-preview:hover .asset-thumb-expand {
  opacity: 1;
}

.pane-parameter-section {
  overflow: hidden;
  overflow-y: auto;
  padding-right: .5rem;
  height: 100%;
  width: 96%;
}

.pane-parameter-section::-webkit-scrollbar {
  width: 4px;
}

.pane-parameter-section::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.pane-parameter-section::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
  margin: 1rem 0;
}

.asset-details{
  padding-right: 0;
}
.pane-parameter-detail {
  display: flex;
  font-size: 14px;
  height: max-content;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 30px;
  height: min-content;
  border-bottom: var(--transparent-line);
}

.asset-assignee-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: .5rem;
  min-width: 0;
  margin-left: auto;
}

.asset-assignee {
  width: auto;
  min-width: 0;
}

.asset-source-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: .5rem;
  min-width: 0;
  margin-left: auto;
}

.asset-source {
  width: auto;
  min-width: 0;
  outline: 0px;
  padding: 0 .3rem;
}

.asset-source:hover {
  outline: 0px;
  border-radius: var(--large-radius);
}

.menu-divider {
  height: 5px;
  margin-top: 10px;
  width: 100%
}

.simple-text-key {
  white-space: nowrap;
}

.truncate-path {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
  flex: 1;
}

.status-box-container {
  width: 50%;
  height: 100%;
  height: max-content;
  /* height: 60px; */
}

.input-short {
  flex: 1;
  width: 100%;
}

.listbox-short {

  flex: 1;
  width: 130px;
}

.input-label {

  font-family: var(--font-family-interface);
  color: white;
  font-size: 14px;
  white-space: nowrap;
  flex: 1;

}

.pop-up-prompt {
  gap: 10px;
  /* background-color: bisque; */
  align-items: center;
  justify-content: center;
  /* height: 400px; */
  /* background-color: darkseagreen; */
}

.action-bar {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: .6rem;
  width: max-content;
  width: 100%;
  /* justify-content: space-around; */
  height: max-content;
  padding: .2rem;
  /* background-color: black; */
  /* background-color: tomato; */
  align-items: flex-start;
  box-sizing: border-box;
}

.action-bar-section {
  display: flex;
  align-items: center;
  gap: .5rem;
  justify-content: space-between;
  width: 100%;
}

.multi-assign {
  /* background-color: tomato; */
  width: 100%;
  display: flex;
  align-items: flex-start;
  flex-direction: column;
}

.tag-section {
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: .5rem;
  overflow: hidden;
  box-sizing: border-box;
  align-items: center;
  justify-content: center;
  height: min-content;
}

.tag-input-chip {
  display: inline-flex;
  align-items: center;
  background-color: var(--surface-3);
  border-radius: var(--large-radius);
  font-size: 0.875rem;
  color: var(--text);
  overflow: hidden;
  height: min-content;
}

.tag-chip-input {
  background: transparent;
  border: none;
  outline: none;
  color: var(--text);
  font-size: 0.875rem;
  font-weight: 300;
  padding: 0.25rem 0.5rem;
  min-width: 3rem;
  max-width: 10rem;
  width: auto;
}

.tag-parameter {
  display: flex;
  justify-content: flex-start;
  align-items: flex-start;
  border-bottom: 0px;
}

.tag-key {
  display: flex;
  align-items: center;
  height: 30px;
}

.asset-tag-list {
  display: flex;
  flex-wrap: wrap;
  gap: .4rem;
  padding: .2rem;
  overflow: hidden;
  box-sizing: border-box;
  width: 100%;
}

</style>





