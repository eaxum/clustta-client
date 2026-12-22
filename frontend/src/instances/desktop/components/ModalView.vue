<template>
  <div class="modal-mask" :class="{ 'modal-mask-progress': progressRunning }" 
     @click="closeModals" v-esc="closeModals" v-stop-propagation>
    <component v-for="modal in visibleModals" :key="modal.name" :is="modal.component" v-stop-propagation/>
  </div>
</template>

<script setup>
// imports
import { computed, defineAsyncComponent, onBeforeUnmount, onMounted } from 'vue';












// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useDndStore } from '@/stores/dnd';
import { useNotificationStore } from '@/stores/notifications';

const dndStore = useDndStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();

// props
const props = defineProps({
  component: String,
  show: Boolean,
});

// modal components mapping
const modalComponents = {
  // browser
  addDependencyPresetModal: defineAsyncComponent(() => import('@/instances/desktop/modals/AddDependencyPresetModal.vue')),
  addProjectModal: defineAsyncComponent(() => import('@/instances/desktop/modals/AddProjectModal.vue')),
  addWebLinkModal: defineAsyncComponent(() => import('@/instances/desktop/modals/AddWebLinkModal.vue')),
  addWorkspaceModal: defineAsyncComponent(() => import('@/instances/desktop/modals/AddWorkspaceModal.vue')),
  cloneProjectModal: defineAsyncComponent(() => import('@/instances/desktop/modals/CloneProjectModal.vue')),
  configAgentModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ConfigAgentModal.vue')),
  agentApprovalModal: defineAsyncComponent(() => import('@/instances/desktop/modals/AgentApprovalModal.vue')),
  consoleModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ConsoleModal.vue')),
  createAssetModal: defineAsyncComponent(() => import('@/instances/desktop/modals/CreateAssetModal.vue')),
  dependencyGraphModal: defineAsyncComponent(() => import('@/instances/desktop/modals/DependencyGraphModal.vue')),
  dependencyBuildPlanModal: defineAsyncComponent(() => import('@/instances/desktop/modals/DependencyBuildPlanModal.vue')),
  createCheckpointModal: defineAsyncComponent(() => import('@/instances/desktop/modals/CreateCheckpointModal.vue')),
  editCheckpointModal: defineAsyncComponent(() => import('@/instances/desktop/modals/EditCheckpointModal.vue')),
  createCollectionModal: defineAsyncComponent(() => import('@/instances/desktop/modals/CreateCollectionModal.vue')),
  createMultipleCheckpointsModal: defineAsyncComponent(() => import('@/instances/desktop/modals/CreateMultipleCheckpointsModal.vue')),
  editAssetModal: defineAsyncComponent(() => import('@/instances/desktop/modals/EditAssetModal.vue')),
  editCollectionModal: defineAsyncComponent(() => import('@/instances/desktop/modals/EditCollectionModal.vue')),
  editProjectModal: defineAsyncComponent(() => import('@/instances/desktop/modals/EditProjectModal.vue')),
  exportModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ExportModal.vue')),
  importItemsModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ImportItemsModal.vue')),
  projectDetailsModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ProjectDetailsModal.vue')),
  selectAppModal: defineAsyncComponent(() => import('@/instances/desktop/modals/SelectAppModal.vue')),
  uploadProjectModal: defineAsyncComponent(() => import('@/instances/desktop/modals/UploadProjectModal.vue')),

  // general
  appInfoModal: defineAsyncComponent(() => import('@/instances/desktop/modals/AppInfoModal.vue')),
  openSourceLicensesModal: defineAsyncComponent(() => import('@/instances/desktop/modals/OpenSourceLicensesModal.vue')),
  shareModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ShareModal.vue')),
  backUpProjectModal: defineAsyncComponent(() => import('@/instances/desktop/modals/BackUpProjectModal.vue')),
  confirmDangerousActionModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ConfirmDangerousActionModal.vue')),
  dirOnboardModal: defineAsyncComponent(() => import('@/instances/desktop/modals/DirOnboardModal.vue')),
  directoryConfigModal: defineAsyncComponent(() => import('@/instances/desktop/modals/DirectoryConfigModal.vue')),
  eulaModal: defineAsyncComponent(() => import('@/instances/desktop/modals/EulaModal.vue')),
  ignoreConfigModal: defineAsyncComponent(() => import('@/instances/desktop/modals/IgnoreConfigModal.vue')),
  importProjectModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ImportProjectModal.vue')),
  loginModal: defineAsyncComponent(() => import('@/instances/desktop/modals/LoginModal.vue')),
  popUpModal: defineAsyncComponent(() => import('@/instances/desktop/modals/PopUpModal.vue')),
  saveIgnorePresetModal: defineAsyncComponent(() => import('@/instances/desktop/modals/SaveIgnorePresetModal.vue')),

  // settings (project)
  addAssetTypeModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddAssetTypeModal.vue')),
  addCollaboratorModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddCollaboratorModal.vue')),
  addCollectionTypeModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddCollectionTypeModal.vue')),
  addRoleModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddRoleModal.vue')),
  addTagModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddTagModal.vue')),
  addTemplateModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddTemplateModal.vue')),
  editAssetTypeModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditAssetTypeModal.vue')),
  editCollectionTypeModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditCollectionTypeModal.vue')),
  duplicateRoleModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/DuplicateRoleModal.vue')),
  editRoleModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditRoleModal.vue')),
  preLaunchHookModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/PreLaunchHookModal.vue')),
  editTagModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditTagModal.vue')),
  editTemplateModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditTemplateModal.vue')),
  manageCollaboratorModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/ManageCollaboratorModal.vue')),

  // settings (user)
  addProjectTemplateModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddProjectTemplateModal.vue')),
  addUserAssetTypeModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddUserAssetTypeModal.vue')),
  addUserCollectionTypeModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddUserCollectionTypeModal.vue')),
  addUserTemplateModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/AddUserTemplateModal.vue')),
  duplicateProjectTemplateModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/DuplicateProjectTemplateModal.vue')),
  editProjectTemplateModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditProjectTemplateModal.vue')),
  editUserAssetTypeModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditUserAssetTypeModal.vue')),
  editUserCollectionTypeModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditUserCollectionTypeModal.vue')),
  editUserTemplateModal: defineAsyncComponent(() => import('@/instances/desktop/settings/modals/EditUserTemplateModal.vue')),

  // studio
  configClusttaCloudStudioModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ConfigClusttaCloudStudioModal.vue')),
  authenticationProviderModal: defineAsyncComponent(() => import('@/instances/desktop/modals/AuthenticationProviderModal.vue')),
  updateStudioModal: defineAsyncComponent(() => import('@/instances/desktop/modals/UpdateStudioModal.vue')),

  // sync
  syncConflictModal: defineAsyncComponent(() => import('@/instances/desktop/modals/SyncConflictModal.vue')),
  replicaConflictModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ReplicaConflictModal.vue')),

  // plans
  clusttaCloudModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ClusttaCloudModal.vue')),

  // integrations
  directoryMappingModal: defineAsyncComponent(() => import('@/instances/desktop/modals/DirectoryMappingModal.vue')),
  integrationAuthModal: defineAsyncComponent(() => import('@/instances/desktop/modals/IntegrationAuthModal.vue')),
  integrationLinkModal: defineAsyncComponent(() => import('@/instances/desktop/modals/IntegrationLinkModal.vue')),
  integrationSyncModal: defineAsyncComponent(() => import('@/instances/desktop/modals/IntegrationSyncModal.vue')),
  studioIntegrationConfigModal: defineAsyncComponent(() => import('@/instances/desktop/modals/StudioIntegrationConfigModal.vue')),
  notificationChannelModal: defineAsyncComponent(() => import('@/instances/desktop/modals/NotificationChannelModal.vue')),
  squashModal: defineAsyncComponent(() => import('@/instances/desktop/modals/SquashModal.vue')),
  assetTypeMappingModal: defineAsyncComponent(() => import('@/instances/desktop/modals/AssetTypeMappingModal.vue')),
  statusMappingModal: defineAsyncComponent(() => import('@/instances/desktop/modals/StatusMappingModal.vue')),

  // diagnostics
  submitDiagnosticsModal: defineAsyncComponent(() => import('@/instances/desktop/modals/SubmitDiagnosticsModal.vue')),

  // image viewer
  imageViewerModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ImageViewerModal.vue')),
  userProfileModal: defineAsyncComponent(() => import('@/instances/desktop/modals/UserProfileModal.vue')),
  dashboardWidgetModal: defineAsyncComponent(() => import('@/instances/desktop/modals/DashboardWidgetModal.vue')),

  // workflow
  composeWorkflowModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ComposeWorkflowModal.vue')),
  configWorkflowModal: defineAsyncComponent(() => import('@/instances/desktop/modals/ConfigWorkflowModal.vue')),
  selectWorkflowModal: defineAsyncComponent(() => import('@/instances/desktop/modals/SelectWorkflowModal.vue')),
};

