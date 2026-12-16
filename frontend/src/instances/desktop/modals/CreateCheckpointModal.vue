<template>
  <div ref="modalContainer" class="modal-container" v-stop-propagation>
    <HeaderArea :title="$t('modals.createCheckpoint')" :icon="'plus-stone'" />
    <div class="general-container" :class="{ 'with-checkpoint-history': showExistingCheckpoints }">

      <div class="checkpoint-create-layout">
        <div class="checkpoint-create-form">
          <textarea v-model="message" class="desktop-input-long" type="text" :placeholder="suggestedComment" v-focus
            @keydown.enter="handleEnterKey" />

          <div class="advanced-section">
            <button type="button" class="advanced-header"
              :aria-label="showAdvanced ? $t('modals.hideAdvanced') : $t('modals.showAdvanced')"
              :aria-expanded="showAdvanced" @click="showAdvanced = !showAdvanced">
              <img src="/icons/chevron_down_white.svg" alt="" class="advanced-chevron"
                :class="{ 'advanced-chevron-expanded': showAdvanced }">
              <span class="advanced-title">{{ $t('modals.advanced') }}</span>
              <span class="advanced-divider"></span>
            </button>

            <div v-show="showAdvanced" class="advanced-content">
              <CheckpointTagSelector v-model="checkpointTagName" :assetIds="checkpointTagAssetIds" />
              <CheckpointSourceSelector ref="sourceSelector" :disabled="isAwaitingResponse"
                @validityChange="sourceSelectionValid = $event" />
            </div>
          </div>

          <div class="checkpoint-create-controls">
            <div v-if="!statusMenuDisplayed" class="attachment-area">
              <div class="asset-item-status-container" v-stop-propagation>
                <div class="asset-item-status" @click="toggleDisplayStatusMenu()"
                  :style="{ backgroundColor: assetStatus.color }">
                  {{ assetStatus.short_name }}
                </div>
              </div>
              <ActionButton :icon="getAppIcon('paperclip')" v-tooltip="$t('modals.attachSnapshot')" v-stop-propagation
                :buttonFunction="selectPreviewFile" />
              <ActionButton :icon="getAppIcon('clipboard')" v-tooltip="$t('modals.pasteSnapshot')" v-stop-propagation
                :buttonFunction="addImageFromClipBoard" />
              <ActionButton v-if="trayStates.previewFullPath" :icon="getAppIcon('trash')" v-tooltip="$t('modals.deleteSnapshot')"
                v-stop-propagation :buttonFunction="removePreveiw" />
              <ActionButton v-if="canShowExistingCheckpoints" :icon="getAppIcon('checkpoint-stone')"
                v-tooltip="checkpointPaneVisible ? `${$t('common.hide')} ${$t('panes.checkpointsTab')}` : `${$t('common.show')} ${$t('panes.checkpointsTab')}`"
                v-stop-propagation :buttonFunction="toggleCheckpointPane" :isActive="checkpointPaneVisible" />
            </div>

            <div v-else class="status-section">
              <div class="asset-item-status-container status-displayed">
                <StatusMenu @statusSelected="closeStatusMenu" />
              </div>
            </div>

            <span v-if="trayStates.screenshot" class="screenshot-preview">
              <img class="screenshot-thumb" :src="trayStates.screenshot">
            </span>

            <div v-if="trayStates.previewFullPath && !isAttachmentImage" class="attachment-indicator">
              <img class="attachment-icon" :src="getAppIcon('paperclip')">
              <span class="attachment-name">{{ trayStates.previewFile }}</span>
            </div>

            <div v-if="isAttachmentImage" class="horizontal-flex">
              <div class="input-label"> {{ $t('modals.useImageAsThumbnail') }}</div>
              <ToggleSwitch :switchValueProp="useImageAsCover" @click="useAsCover()" />
            </div>

            <!-- <div v-if="isRemoteProject" class="horizontal-flex">
              <div class="input-label"> {{ $t('modals.syncAfterCheckpoint') }}</div>
              <ToggleSwitch :switchValueProp="syncAfterCheckpointEnabled" @click="toggleSyncAfterCheckpoint()" />
            </div> -->

            <div v-if="hasLinkedIntegration" class="horizontal-flex">
              <div class="input-label"> {{ $t('modals.sendToIntegration', { name: integrationName }) }}</div>
              <ToggleSwitch :switchValueProp="sendToIntegrationEnabled" @click="toggleSendToIntegration()" />
            </div>
          </div>
        </div>

        <div v-if="showExistingCheckpoints" class="checkpoint-create-history">
          <Checkpoints />
        </div>
      </div>

      <div class="pop-up-actions">
        <GeneralButton :label="$t('common.close')" :fullWidth="true" :buttonFunction="closeModal" :isActive="!isAwaitingResponse" :colored="false" />
        <GeneralButton :label="$t('common.create')" :fullWidth="true" @click="createCheckPoint"
          :isActive="!isAwaitingResponse && sourceSelectionValid"
          :loading="isAwaitingResponse" />
      </div>

    </div>
  </div>
