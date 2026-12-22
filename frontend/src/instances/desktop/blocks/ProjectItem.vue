<template>
  <div ref="rootEl" class="project-item-root" v-right-click="openMenu" v-stop-propagation role="button" tabindex="0"
    :aria-label="`${$t('common.open')} ${$t('common.project')}: ${project.name}`"
    :class="{ 'project-item-container-selected': projectStore.activeProject?.id === project.id, 'project-item-root-cards': cardView, 'project-item-marked': isMarked }"
    @click="selectProject(project, $event)" @dblclick="launchProject(project)" @keydown.enter.prevent="launchProject(project)">

    <TabbedFolder v-if="cardView && !project.is_tracked">
      <div class="project-item-container-footer" :class="{ 'project-item-container-footer-cards': cardView }">
        <div  class="project-item-content" :class="{ 'project-item-content-cards': cardView }">
          <div class="project-item-details">
            <span v-if="isCreatingProject">{{ $t('notifications.addingToClustta', { name: project.name }) }}</span>
            <span v-else>{{ utils.capitalizeStr(project.name) }}</span>
          </div>
        </div>
        <div v-if="!isEditing" class="project-item-actions">
          <ActionButton class="hover-action" :isLoading="isCreatingProject" :icon="getAppIcon(isCreatingProject ? 'loading' : 'plus-circle')"
            v-tooltip="$t('notifications.startTrackingWithClustta')" @click="goToProject(project)" />
          <ActionButton class="hover-action" :icon="getAppIcon('folder-arrow-up-right')"
            v-tooltip="$t('notifications.openFolder')" @click="revealInExplorer" />
        </div>
      </div>
    </TabbedFolder>

    <div v-else-if="!cardView && !project.is_tracked" class="project-item-container untracked-list-item">
      <div class="project-item-icon">
        <img class="large-icons" :src="getAppIcon('folder')">
      </div>
      <div class="project-item-content">
        <div class="project-item-details">
          <span v-if="isCreatingProject">{{ $t('notifications.addingToClustta', { name: project.name }) }}</span>
          <span v-else>{{ utils.capitalizeStr(project.name) }}</span>
        </div>
        <div class="project-item-path">{{ project.working_directory }}</div>
      </div>
      <div class="project-item-actions">
        <ActionButton class="hover-action" :isLoading="isCreatingProject" :icon="getAppIcon(isCreatingProject ? 'loading' : 'plus-circle')"
          v-tooltip="$t('notifications.startTrackingWithClustta')" @click="goToProject(project)" />
        <ActionButton class="hover-action" :icon="getAppIcon('folder-arrow-up-right')"
          v-tooltip="$t('notifications.openFolder')" @click="revealInExplorer" />
      </div>
    </div>

    <div v-else class="project-item-container" :class="{ 'project-item-container-cards': cardView }">
      <div class="project-item-preview-container" :class="{ 'project-item-preview-container-cards': cardView }">
        <div class="project-item-preview-image">
          <img class="screenshot-thumb" :class="{ 'no-thumb': !project.preview }" :src="project.preview || '/page-states/no_image.png'">
        </div>
      </div>

      <div class="project-item-container-footer" :class="{ 'project-item-container-footer-cards': cardView }">
        <div v-if="!isEditing" class="project-item-content" :class="{ 'project-item-content-cards': cardView }">
          <div class="project-item-details">
            <span v-if="isCreatingProject">{{ $t('notifications.launchingProject', { name: project.name }) }}</span>
            <span v-else>{{ utils.capitalizeStr(project.name) }}</span>
          </div>
        </div>

        <RenameInput v-else v-model="editableProjectName" :originalValue="project.name" :placeholder="$t('placeholders.projectName')"
          @confirm="confirmRename" @cancel="cancelRename" />

        <div v-if="!isEditing" class="project-item-actions">
          <div class="project-item-actions-hover">
            <ActionButton v-if="project.is_tracked !== false" :icon="getAppIcon('activity')" :ariaLabel="$t('panes.timelineTab')" v-tooltip="$t('panes.timelineTab')" :buttonFunction="() => emit('timeline', project)" @keydown.enter.stop />
            <ActionButton v-if="!platformStore.isWeb && !project.has_remote" :icon="getAppIcon('folder-arrow-up-right')"
              v-tooltip="$t('notifications.openFolder')" @click="revealInExplorer" />
            <ActionButton v-else-if="!platformStore.isWeb && project.is_downloaded" :icon="getAppIcon('folder-arrow-up-right')"
              v-tooltip="$t('notifications.openFolder')" @click="revealInExplorer" />
          </div>
          <div class="project-item-actions-persistent">
            <ActionButton v-if="project.has_remote && projectStore.selectedStudio?.name === 'Personal'" :icon="getAppIcon('two-persons')" class="remote-indicator" />
            <ActionButton v-if="!platformStore.isWeb && isProjectPinned && project.is_downloaded" :icon="getAppIcon('pin')"
              v-tooltip="$t('blocks.unpinProject')" @click="unpinProject" />
            <ActionButton v-if="project.has_remote && project.is_unsynced" :icon="getAppIcon('dot-big')" :useAlert="true"
              :noFilter="true" v-tooltip="$t('notifications.projectNotSynced')" />
            <ActionButton v-if="!platformStore.isWeb && !project.is_downloaded" :icon="getAppIcon('cloud-down')" v-tooltip="$t('notifications.downloadProject')"
              @click="cloneProject(project)" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
