<template>

  <div class="modal-container" v-esc="closeModal" v-return="handleEnterKey">
    <div class="general-pane-header">
      <HeaderArea :notModal="true" v-if="isCustomIcon" :title="title" :customIcon="projectIcon" />
      <HeaderArea :notModal="true" v-else :title="title" :emoji="projectIcon" />
      <ActionButton v-if="displayEmojiSelector"  :icon="getAppIcon('arrow-left')" :showLabel="false" v-tooltip="$t('modals.backToDetails')"
        :buttonFunction="toggleEmojiSelector" />
      <ActionButton v-else-if="studioStore.canManageProject" :icon="getAppIcon('face-plus')" :showLabel="false" v-tooltip="$t('modals.setProjectIcon')"
        :buttonFunction="toggleEmojiSelector" />
      <ActionButton v-if="isPreviewChanged" :icon="getAppIcon('revert')" :showLabel="false"
        v-tooltip="$t('modals.revertCoverImage')" :buttonFunction="revertCoverImage" />
      <ActionButton v-if="studioStore.canManageProject && projectPreview && !displayEmojiSelector" :icon="getAppIcon('image-cancel')" :showLabel="false"
        v-tooltip="$t('modals.removeCoverImage')" :buttonFunction="removeCoverImage" />
      <ActionButton v-if="studioStore.canManageProject && !projectPreview" :icon="getAppIcon('image-plus')" :showLabel="false" v-tooltip="$t('modals.addCoverImage')"
        :buttonFunction="addCoverImage" />
    </div>


    <div class="general-container">

      <span @click="studioStore.canManageProject ? addCoverImage() : null" v-if="projectPreview && !displayEmojiSelector" v-tooltip="studioStore.canManageProject ? $t('modals.clickToChange') : ''" class="screenshot-preview">
        <img class="screenshot-thumb" :src="projectPreview">
      </span>

      <div class="input-section">
        <div v-if="!isEditingName" class="project-name-display">
          <span class="project-name-text">{{ projectName }}</span>
          <ActionButton v-if="studioStore.canManageProject" :icon="getAppIcon('edit')" v-tooltip="$t('modals.renameProject')" :buttonFunction="toggleEditName" />
        </div>
        <RenameInput 
          v-else
          v-model="projectName" 
          :originalValue="oldProjectName" 
          :placeholder="$t('placeholders.projectName')"
          @confirm="confirmRename"
          @cancel="cancelRename"
        />
        <div class="project-id-display">
          <span class="project-id-text">{{ projectId }}</span>
          <ActionButton :icon="getAppIcon('copy')" :showLabel="false" v-tooltip="$t('common.copyId')" :buttonFunction="copyProjectId" />
        </div>
      </div>

      <div v-if="!displayEmojiSelector" class="project-stats-section">
        <div class="pane-parameter-detail">
          <div class="simple-text-key">{{ $t('modals.totalAssets') }}</div>
          <div class="simple-text-value">{{ assetsOnDiskCount }} / {{ assetCount }}</div>
        </div>
        <div class="pane-parameter-detail">
          <div class="simple-text-key">{{ $t('modals.totalCollections') }}</div>
          <div class="simple-text-value">{{ collectionsOnDiskCount }} / {{ collectionCount }}</div>
        </div>
        <div class="pane-parameter-detail">
          <div class="simple-text-key">{{ $t('modals.collaborators') }}</div>
          <div class="simple-text-value">{{ collaboratorCount }}</div>
        </div>
        <div class="pane-parameter-detail">
          <div class="simple-text-key">{{ $t('modals.filesOnDisk') }}</div>
          <div class="simple-text-value">{{ projectSize }}</div>
        </div>
        <div class="pane-parameter-detail">
          <div class="simple-text-key">{{ $t('modals.clusttaFileSize') }}</div>
          <div class="simple-text-value">{{ clusttaSize }}</div>
        </div>
        <div v-if="projectVersion" class="pane-parameter-detail">
          <div class="simple-text-key">{{ $t('modals.projectVersion') }}</div>
          <div class="simple-text-value">{{ projectVersion }}</div>
        </div>
      </div>

      <div v-if="displayEmojiSelector" class="header-tab-container">
        <div class="tab-button" :class="{ 'selected-tab-button': iconType === 'emoji', 'fullwidth-tab-button': true }"
          @click="changeIconType('emoji')">
          {{ $t('modals.emoji') }}
        </div>
        <div class="tab-button" :class="{ 'selected-tab-button': iconType === 'upload', 'fullwidth-tab-button': true }"
          @click="changeIconType('upload')">
          {{ $t('modals.upload') }}
        </div>
      </div>

      <EmojiPicker v-if="displayEmojiSelector && iconType == 'emoji'" @select="handleEmojiSelect" />
      <div v-if="displayEmojiSelector && iconType == 'upload'">
        
      <ActionButton  :icon="getAppIcon('image-plus')" :label="$t('modals.uploadAnImage')" :buttonFunction="selectIcon" />

      </div>
      <div class="pop-up-actions">
        <GeneralButton :label="$t('common.cancel')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" />
        <GeneralButton v-if="studioStore.canManageProject" :label="$t('common.update')" :fullWidth="true" @click="updateProject()" :isActive="isValueChanged"
          :loading="isAwaitingResponse" />
      </div>


    </div>
  </div>