</template>

<script setup>
// imports
import { computed, onMounted, onUnmounted, ref, watchEffect } from 'vue';
import { v4 as uuidv4 } from 'uuid';
import { useI18n } from 'vue-i18n';
import emitter from '@/lib/mitt';
import utils from '@/services/utils';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import Checkpoints from '@/instances/desktop/panes/Checkpoints.vue';
import CheckpointSourceSelector from '@/instances/desktop/components/CheckpointSourceSelector.vue';
import CheckpointTagSelector from '@/instances/desktop/components/CheckpointTagSelector.vue';
import StatusMenu from '@/instances/desktop/menus/StatusMenu.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';

// services
import { AssetService, CheckpointService, ClipboardService, DialogService, SettingsService, SyncService } from '@/services';

// stores
import { useAssetStore } from '@/stores/assets';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useIntegrationStore } from '@/stores/integrations';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useStatusStore } from '@/stores/status';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';
import { useCodeEditorStore } from '@/stores/codeEditor';

const assetStore = useAssetStore();
const iconStore = useIconStore();
const integrationStore = useIntegrationStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const statusStore = useStatusStore();
const trayStates = useTrayStates();
const userStore = useUserStore();
const codeEditor = useCodeEditorStore();
const { t } = useI18n();

// refs
const displayStatusMenu = ref(false);
const checkpointPaneVisible = ref(false);
const checkpointTagName = ref('');
const sourceSelector = ref(null);
const sourceSelectionValid = ref(true);
const isAwaitingResponse = ref(false);
const message = ref('');
const modalContainer = ref(null);
const sendToIntegrationEnabled = ref(true);
const showAdvanced = ref(false);
const suggestedComment = ref('');
const syncAfterCheckpointEnabled = ref(false);
const useImageAsCover = ref(true);

// constants
const checkpointVersionWidth = 4;
const firstCheckpointVersion = 1;
const fallbackStatus = {
  color: 'var(--item-border)',
  short_name: '',
};

// computed
// Returns whether the attachment is an image file.
const isAttachmentImage = computed(() => {
  if (!trayStates.previewFullPath) return false;
  const ext = trayStates.previewFullPath.split('.').pop().toLowerCase();
  return ['png', 'jpg', 'jpeg', 'gif', 'bmp', 'tiff', 'webp'].includes(ext);
});

// Returns whether the status menu should be displayed.
const isRemoteProject = computed(() => {
  return projectStore.activeProject?.has_remote;
});

// Returns whether the selected asset can show existing checkpoints.
const canShowExistingCheckpoints = computed(() => {
  return assetStore.selectedAsset?.type === 'asset' && !!assetStore.selectedAsset?.id;
});

const checkpointTagAssetIds = computed(() => {
  if (assetStore.selectedAsset?.type !== 'asset') return [];
  return [assetStore.selectedAsset.id];
});

// Returns whether the existing checkpoints pane should be mounted.
const showExistingCheckpoints = computed(() => {
  return canShowExistingCheckpoints.value && checkpointPaneVisible.value;
});

// Returns whether the project has a linked integration.
const hasLinkedIntegration = computed(() => {
  return !!integrationStore.linkedIntegration;
});

// Returns the display name of the linked integration.
const integrationName = computed(() => {
  const id = integrationStore.linkedIntegrationId;
  if (!id) return '';
  const info = integrationStore.getIntegration(id);
  return info?.name || id;
});

const statusMenuDisplayed = computed(() => {
  return assetStore.selectedAsset?.type !== 'untracked_asset' && displayStatusMenu.value;
});

// Returns the current asset status.
const assetStatus = computed(() => {
  if (!assetStore.selectedAsset) return fallbackStatus;
  if (assetStore.selectedAsset.type === 'untracked_asset') {
    return statusStore.statuses.find((item) => item.name === 'todo') || fallbackStatus;
  }
  return assetStore.selectedAsset.status || fallbackStatus;
});