// imports
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { Events } from "@wailsio/runtime";
import emitter from '@/lib/mitt';
import { useI18n } from 'vue-i18n';
import utils from '@/services/utils';
import { useProjectRemovalActions } from '@/composables/useProjectRemovalActions';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import RenameInput from '@/instances/desktop/components/RenameInput.vue';
import TabbedFolder from '@/instances/desktop/components/TabbedFolder.vue';

// services
import { FSService, ProjectService, SettingsService, SyncService } from '@/services';

// store imports
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { useNotificationStore } from '@/stores/notifications';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';
import { useStudioStore } from '@/stores/studio';

// stores
const iconStore = useIconStore();
const menu = useMenu();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const platformStore = usePlatformStore();
const projectStore = useProjectStore();
const stage = useStageStore();
const studioStore = useStudioStore();
const trayStates = useTrayStates();
const userStore = useUserStore();

const { t } = useI18n();
const { prepDeleteProject, prepRemoveProject } = useProjectRemovalActions();

// props
const props = defineProps({
  project: Object,
  index: Number,
  cardView: { type: Boolean, default: true },
  allTrackedProjects: { type: Array, default: () => [] }
});

const emit = defineEmits(['timeline']);

// refs
const rootEl = ref(null);
const isVisible = ref(false);
const editableProjectName = ref(props.project.name);
const isCreatingProject = ref(false);
const isEditing = ref(false);
let previewObserver = null;

const maybeLoadPreview = () => {
  if (!isVisible.value || !props.project?.is_tracked || !props.project?.is_downloaded) {
    return;
  }
  if (!props.project.preview) {
    projectStore.loadProjectPreview(props.project);
  }
};

// computed properties
const isProjectInFocus = computed(() => projectStore.activeProject?.id === props.project.id);

const isMarked = computed(() => projectStore.markedProjectIds?.includes(props.project.id));

const isProjectPinned = computed(() => {
  if (platformStore.isWeb) return false;
  return projectStore.pinnedProjects?.includes(props.project.id);
});

const operationsActive = computed(() => {
  return stage.operationActive || !!modals.activeModal || !!menu.activeMenu || isEditing.value || stage.activeStage !== 'projects';
});

// methods

// Cancels the rename operation and restores the original name.
const cancelRename = () => {
  editableProjectName.value = props.project.name;
  isEditing.value = false;
};