</template>

<script setup>
// imports
import { computed, onMounted, onUnmounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { Clipboard } from '@wailsio/runtime';
import utils from '@/services/utils';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import EmojiPicker from '@/instances/desktop/components/EmojiPicker.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import RenameInput from '@/instances/desktop/components/RenameInput.vue';

// services
import { AssetService, CollectionService, DialogService, FSService, ProjectService, UserService } from '@/services';

// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useStudioStore } from '@/stores/studio';

const iconStore = useIconStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const studioStore = useStudioStore();
const { t } = useI18n();

// refs
const assetCount = ref(0);
const assetsOnDiskCount = ref(0);
const clusttaSize = ref(0);
const collaboratorCount = ref(0);
const collectionCount = ref(0);
const collectionsOnDiskCount = ref(0);
const coverImagePath = ref('');
const displayEmojiSelector = ref(false);
const fileIsSelected = ref(false);
const iconType = ref('emoji');
const isAwaitingResponse = ref(false);
const isEditingName = ref(false);
const oldProjectIcon = ref('');
const oldProjectName = ref('');
const oldProjectPreview = ref('');
const projectIcon = ref('');
const projectId = ref('');
const projectName = ref('');
const projectPreview = ref('');
const projectSize = ref(0);
const projectsDirectory = ref('');
const selectedEmoji = ref('');

// constants
const MAX_PREVIEW_BYTES = 2 * 1024 * 1024;
const title = computed(() => t('modals.projectDetails'));
const projectVersion = computed(() => projectStore.activeProject?.version || '');

// computed
// Returns whether the project icon is a custom image.
const isCustomIcon = computed(() => projectIcon.value.length > 10);

// Returns whether the project name has changed.
const isNameChanged = computed(() => {
  const restrictedEntries = [oldProjectName.value, ''];
  return !restrictedEntries.includes(projectName.value);
});

// Returns whether the preview image has changed.
const isPreviewChanged = computed(() => {
  return oldProjectPreview.value !== projectPreview.value;
});

// Returns whether the project icon has changed.
const isProjectIconChanged = computed(() => {
  return oldProjectIcon.value !== projectIcon.value;
});

// Returns whether any form values have changed.
const isValueChanged = computed(() => {
  const restrictedEntries = [oldProjectName.value, ''];
  return !restrictedEntries.includes(projectName.value) || isPreviewChanged.value || isProjectIconChanged.value;
});

// methods
// Copies the project ID to clipboard.
const copyProjectId = async () => {
  await Clipboard.SetText(projectId.value);
  notificationStore.addNotification(t('notifications.idCopied'), '', 'success');
};

// Opens a dialog to select a cover image.
const addCoverImage = async () => {
  const result = await DialogService.SelectFileDialog('Select Image File', '*.png;*.jpg;*.jpeg;*.gif;*.bmp;*.webp');
  if (result) {
    const filePath = result.replace(/\\/g, '/');
    const stat = await FSService.FileStat(filePath);
    if (stat.size > MAX_PREVIEW_BYTES) {
      notificationStore.errorNotification(t('notifications.imageTooLarge', { limit: '2 MB' }), '');
      return;
    }
    projectPreview.value = await utils.base64FromFile(filePath);
    coverImagePath.value = filePath;
    fileIsSelected.value = true;
  }
};

// Cancels renaming and reverts to original name.
const cancelRename = () => {
  projectName.value = oldProjectName.value;
  isEditingName.value = false;
};

// Changes the icon type between emoji and upload.
const changeIconType = (type) => {
  iconType.value = type;
};

// Closes the modal.
const closeModal = () => {
  modals.disableAllModals();
};

// Confirms the rename action.
const confirmRename = () => {
  isEditingName.value = false;
};

// Returns the app icon path for the given icon name.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Fetches the asset count for the project.
const getAssetCount = async () => {
  const project = projectStore.activeProject;
  assetCount.value = await AssetService.GetAssetCount(project.uri);
};

// Fetches the Clustta file size for the project.
const getClusttaSize = async () => {
  const project = projectStore.activeProject;
  const size = await FSService.FileStat(project.uri);
  clusttaSize.value = size.formattedSize;
};

// Fetches the collaborator count for the project.
const getCollaboratorCount = async () => {
  const project = projectStore.activeProject;
  const users = await UserService.GetUsers(project.uri);
  collaboratorCount.value = users?.length || 0;
};

// Fetches the collection count for the project.
const getCollectionCount = async () => {
  const project = projectStore.activeProject;
  collectionCount.value = await CollectionService.GetCollectionCount(project.uri);
};

// Fetches file and folder counts on disk.
const getItemsCount = async () => {
  const project = projectStore.activeProject;
  assetsOnDiskCount.value = await FSService.FileCount(project.working_directory);
  collectionsOnDiskCount.value = await FSService.FolderCount(project.working_directory);
};

// Fetches all project statistics.
const getProjectData = async () => {
  const project = projectStore.activeProject;
  if (!project?.uri) return;
  getItemsCount();
  getProjectSize();
  getClusttaSize();
  getAssetCount();
  getCollectionCount();
  getCollaboratorCount();
};

// Fetches the project folder size.
const getProjectSize = async () => {
  const project = projectStore.activeProject;
  const size = await FSService.FolderSize(project.working_directory);
  projectSize.value = size;
};

// Handles emoji selection from picker.
const handleEmojiSelect = (emojiData) => {
  selectedEmoji.value = emojiData;
  projectIcon.value = selectedEmoji.value.collection;
  displayEmojiSelector.value = false;
};

// Handles enter key press to submit form.
const handleEnterKey = (event) => {
  if (event.key === 'Enter' && isValueChanged.value) {
    updateProject();
  }
};

// Removes the current cover image.
const removeCoverImage = () => {
  projectPreview.value = '';
};

// Reverts to the original cover image.
const revertCoverImage = () => {
  projectPreview.value = oldProjectPreview.value;
};

// Opens a dialog to select a custom icon.
const selectIcon = async () => {
  try {
    const result = await DialogService.SelectIconDialog();
    if (result) {
      projectIcon.value = 'data:image/png;base64,' + result;
    }
  } catch (error) {
    notificationStore.errorNotification(t('notifications.iconTooLarge', { limit: '512 KB' }), '');
  }
};

// Toggles editing mode for the project name.
const toggleEditName = () => {
  isEditingName.value = !isEditingName.value;
};

// Toggles the emoji selector visibility.
const toggleEmojiSelector = () => {
  displayEmojiSelector.value = !displayEmojiSelector.value;
};

// Updates the project with all changed values.
const updateProject = async () => {
  isAwaitingResponse.value = true;
  if (isPreviewChanged.value) {
    await updateProjectCover();
  }
  if (isProjectIconChanged.value) {
    await updateProjectIcon();
  }
  if (isNameChanged.value) {
    await updateProjectMeta();
  }
  isAwaitingResponse.value = false;
  closeModal();
};

// Updates the project cover image.
const updateProjectCover = async () => {
  await ProjectService.UpdatePreview(projectStore.activeProject.uri, coverImagePath.value)
    .then(() => {
      projectStore.refreshProjectPreview(projectStore.activeProject.id);
    })
    .catch((error) => {
      console.error(error);
      notificationStore.addNotification(t('notifications.errorUpdatingImage'), error, 'error', false);
    });
};

// Updates the project icon.
const updateProjectIcon = async () => {
  if (projectStore.activeProject.has_remote) {
    await ProjectService.UpdateIcon(projectStore.getActiveProjectUrl, projectStore.selectedStudio.name, projectIcon.value)
      .then(() => {
        projectStore.activeProject.icon = projectIcon.value;
        const index = projectStore.projects.findIndex(project => project.id === projectStore.activeProject.id);
        projectStore.projects[index].icon = projectIcon.value;
      })
      .catch((error) => {
        console.error(error);
        notificationStore.addNotification(t('notifications.errorUpdatingIcon'), error, 'error', false);
      });
  } else {
    await ProjectService.UpdateIcon(projectStore.activeProject.uri, projectStore.selectedStudio.name, projectIcon.value)
      .then(() => {
        projectStore.activeProject.icon = projectIcon.value;
        const index = projectStore.projects.findIndex(project => project.id === projectStore.activeProject.id);
        projectStore.projects[index].icon = projectIcon.value;
      })
      .catch((error) => {
        console.error(error);
        notificationStore.addNotification(t('notifications.errorUpdatingIcon'), error, 'error', false);
      });
  }
};

// Updates the project metadata (name).
const updateProjectMeta = async () => {
  if (projectStore.activeProject.has_remote) {
    ProjectService.Rename(projectStore.getActiveProjectUrl, projectStore.selectedStudio.name, projectName.value)
      .then(() => {
        projectStore.activeProject.name = projectName.value;
      })
      .catch(error => {
        console.log(error);
      });
  } else {
    ProjectService.Rename(projectStore.activeProject.uri, projectStore.selectedStudio.name, projectName.value)
      .then(() => {
        projectStore.activeProject.name = projectName.value;
      })
      .catch(error => {
        console.log(error);
      });
  }
};

// lifecycle hooks
onMounted(() => {
  const project = projectStore.activeProject;
  projectsDirectory.value = project.working_directory;
  projectName.value = project.name;
  oldProjectName.value = project.name;
  projectId.value = project.id;
  projectIcon.value = project.icon;
  oldProjectIcon.value = project.icon;
  projectPreview.value = project.preview;
  oldProjectPreview.value = project.preview;
  getProjectData();
});

onUnmounted(() => {
  projectPreview.value = null;
});
</script>


<style scoped>
@import "@/assets/desktop.css";

.general-container {
  gap: 1rem;
}

.general-pane-header{
  box-sizing: border-box;
  background-color: var(--bg);
  border-radius: var(--small-radius);
  outline: var(--transparent-line);
  outline-offset: -1px;
  gap: .5rem;
  padding: 0 1rem;
  padding-left: 0px;
}

.input-section {
  width: 100%;
}

.project-name-display {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  width: 100%;
  padding-left: .8rem;
  box-sizing: border-box;
}

.project-name-text {
  flex: 1;
  color: var(--text);
}

.project-id-display {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  padding-left: .8rem;
  justify-content: space-between;
  box-sizing: border-box;
}

.project-id-text {
  font-size: 12px;
  color: var(--text);
  opacity: 0.5;
  font-family: var(--font-family-monospace);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-stats-section {
  display: flex;
  flex-direction: column;
  width: 100%;
  gap: 5px;
  padding: 0.5rem 0.8rem;
  box-sizing: border-box;
  background: var(--bg);
  border-radius: var(--large-radius);
  outline: var(--transparent-line);
  outline-offset: -1px;
}

.pane-parameter-detail {
  display: flex;
  font-size: 14px;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  color: var(--text);
}

.simple-text-key {
  white-space: nowrap;
  font-size: 13px;
  opacity: 0.7;
}

.simple-text-value {
  text-overflow: ellipsis;
  font-size: 13px;
  font-size: 14px;
  font-family: var(--font-family-interface);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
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
  color: var(--text);
  font-size: 14px;
  white-space: nowrap;
  flex: 1;
}

.header-tab-container {
  align-items: center;
  display: flex;
  flex-direction: row;
  flex-wrap: wrap;
  flex-wrap: nowrap;
  box-sizing: border-box;
  /* width: 100%; */
  justify-content: space-evenly;
  overflow: hidden;
  border-radius: var(--small-radius);
  color: var(--text);
  padding: .3rem;
  gap: .5rem;
  overflow: hidden;
  /* background-color: red; */
}

.selected-tab-button-text {
  padding: .2rem .1rem;
  font-weight: 250;
  ;
}

.tab-button {
  position: relative;
  box-sizing: border-box;
  cursor: pointer;
  display: flex;
  align-items: center;
  height: max-content;
  opacity: .5;
  justify-content: center;
  padding: 5px .5rem;
}

.tab-button:hover {
  background-color: #ffffff15;
  background-color: var(--surface-4);
  opacity: 1;
}

.tab-button:active {
  opacity: 1;
}

.tab-button-pressed {
  box-sizing: border-box;
  background-color: rgba(0, 0, 0, 0.216);
  outline: solid 1px var(--border-strong);
  outline-offset: -1px;
}

.selected-tab-button {
  border-bottom: solid 2px var(--border-strong);
  width: 100%;
  opacity: 1;
}

.fullwidth-tab-button {
  width: max-content;
}

.selected-tab-button:hover {
  background-color: var(--surface-1);

}

.tab-content {
  display: flex;
  gap: .5rem;
}

.upload-image {
  background-color: rgb(82, 81, 81);
  border-radius: var(--tiny-radius);
  cursor: pointer;
  display: flex;
  padding: 14px 90px;
  border-radius: var(--small-radius);
  color: var(--text);
  flex-direction: row;
  font-weight: 500;
  gap: 10px;
}

.upload-image:hover {
  transform: scale(1.02);
}
</style>