// methods
// Adds an image from clipboard as preview.
const addImageFromClipBoard = () => {
  ClipboardService.ReadImageBase64()
    .then(async (base64Img) => {
      const imageStr = `data:image/png;base64, ${base64Img}`;
      trayStates.screenshot = imageStr;
      trayStates.previewFullPath = await utils.base64ToFile(base64Img);
    })
    .catch((err) => {
      console.log(err);
    });
};

// Closes the modal.
const closeModal = () => {
  codeEditor.clearCheckpointDraft();
  modals.disableAllModals();
};

// Closes the status menu.
const closeStatusMenu = () => {
  displayStatusMenu.value = false;
};

const applyCheckpointTag = async (groupId) => {
  if (!checkpointTagName.value) return;
  try {
    await CheckpointService.SetCheckpointTagsForGroup(
      projectStore.activeProject.uri,
      checkpointTagName.value,
      groupId,
    );
  } catch (error) {
    notificationStore.errorNotification('Checkpoint created, but the tag was not changed', error);
  }
};

const removeModifiedAssetPath = (asset) => {
  const assetPath = asset.asset_path + asset.extension;
  assetStore.modifiedAssetsPath = assetStore.modifiedAssetsPath
    .filter((path) => path !== assetPath);
};

const refreshCodeCheckpointState = async (asset) => {
  asset.file_status = await AssetService.GetAssetState(
    projectStore.activeProject.uri,
    asset.id,
  );
  if (codeEditor.activeDocument?.asset?.id === asset.id) {
    codeEditor.activeDocument.asset.file_status = asset.file_status;
  }
  if (asset.file_status === 'normal') removeModifiedAssetPath(asset);
};

const createCodeCheckpoint = async (asset, draft, groupId, sourceId) => {
  await CheckpointService.AddCodeCheckpoint(
    projectStore.activeProject.uri,
    asset.id,
    draft.content,
    draft.encoding,
    draft.expectedIdentity,
    message.value,
    trayStates.previewFullPath,
    groupId,
    useImageAsCover.value,
    sendToIntegrationEnabled.value,
    sourceId,
  );
  await refreshCodeCheckpointState(asset);
};

const createTrackedAssetCheckpoint = async (asset, groupId, sourceId) => {
  const draft = codeEditor.checkpointDraft;
  if (draft?.assetId === asset.id) {
    await createCodeCheckpoint(asset, draft, groupId, sourceId);
    return true;
  }
  await CheckpointService.AddCheckpointWithSource(
    projectStore.activeProject.uri,
    [asset.asset_path],
    [asset.extension],
    message.value,
    trayStates.previewFullPath,
    groupId,
    useImageAsCover.value,
    sendToIntegrationEnabled.value,
    sourceId,
  );
  removeModifiedAssetPath(asset);
  asset.file_status = 'normal';
  return false;
};

const createUntrackedAssetCheckpoint = async (asset, groupId, sourceId) => {
  await CheckpointService.AddUntrackedAssetWithSource(
    projectStore.activeProject.uri,
    projectStore.activeProject.working_directory,
    [asset.asset_path],
    0,
    1,
    message.value,
    trayStates.previewFullPath,
    groupId,
    sourceId,
  );
  assetStore.untrackedAssetsPath = assetStore.untrackedAssetsPath
    .filter((path) => path !== asset.asset_path);
};

// Creates a checkpoint for the selected asset.
const createCheckPoint = async () => {
  if (isAwaitingResponse.value || !sourceSelectionValid.value) return;
  isAwaitingResponse.value = true;
  const asset = assetStore.selectedAsset;
  const groupId = uuidv4();
  let createdFromCodeEditorDraft = false;
  try {
    const sourceId = await sourceSelector.value.resolve();
    if (asset.type === 'asset') {
      createdFromCodeEditorDraft = await createTrackedAssetCheckpoint(
        asset,
        groupId,
        sourceId,
      );
    } else {
      await createUntrackedAssetCheckpoint(asset, groupId, sourceId);
    }
    await applyCheckpointTag(groupId);
    emitter.emit('refresh-browser');
    emitter.emit('update-checkpoints');
    projectStore.refreshProjects();
    if (createdFromCodeEditorDraft) codeEditor.hideExternalCompare();
    closeModal();
    if (syncAfterCheckpointEnabled.value) syncAsset();
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorCreatingCheckpoint'), error);
  } finally {
    isAwaitingResponse.value = false;
  }
};

// Returns the app icon path for the given icon name.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Handles enter key press to submit form.
const handleEnterKey = (event) => {
  if (event.key === 'Enter' && !isAwaitingResponse.value) {
    createCheckPoint();
  }
};