// Shows the clone project modal.
const cloneProject = async (project) => {
  await projectStore.setActiveProject(project);
  modals.setModalVisibility('cloneProjectModal', true);
};

// Confirms the rename and updates the project name.
const confirmRename = async () => {
  await updateProjectName();
  isEditing.value = false;
};

// Returns the app icon path for the given icon name.
const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

// Navigates to the project or creates it if untracked.
const goToProject = async (project) => {
  if (!project.is_tracked) {
    try {
      isCreatingProject.value = true;
      const projectsDir = await SettingsService.GetProjectDirectory();
      const projectUri = `${projectsDir}/${project.name}.clst`;
      const createdProject = await ProjectService.CreateProject(projectUri, projectStore.selectedStudio.name, project.working_directory, "");
      createdProject.is_tracked = true;
      const projectIndex = projectStore.projects.findIndex(p => p.name === project.name);
      if (projectIndex !== -1) projectStore.projects[projectIndex] = createdProject;
      projectStore.gotoProject(createdProject);
    } catch (error) {
      console.error('Error creating project from untracked directory:', error);
      notificationStore.errorNotification(t('notifications.errorCreatingProject'), error);
    } finally {
      isCreatingProject.value = false;
    }
    return;
  }
  if (!platformStore.isWeb && !project.is_downloaded) return;
  if (platformStore.isWeb) {
    try {
      isCreatingProject.value = true;
      await SyncService.SyncData(project.name, projectStore.studioUrl, false, {});
    } catch (error) {
      console.error('Error syncing project data:', error);
      notificationStore.errorNotification(t('notifications.errorLoadingProject'), error);
      return;
    } finally {
      isCreatingProject.value = false;
    }
  }
  projectStore.gotoProject(project);
};

// Handles clicks outside the rename input to cancel editing.
const handleClickOutside = () => {
  if (isEditing.value) cancelRename();
};

// Launches the project - clones if not downloaded, otherwise navigates to it.
const launchProject = async (project) => {
  if (!platformStore.isWeb && !project.is_downloaded && project.is_tracked) cloneProject(project);
  else goToProject(project);
};

// Initiates rename from menu if the project is in focus.
const menuRename = () => {
  if (isProjectInFocus.value && studioStore.canManageProject) isEditing.value = true;
};

// Opens the context menu for the project item.
const openMenu = (event) => {
  if (!props.project.is_downloaded && !platformStore.isWeb) return;
  if (!props.project.is_tracked) {
    trayStates.popUpModalTitle = t('notifications.addToClustta', { name: props.project.name });
    trayStates.popUpModalMessage = t('notifications.addToClusttaMessage');
    trayStates.popUpModalIcon = 'briefcase-plus';
    trayStates.popUpModalFunction = async () => {
      modals.setModalVisibility('popUpModal', false);
      await goToProject(props.project);
    };
    modals.setModalVisibility('popUpModal', true);
    return;
  }
  // If right-clicking outside the current marked set, replace selection with this project.
  if (projectStore.markedProjectIds.length > 1 && !projectStore.markedProjectIds.includes(props.project.id)) {
    projectStore.clearProjectSelection();
  }
  projectStore.setActiveProject(props.project);
  menu.showContextMenu(event, 'projectItemMenu', true);
};

// Reveals the project directory in the file explorer.
const revealInExplorer = async () => {
  const workingDirectory = props.project?.working_directory;
  if (typeof workingDirectory !== 'string' || !workingDirectory.trim()) {
    notificationStore.addNotification(t('notifications.invalidWorkingDirectory'), t('notifications.workingDirectoryEmpty'), 'error');
    return;
  }
  try {
    await FSService.MakeDirs(workingDirectory);
    await FSService.RevealInExplorer(workingDirectory);
    menu.hideContextMenu();
  } catch (error) {
    notificationStore.errorNotification(t('notifications.openFolder'), error);
  }
};

