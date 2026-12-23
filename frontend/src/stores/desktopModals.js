import { defineStore } from "pinia";

export const useDesktopModalStore = defineStore("desktopModals", {
  state: () => ({
    editCheckpoint: null,
    notificationChannel: null,
    modalStates: {
      popUpModal: false,
      shareModal: false,
      confirmDangerousActionModal: false,
      loginModal: false,

      ignoreConfigModal: false,
      directoryConfigModal: false,
      appInfoModal: false,
      openSourceLicensesModal: false,
      eulaModal: false,
      dirOnboardModal: false,
      backUpProjectModal: false,
      importProjectModal: false,

      // browser
      addProjectModal: false,
      cloneProjectModal: false,
      editProjectModal: false,
      projectDetailsModal: false,
      uploadProjectModal: false,

      configWorkflowModal: false,
      selectWorkflowModal: false,

      createCollectionModal: false,
      editCollectionModal: false,

      createAssetModal: false,
      selectAppModal: false,
      editAssetModal: false,

      addWebLinkModal: false,

      createCheckpointModal: false,
      editCheckpointModal: false,
      createMultipleCheckpointsModal: false,

      importItemsModal: false,
      exportModal: false,
      addWorkspaceModal: false,
      addDependencyPresetModal: false,
      saveIgnorePresetModal: false,

      // settings
      addProjectTemplateModal: false,
      editProjectTemplateModal: false,
      duplicateProjectTemplateModal: false,

      addTemplateModal: false,
      editTemplateModal: false,

      addAssetTypeModal: false,
      editAssetTypeModal: false,

      addCollectionTypeModal: false,
      editCollectionTypeModal: false,

      addTagModal: false,
      editTagModal: false,

      manageCollaboratorModal: false,
      addCollaboratorModal: false,

      addRoleModal: false,
      duplicateRoleModal: false,
      editRoleModal: false,
      preLaunchHookModal: false,

      composeWorkflowModal: false,

      // user
      addUserTemplateModal: false,
      editUserTemplateModal: false,

      addUserAssetTypeModal: false,
      editUserAssetTypeModal: false,

      addUserCollectionTypeModal: false,
      editUserCollectionTypeModal: false,

      //studio
      configClusttaCloudStudioModal: false,
      updateStudioModal: false,
      authenticationProviderModal: false,

      // sync
      syncConflictModal: false,
      replicaConflictModal: false,

      // plans
      clusttaCloudModal: false,

      // integrations
      integrationAuthModal: false,
      integrationLinkModal: false,
      integrationSyncModal: false,
      directoryMappingModal: false,
      assetTypeMappingModal: false,
      statusMappingModal: false,
      studioIntegrationConfigModal: false,
      notificationChannelModal: false,

      // squash
      squashModal: false,

      // agent
      configAgentModal: false,
      consoleModal: false,
      agentApprovalModal: false,

      // dependency
      dependencyGraphModal: false,
      dependencyBuildPlanModal: false,

      // image viewer
      imageViewerModal: false,
      userProfileModal: false,
      dashboardWidgetModal: false,

      // diagnostics
      submitDiagnosticsModal: false,
    },

    activeModal: null,
    modalMaskVisible: false,
    loginModalInitialMode: "",
    createCollectionParentId: "",

    // Image viewer payload (thumbnail src + title + source file) for imageViewerModal.
    imageViewer: { src: "", title: "", filePath: "", extension: "" },
    dependencyBuildPlan: { rootAssetId: "", plan: null },
    authenticationProvider: null,
    authenticationRevision: 0,
  }),
  getters: {},
  actions: {
    setModalVisibility(modalName, value) {
      if (this.modalStates.hasOwnProperty(modalName)) {
        // Check if the modal is already active
        if (
          value &&
          this.activeModal !== null &&
          this.activeModal !== modalName
        ) {
          // Disable the currently active modal
          this.modalStates[this.activeModal] = false;
        }

        this.modalStates[modalName] = value;
        this.activeModal = value ? modalName : null;
        this.modalMaskVisible = this.isAnyModalActive();
        if (modalName === "loginModal" && !value) {
          this.loginModalInitialMode = "";
        }
      }
    },
    disableAllModals() {
      for (const modalName in this.modalStates) {
        this.modalStates[modalName] = false;
      }
      this.activeModal = null;
      this.modalMaskVisible = false;
      this.loginModalInitialMode = "";
      this.createCollectionParentId = "";
      this.authenticationProvider = null;
      this.notificationChannel = null;
    },
    isAnyModalActive() {
      return Object.values(this.modalStates).some((isVisible) => isVisible);
    },

    // Opens the image viewer modal with a fallback thumbnail src, title, and source file details.
    openImageViewer(src, title = "", filePath = "", extension = "") {
      this.imageViewer = { src, title, filePath, extension };
      this.setModalVisibility("imageViewerModal", true);
    },
    openDependencyBuildPlan(rootAssetId, plan = null) {
      this.dependencyBuildPlan = { rootAssetId, plan };
      this.setModalVisibility("dependencyBuildPlanModal", true);
    },
    openLoginModal(initialMode = "") {
      this.loginModalInitialMode = initialMode || "";
      this.setModalVisibility("loginModal", true);
    },
    openCreateCollectionModal(parentId = "") {
      this.createCollectionParentId = parentId || "";
      this.setModalVisibility("createCollectionModal", true);
    },
    openAuthenticationProviderModal(provider = null) {
      this.authenticationProvider = provider ? { ...provider } : null;
      this.setModalVisibility("authenticationProviderModal", true);
    },
    closeAuthenticationProviderModal(saved = false) {
      this.setModalVisibility("authenticationProviderModal", false);
      this.authenticationProvider = null;
      if (saved) this.authenticationRevision += 1;
    },
    closeCreateCollectionModal() {
      this.setModalVisibility("createCollectionModal", false);
      this.createCollectionParentId = "";
    },
    openNotificationChannelModal(channelItem) {
      this.notificationChannel = channelItem ? { ...channelItem } : null;
      this.setModalVisibility("notificationChannelModal", true);
    },
    closeNotificationChannelModal() {
      this.setModalVisibility("notificationChannelModal", false);
      this.notificationChannel = null;
    },
  },
});