// Suggests the next visible checkpoint version without making it authoritative.
const suggestCheckpointComment = async () => {
  if (!canShowExistingCheckpoints.value) {
    suggestedComment.value = `v${String(firstCheckpointVersion).padStart(checkpointVersionWidth, '0')}`;
    return;
  }

  try {
    const checkpoints = await CheckpointService.GetCheckpoints(
      projectStore.activeProject.uri,
      assetStore.selectedAsset.id
    );
    const maxVersion = Math.max(0, ...(checkpoints || []).map((checkpoint) => Number(checkpoint.version_number) || 0));
    const nextVersion = maxVersion > 0
      ? maxVersion + 1
      : (checkpoints?.length || 0) + firstCheckpointVersion;
    suggestedComment.value = `v${String(nextVersion).padStart(checkpointVersionWidth, '0')}`;
  } catch (error) {
    console.error('Failed to suggest checkpoint comment:', error);
    suggestedComment.value = t('placeholders.makeAComment');
  }
};

// Removes the current preview image.
const removePreveiw = () => {
  trayStates.screenshot = '';
  trayStates.previewFile = '';
  trayStates.previewFullPath = '';
};

// Syncs the current asset to the remote server.
const syncAsset = () => {
  const assetId = assetStore.selectedAsset.id;
  if (!assetId || !isRemoteProject.value) return;
  SyncService.SyncAsset(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, assetId)
    .then(() => {
      notificationStore.addNotification(t('common.sync'), t('notifications.assetSyncedSuccessfully'), 'success');
    })
    .catch((error) => {
      console.error(error);
      notificationStore.errorNotification(t('notifications.errorSyncingAsset'), error);
    });
};

// Toggles the sync after checkpoint toggle.
const toggleSyncAfterCheckpoint = () => {
  syncAfterCheckpointEnabled.value = !syncAfterCheckpointEnabled.value;
};

// Toggles the send to integration toggle.
const toggleSendToIntegration = () => {
  sendToIntegrationEnabled.value = !sendToIntegrationEnabled.value;
};

// Opens a dialog to select a preview file.
const selectPreviewFile = async () => {
  if (!trayStates.userPin) {
    await trayStates.togglePin();
  }
  const result = await DialogService.SelectFileDialog('Select Attachment', '*.png; *.jpg; *.jpeg; *.gif; *.bmp; *.tiff; *.webp; *.mp4; *.mov; *.avi; *.webm; *.mkv; *.wmv');
  if (result) {
    const filePath = result.replace(/\\/g, '/');
    const fileName = filePath.split('/').pop();
    const ext = fileName.split('.').pop().toLowerCase();
    const imageExts = ['png', 'jpg', 'jpeg', 'gif', 'bmp', 'tiff', 'webp'];
    trayStates.previewFile = fileName;
    trayStates.previewFullPath = filePath;
    if (imageExts.includes(ext)) {
      trayStates.screenshot = await utils.base64FromFile(filePath);
    } else {
      trayStates.screenshot = null;
    }
  }
  if (!trayStates.userPin) {
    await trayStates.togglePin();
  }
};

// Toggles the status menu visibility.
const toggleDisplayStatusMenu = () => {
  if (!userStore.canDo('change_status')) {
    return;
  }
  assetStore.isAssetAssetStatus = true;
  displayStatusMenu.value = true;
};

// Toggles the existing checkpoints pane.
const toggleCheckpointPane = () => {
  checkpointPaneVisible.value = !checkpointPaneVisible.value;
};

// Toggles whether to use the image as cover.
const useAsCover = () => {
  useImageAsCover.value = !useImageAsCover.value;
};

// watchers
watchEffect(() => {
  if (modalContainer.value) {
    modalContainer.value.addEventListener('click', closeStatusMenu);
  }
});

// lifecycle hooks
onMounted(async () => {
  trayStates.screenshot = null;
  trayStates.previewFile = '';
  trayStates.previewFullPath = '';
  await suggestCheckpointComment();
  try {
    syncAfterCheckpointEnabled.value = await SettingsService.GetSyncAfterCheckpoint();
  } catch (error) {
    console.log(error);
  }
});

onUnmounted(() => {
  if (modalContainer.value) {
    modalContainer.value.removeEventListener('click', closeStatusMenu);
  }
});
</script>

<style scoped>
@import "@/assets/desktop.css";

.attachment-area {
  display: flex;
  align-items: center;
  gap: .5rem;
  width: 100%;
  padding: .1rem .3rem;
  /* background-color: deepskyblue; */
  box-sizing: border-box;
}

.status-section {
  display: flex;
  /* background-color: forestgreen; */
  width: 100%;
}