// computed
// Checks if a progress operation is running.
const progressRunning = computed(() => notificationStore.getProgress.running);

// Returns list of currently visible modal components.
const visibleModals = computed(() => {
  return Object.entries(modals.modalStates)
    .filter(([name, isVisible]) => isVisible)
    .map(([name]) => ({
      name,
      component: modalComponents[name],
    }));
});

// methods
// Closes all modals unless they are restricted.
const closeModals = () => {
  const restrictedModals = ['dirOnboardModal', 'eulaModal'];
  if (restrictedModals.includes(modals.activeModal)) return;
  modals.disableAllModals();
};

// Handles clicks outside the modal to close it.
const handleClickOutside = (event) => {
  const restrictedModals = ['dirOnboardModal', 'eulaModal'];
  if (restrictedModals.includes(modals.activeModal)) return;
  if (modals.activeModal) {
    if (event && !event.target.closest('.modal-container')) {
      dndStore.resetValues();
      modals.disableAllModals();
    }
  }
};

// lifecycle hooks
let clickOutsideListenerTimer = null;

onMounted(() => {
  // Defer listener registration past the click event that mounted the modal.
  clickOutsideListenerTimer = setTimeout(() => {
    clickOutsideListenerTimer = null;
    document.addEventListener('click', handleClickOutside);
  }, 0);
});

onBeforeUnmount(() => {
  if (clickOutsideListenerTimer !== null) {
    clearTimeout(clickOutsideListenerTimer);
    clickOutsideListenerTimer = null;
  }
  document.removeEventListener('click', handleClickOutside);
});
</script>


<style scoped>

.modal-mask {
  position: absolute;
  z-index: 2;
  width: 100%;
  height: 100%;
  display: flex;
  transition: opacity var(--motion-duration-slow) ease;
  background-color: rgba(0, 0, 0, 0.5);
  align-items: center;
  justify-content: center;
  backdrop-filter: blur(3px);
  box-sizing: border-box;
}

.modal-mask-progress {
  cursor: wait;
}

:deep(.modal-container) {
  --motion-entry-offset: 6px;
  animation: var(--motion-surface-animation) var(--motion-duration-standard) var(--motion-easing-bounce) both;
  transform-origin: center center;
  will-change: transform, opacity;
}
</style>