// Selects the project and updates the active state.
const selectProject = (project, event) => {
  handleClickOutside();
  menu.disableAllMenus();
  if (event && (event.shiftKey || event.ctrlKey || event.metaKey) && projectStore.isProjectSelectable(project)) {
    projectStore.handleProjectClick(event, project, props.allTrackedProjects);
    return;
  }
  projectStore.handleProjectClick(event || {}, project, props.allTrackedProjects);
  stage.selectdProject = project.id;
};

// Unpins the project from the pinned list.
const unpinProject = async () => {
  try {
    await SettingsService.UnpinProject(projectStore.getSelectedStudioName, props.project.id);
    projectStore.pinnedProjects = projectStore.pinnedProjects.filter((item) => item !== props.project.id);
  } catch (error) {
    console.error('Error unpinning project:', error);
  }
};

// Updates the project name in the backend and store.
const updateProjectName = async () => {
  const project = projectStore.activeProject;
  const projectPath = project.has_remote ? projectStore.getActiveProjectUrl : project.uri;
  try {
    await ProjectService.Rename(projectPath, projectStore.selectedStudio.name, editableProjectName.value);
    projectStore.updateProjectName(project.id, editableProjectName.value, project.name);
    selectProject(project);
  } catch (error) {
    notificationStore.addNotification(t('common.error'), t('notifications.failedToRenameProject'), "error");
  }
};

// watchers
watch(() => isProjectInFocus.value, () => {
  if (isEditing.value) {
    isEditing.value = false;
    editableProjectName.value = props.project.name;
  }
});

watch(
  () => [isVisible.value, props.project?.is_downloaded, props.project?.preview_id],
  () => {
    maybeLoadPreview();
  }
);

// events
Events.On('edit-item', async () => {
  if (operationsActive.value) return;
  if (isProjectInFocus.value && studioStore.canManageProject) modals.setModalVisibility('editProjectModal', true);
});

Events.On('rename-item', async () => {
  if (operationsActive.value || !props.project.is_tracked) return;
  if (isProjectInFocus.value && studioStore.canManageProject) isEditing.value = true;
});

Events.On('free-item-space', async () => {
  if (operationsActive.value || !isProjectInFocus.value) return;
  if (platformStore.isWeb || !props.project.has_remote || !props.project.is_downloaded) return;
  prepRemoveProject();
});

Events.On('delete-item', async () => {
  if (operationsActive.value || !isProjectInFocus.value) return;
  if ((!props.project.is_downloaded && !platformStore.isWeb) || !studioStore.canManageProject) return;
  prepDeleteProject();
});

// lifecycle hooks
onMounted(() => {
  emitter.on('renameProject', menuRename);
  document.addEventListener('click', handleClickOutside);
  if (typeof IntersectionObserver !== 'undefined' && rootEl.value) {
    previewObserver = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          isVisible.value = true;
          maybeLoadPreview();
          previewObserver?.disconnect();
          previewObserver = null;
        }
      },
      { rootMargin: '200px' }
    );
    previewObserver.observe(rootEl.value);
  } else {
    isVisible.value = true;
    maybeLoadPreview();
  }
});

onBeforeUnmount(() => {
  emitter.off('renameProject', menuRename);
  document.removeEventListener('click', handleClickOutside);
  previewObserver?.disconnect();
  previewObserver = null;
});
</script>

<style scoped>

.project-item-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: .4rem;
  width: max-content;
  min-width: max-content;
  padding: .2rem;
  box-sizing: border-box;
}

.project-item-actions-hover {
  display: flex;
  align-items: center;
  gap: .4rem;
  opacity: 0;
  transition: opacity .15s ease-out;
}

.project-item-actions-persistent {
  display: flex;
  align-items: center;
  gap: .4rem;
}

.project-item-root:hover .project-item-actions-hover,
.project-item-root:hover .hover-action {
  opacity: 1;
}

.remote-indicator {
  opacity: 0.5;
  pointer-events: none;
}