.asset-item-status-container {
  display: flex;
  box-sizing: border-box;
  align-items: center;
  justify-content: space-between;
  width: min-content;
  width: 100%;
  padding: .4rem .2rem;
  height: 3.2rem;
  overflow: hidden;
  /* background-color: darkorange; */
  /* flex: 1; */
}

.status-displayed {
  justify-content: center;
  /* background-color: crimson; */

}

.asset-item-status {
  display: flex;
  border-radius: var(--normal-radius);
  box-sizing: border-box;
  align-items: center;
  justify-content: center;
  width: min-content;
  width: 60px;
  padding: .4rem .4rem;
  height: max-content;
  background-color: firebrick;
  font-size: 12px;
  text-transform: uppercase;
  font-weight: 700;
  color: black;
  transition: all 0.2s ease-out;
}

.asset-item-status:hover {
  border-radius: var(--small-radius);
  transform: scale(1.03);
}

.general-container {
  max-height: calc(100vh - 8rem);
  gap: .5rem;
  align-items: center;
  justify-content: flex-start;
  overflow: hidden;
}

.modal-container {
  max-height: calc(100vh - 2rem);
  justify-content: flex-start;
}

.general-container.with-checkpoint-history {
  width: 860px;
  max-width: min(860px, 90vw);
}

.checkpoint-create-layout {
  display: flex;
  flex: 1;
  align-items: stretch;
  gap: .75rem;
  width: 100%;
  min-height: 0;
  overflow-y: auto;
  padding: .1rem .25rem .25rem;
  box-sizing: border-box;
}

.checkpoint-create-layout::-webkit-scrollbar {
  width: 4px;
}

.checkpoint-create-layout::-webkit-scrollbar-thumb {
  border-radius: var(--normal-radius);
  background-color: var(--surface-4);
}

.checkpoint-create-form {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: .5rem;
  min-width: 0;
}

.advanced-section {
  display: flex;
  flex-direction: column;
  gap: .5rem;
  width: 100%;
}

.advanced-header {
  display: flex;
  align-items: center;
  gap: .5rem;
  width: 100%;
  padding: .25rem .5rem;
  border: 0;
  color: var(--text);
  background: transparent;
  cursor: pointer;
}

.advanced-title {
  font-size: 13px;
  font-weight: 500;
}

.advanced-header .advanced-divider {
  flex: 1;
  height: 1px;
  background: var(--surface-3);
}

.advanced-content {
  display: flex;
  flex-direction: column;
  gap: .5rem;
}

.advanced-chevron {
  width: 10px;
  height: 10px;
  opacity: .65;
  filter: invert(calc(1 - var(--icon-invert)));
  transform: rotate(-90deg);
  transition: transform .15s ease;
}

.advanced-chevron-expanded {
  transform: rotate(0);
}

.checkpoint-create-controls {
  display: flex;
  flex: 0 0 auto;
  flex-direction: column;
  gap: .5rem;
  width: 100%;
  min-width: 0;
  /* background-color: forestgreen; */
}

.checkpoint-create-controls .screenshot-preview {
  flex: 0 0 auto;
  height: min(200px, 24vh);
  min-height: 120px;
  background-color: var(--surface-2);
}

.checkpoint-create-controls .screenshot-thumb {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.pop-up-actions {
  flex: 0 0 auto;
  margin-top: 0;
}

.checkpoint-create-history {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 300px;
  max-width: 390px;
  /* max-height: 380px; */
  /* height: 100%; */
  /* min-height: 320px; */
  overflow: hidden;
  border-left: var(--transparent-line);
  padding-left: .75rem;
  box-sizing: border-box;
  /* background-color: crimson; */
}


.desktop-input-long {
  margin-top: 0px;
  font-weight: 200;
  color: var(--text);
  height: 100px;
  max-height: 180px;
}

.with-checkpoint-history .desktop-input-long {
  flex: 1;
  height: 100%;
  max-height: none;
  max-height: 180px;
}

.input-label {
  font-family: var(--font-family-interface);
  font-size: 14px;
  white-space: nowrap;
  flex: 1;
}

.attachment-indicator {
  display: flex;
  align-items: center;
  gap: .5rem;
  padding: .5rem .6rem;
  border-radius: var(--normal-radius);
  background-color: var(--surface-2);
  width: 100%;
  box-sizing: border-box;
}

.attachment-icon {
  width: 16px;
  height: 16px;
  opacity: 0.7;
}

.attachment-name {
  font-size: 13px;
  color: var(--surface-5);
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>