.hover-action {
  opacity: 0;
  transition: opacity .15s ease-out;
}

.project-item-container {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .5rem;
  width: 100%;
  height: 50px;
  padding: .4rem;
  box-sizing: border-box;
  color: var(--text);
}

.project-item-container-cards {
  height: 100%;
  flex-direction: column;
}

.project-item-container-footer {
  display: flex;
  align-items: center;
  width: 100%;
  height: 40px;
  min-height: 40px;
  box-sizing: border-box;
}

.project-item-content {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .4rem;
  width: 100%;
  height: 100%;
  box-sizing: border-box;
  overflow: hidden;
}

.project-item-content-cards {
  height: max-content;
}

.project-item-details {
  height: min-content;
  padding: .2rem;
  box-sizing: border-box;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  font-size: 14px;
  font-weight: 350;
}

[data-theme="dark"] .project-item-details {
  font-weight: 200;
}

.project-item-preview-container {
  display: flex;
  align-items: center;
  justify-content: center;
  min-width: 60px;
  height: 100%;
  aspect-ratio: 16 / 9;
  box-sizing: border-box;
  overflow: hidden;
  border-radius: var(--normal-radius);
  transition: all .2s ease-out;
}

.project-item-preview-container-cards {
  width: 100%;
  aspect-ratio: 16 / 9;
  border-radius: var(--normal-radius);
}

.project-item-preview-image {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  box-sizing: border-box;
  overflow: hidden;
  background-color: var(--surface-1);
}

.project-item-root {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: flex-start;
  gap: .2rem;
  width: 100%;
  height: min-content;
  min-width: 500px;
  box-sizing: border-box;
  overflow: hidden;
  color: var(--text);
  background-color: var(--surface-2);
  border-radius: var(--large-radius);
  outline: var(--transparent-line);
  outline-offset: -1px;
  transition: all .2s ease-out;
}

.project-item-root:hover {
  background-color: var(--surface-3);
  border-radius: var(--small-radius);
}

.project-item-root:hover :deep(.folder) {
  background-color: var(--surface-4);
  border-radius: 0px;
}

.project-item-root:hover :deep(.tab) {
  background-color: var(--surface-4);
  border-radius: var(--very-large-radius) var(--large-radius) 0 0;
}

.project-item-root:hover :deep(.tab::after) {
  box-shadow: -25px 0 0 0 var(--surface-4);
}

.project-item-root:hover .project-item-preview-container {
  border-radius: var(--tiny-radius);
}


.project-item-container-selected {
  outline: var(--transparent-line);
  outline-offset: -1px;
  background-color: var(--selected);
}

.project-item-container-selected :deep(.folder),
.project-item-container-selected:hover :deep(.folder) {
  background-color: var(--selected-soft);
}

.project-item-container-selected:hover {
  outline: var(--transparent-line);
  outline-offset: -1px;
  background-color: var(--selected);
}

.project-item-marked {
  outline: 1px solid var(--selected-soft);
  outline-offset: -1px;
  background-color: var(--selected-soft);
}

.project-item-marked:hover {
  outline: 1px solid var(--selected-soft);
  outline-offset: -1px;
  background-color: var(--selected-soft);
}

.project-item-marked.project-item-container-selected,
.project-item-marked.project-item-container-selected:hover {
  background-color: var(--selected);
}

.project-item-root-cards {
  min-width: 300px;
  height: 200px;
  border-radius: var(--large-radius);
}

.screenshot-thumb {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

/* Untracked list item styles */
.untracked-list-item {
  gap: 0.75rem;
  padding: 0.5rem 0.75rem;
}

.project-item-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  min-width: 32px;
  box-sizing: border-box;
}

.untracked-list-item .project-item-content {
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  gap: 0.1rem;
}

.project-item-path {
  font-size: 12px;
  color: var(--text-muted);
  opacity: 0.8;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
  width: 100%;
  padding: 0 0.2rem;
  box-sizing: border-box;
}
</style>




