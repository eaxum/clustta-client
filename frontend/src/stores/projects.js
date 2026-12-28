import {
  CURRENT_PROJECT_SCHEMA,
  currentAPIInfo,
  negotiateStudioAPI,
} from '@/lib/apiCapabilities';
import { defineStore } from "pinia";
import {
  SettingsService,
  ProjectService,
  SyncService,
  FSService,
  StudioService,
} from "@/services";
import { useNotificationStore } from "./notifications";
import { useCommonStore } from "./common";
import { useUserStore } from "./users";
import { useCollectionStore } from "./collections";
import { useAssetStore } from '@/stores/assets';
import { useStageStore } from "./stages";
import { usePaneStore } from "./panes";
import { useTrayStates } from "./TrayStates";
import { useSettingsStore } from "./settings";
import { useCodeEditorStore } from './codeEditor';
import { useEntitlementStore } from "./entitlements";
import { usePlatformStore } from "./platform";
import emitter from "@/lib/mitt";
import { t } from "@/i18n";

const WEB_PRIVATE_STUDIOS_FEATURE = "private_studio_web";
const isSharedPersonalStudio = (studio) => studio?.hosting_mode === "shared_personal";
const isPersonalLikeStudio = (studio) => Boolean(studio && (studio.name === "Personal" || isSharedPersonalStudio(studio)));

const studioUrlRequests = new Map();
const studioCapabilityRequests = new Map();
const studioUrlCache = new Map();
const projectPreviewCache = new Map();
const projectPreviewRequests = new Map();
let pendingStudioRefresh = null;
let studioLoadSequence = 0;

const previewCacheKey = (project) => [
  project?.uri || "",
  project?.preview_id || "",
].join("|");

const studioCacheKey = (studio) => [
  studio?.id || "",
  studio?.url || "",
  studio?.alt_url || "",
].join("|");

const hasValidStudioCapabilities = (capabilities) => {
  const storage = capabilities?.project_storage;
  return (
    Array.isArray(storage?.supported_modes) &&
    storage.supported_modes.includes("compact") &&
    Array.isArray(storage?.available_modes) &&
    storage.available_modes.includes("compact") &&
    typeof storage?.conversion_supported === "boolean"
  );
};

const validateStudioCapabilities = (capabilities) => {
  if (!hasValidStudioCapabilities(capabilities)) {
    throw new Error("Studio returned an invalid project storage capability response");
  }
  return capabilities;
};

export const useProjectStore = defineStore("projects", {
  state: () => ({
    activeProject: null,
    projectSearchQuery: "",
    activeProjectCover: "",
    pinnedProjects: [],
    recentProjects: [],
    studioUrl: "",
    studioUrlKey: "",
    switchSeq: 0,
    isProjectGridView: true,
    showUntrackedProjects: true,
    lastStudio: "",
    projects: [],
    projectsLoaded: false,
    projectListingError: "",
    selectedStudio: null,
    studios: [],
    untrackedFiles: [],
    untrackedFilesIndex: {},
    untrackedFolders: [],
    selectedUntrackedItem: null,
    untrackedFoldersIndex: {},
    newUsers: {}, // Map of projectUri -> array of new user emails
    isProjectStatsExpanded: false,
    markedProjectIds: [],
    selectedProjects: [],
    firstSelectedProjectId: "",
    lastSelectedProjectId: "",
  }),
  getters: {
    getActiveProjectName: (state) => {
      if (state.projects.length && state.activeProject) {
        let project = state.activeProject;
        return project.name;
      }
      return "";
    },
    getSelectedStudioName: (state) => {
      if (state.selectedStudio) {
        return state.selectedStudio.name;
      }
      return "";
    },
    getProjects: (state) => {
      return state.projects;
    },
    getStudiosNames: (state) => {
      if (state.studios) {
        return state.studios.map((studio) => studio.name);
      }
      return [];
    },
    getActiveProject: (state) => {
      return state.activeProject;
    },
    activeProjectCanQuery: (state) => {
      const project = state.activeProject;
      return !!project?.is_downloaded && project.is_tracked !== false;
    },
    activeAPIVersion: state => state.selectedStudio?.api_version || '1',
    activeCapabilities: state => state.selectedStudio?.api_capabilities || [],
    supportsCapability: state => capability => (
      state.selectedStudio?.api_capabilities || []
    ).includes(capability),
    getActiveProjectUrl: (state) => {
      if (!state.activeProject) {
        return null;
      }
      if (state.activeProject.has_remote && state.activeProject.remote) {
        return state.activeProject.remote;
      }
      let projectName = state.activeProject.name;
      const projectUrl = state.getStudioUrl + "/" + projectName;
      return projectUrl;
    },
    getStudioUrl: (state) => {
      return state.studioUrl;
    },
    isCloudHosted: (state) => {
      if (isSharedPersonalStudio(state.selectedStudio)) return true;
      if (state.selectedStudio?.name === 'Personal' && !!state.activeProject?.has_remote && !!state.activeProject?.remote) return true;
      if (state.selectedStudio?.hosting_mode === 'cloud') return true;
      return false;
    },
    isPersonalRemote: (state) => {
      return isPersonalLikeStudio(state.selectedStudio)
        && !!state.activeProject?.has_remote
        && !!state.activeProject?.remote;
    },
    supportsIntegrations: (state) => {
      return !isPersonalLikeStudio(state.selectedStudio);
    },
    webAccessibleStudios: (state) => {
      const entitlementStore = useEntitlementStore();
      return (state.studios || []).filter((studio) => {
        if (!studio || studio.name === 'Personal' || studio.id === 'personal' || isSharedPersonalStudio(studio)) return false;
        if (studio.hosting_mode === 'cloud') return studio.active !== false;
        return Boolean(studio.hosting_mode) && entitlementStore.hasEffectiveFeature(WEB_PRIVATE_STUDIOS_FEATURE);
      });
    },
    hasWebAccessibleStudios() {
      return this.webAccessibleStudios.length > 0;
    },
    hasWebDashboardAccess() {
      return this.hasWebAccessibleStudios;
    },
    isActiveCloudStudioAdmin() {
      const userStore = useUserStore();
      const userId = userStore.user?.id;
      if (!userId || !userStore.isUserAuthenticated) return false;
      return (this.studios || []).some((studio) => {
        if (!studio || studio.hosting_mode !== 'cloud' || studio.active === false) return false;
        if (studio.owner_id && studio.owner_id === userId) return true;
        const users = studio.Users || studio.users || [];
        return users.some((member) => member.id === userId && member.role_name === 'admin');
      });
    },
    canAccessDiscover() {
      return useEntitlementStore().hasEffectiveFeature('talent_discovery') && this.isActiveCloudStudioAdmin;
    },

  },
  actions: {
    applyStudioAPI(studio, apiInfo) {
      if (!studio) return;
      const negotiated = negotiateStudioAPI(apiInfo);
      studio.api = negotiated.info;
      studio.api_version = negotiated.version;
      studio.api_capabilities = negotiated.capabilities;
    },

    async resolveStudioUrl(studio = this.selectedStudio, { force = false } = {}) {
      if (!studio || isPersonalLikeStudio(studio)) return studio?.url || "";

      const key = studioCacheKey(studio);
      if (!force && this.studioUrlKey === key && this.studioUrl) {
        return this.studioUrl;
      }
      if (!force && studioUrlCache.has(key)) {
        const cachedUrl = studioUrlCache.get(key);
        if (studioCacheKey(this.selectedStudio) === key) {
          this.studioUrl = cachedUrl;
          this.studioUrlKey = key;
        }
        return cachedUrl;
      }
      if (!force && studioUrlRequests.has(key)) {
        return studioUrlRequests.get(key);
      }

      const request = StudioService.ResolveStudioUrl(studio.url, studio.alt_url || "")
        .then((resolvedUrl) => {
          studioUrlCache.set(key, resolvedUrl);
          if (studioCacheKey(this.selectedStudio) === key) {
            this.studioUrl = resolvedUrl;
            this.studioUrlKey = key;
          }
          return resolvedUrl;
        })
        .finally(() => studioUrlRequests.delete(key));

      studioUrlRequests.set(key, request);
      return request;
    },
    async ensureStudioCapabilities(studio = this.selectedStudio, { force = false } = {}) {
      if (!studio || isPersonalLikeStudio(studio) || studio.hosting_mode === "cloud") {
        if (studio && !studio.api_version) this.applyStudioAPI(studio, currentAPIInfo());
        return studio?.capabilities || null;
      }

      const key = studioCacheKey(studio);
      if (
        !force &&
        hasValidStudioCapabilities(studio.capabilities) &&
        studio.project_schema &&
        studio.api_version
      ) {
        return studio.capabilities;
      }
      if (!force && studioCapabilityRequests.has(key)) {
        return studioCapabilityRequests.get(key);
      }

      const request = this.resolveStudioUrl(studio, { force })
        .then((effectiveUrl) => StudioService.GetStudioInfo(effectiveUrl))
        .then((info) => {
          const capabilities = validateStudioCapabilities(info.capabilities);
          const matchingStudio = this.studios.find((item) => studioCacheKey(item) === key);
          if (matchingStudio) {
            matchingStudio.capabilities = capabilities;
            matchingStudio.project_schema = info.project_schema || '';
            matchingStudio.has_logo = Boolean(info.has_logo);
            matchingStudio.logo_mtime = Number(info.logo_mtime || 0);
            this.applyStudioAPI(matchingStudio, info.api);
          }
          if (studioCacheKey(this.selectedStudio) === key) {
            this.selectedStudio.capabilities = capabilities;
            this.selectedStudio.project_schema = info.project_schema || '';
            this.selectedStudio.has_logo = Boolean(info.has_logo);
            this.selectedStudio.logo_mtime = Number(info.logo_mtime || 0);
            this.applyStudioAPI(this.selectedStudio, info.api);
          }
          return capabilities;
        })
        .finally(() => studioCapabilityRequests.delete(key));

      studioCapabilityRequests.set(key, request);
      return request;
    },
    async setActiveProject(project) {
      const currentProjectIdentifier = this.activeProject?.uri || this.activeProject?.id;
      const nextProjectIdentifier = project?.uri || project?.id;
      if (currentProjectIdentifier && currentProjectIdentifier !== nextProjectIdentifier) {
        const canChangeProject = await useCodeEditorStore().prepareForProjectChange();
        if (!canChangeProject) return false;
      }
      const commonStore = useCommonStore();
      this.activeProject = project;
      commonStore.workspaces = await SettingsService.GetProjectWorkspaces(
        project.id
      );
      return true;
    },
    // Selectable means a tracked, downloaded project (untracked and undownloaded
    // projects are excluded from multi-select operations).
    isProjectSelectable(project) {
      return !!(project && project.is_tracked !== false && project.is_downloaded);
    },
    // Resets all multi-select state for projects.
    clearProjectSelection() {
      this.markedProjectIds = [];
      this.selectedProjects = [];
      this.firstSelectedProjectId = "";
      this.lastSelectedProjectId = "";
    },
    // Handles a click on a project row, applying ctrl/cmd toggle, shift range,
    // or single-select semantics. `allTrackedProjects` is the ordered, flat list
    // of currently-selectable projects used to compute shift-ranges.
    handleProjectClick(event, project, allTrackedProjects) {
      const stage = useStageStore();

      // Untracked or undownloaded projects bypass multi-select entirely.
      if (!this.isProjectSelectable(project)) {
        this.clearProjectSelection();
        this.setActiveProject(project);
        return;
      }

      const id = project.id;
      const isCmdOrCtrl = stage.cmdOrCtrlKey ? stage.cmdOrCtrlKey(event) : (event.ctrlKey || event.metaKey);

      if (isCmdOrCtrl) {
        if (!this.markedProjectIds.includes(id)) {
          this.markedProjectIds.push(id);
          this.selectedProjects.push(project);
          this.lastSelectedProjectId = id;
          if (!this.firstSelectedProjectId) this.firstSelectedProjectId = id;
          this.setActiveProject(project);
        } else {
          this.markedProjectIds = this.markedProjectIds.filter((i) => i !== id);
          this.selectedProjects = this.selectedProjects.filter((p) => p.id !== id);
          if (this.firstSelectedProjectId === id) {
            this.firstSelectedProjectId = this.markedProjectIds[0] || "";
          }
          if (this.lastSelectedProjectId === id) {
            this.lastSelectedProjectId = this.markedProjectIds[this.markedProjectIds.length - 1] || "";
          }
          if (this.activeProject?.id === id) {
            const fallback = this.selectedProjects[this.selectedProjects.length - 1];
            if (fallback) this.setActiveProject(fallback);
          }
        }
      } else if (event.shiftKey && this.firstSelectedProjectId) {
        const firstIndex = allTrackedProjects.findIndex((p) => p.id === this.firstSelectedProjectId);
        const lastIndex = allTrackedProjects.findIndex((p) => p.id === id);

        if (firstIndex === -1 || lastIndex === -1) {
          this.firstSelectedProjectId = id;
          this.lastSelectedProjectId = "";
          this.markedProjectIds = [id];
          this.selectedProjects = [project];
          this.setActiveProject(project);
          return;
        }

        const start = Math.min(firstIndex, lastIndex);
        const end = Math.max(firstIndex, lastIndex);
        const range = allTrackedProjects.slice(start, end + 1);

        this.markedProjectIds = range.map((p) => p.id);
        this.selectedProjects = [...range];
        this.lastSelectedProjectId = id;
        this.setActiveProject(project);
      } else {
        this.firstSelectedProjectId = id;
        this.lastSelectedProjectId = "";
        this.markedProjectIds = [id];
        this.selectedProjects = [project];
        this.setActiveProject(project);
      }
    },
    // Pins all selected projects that are not already pinned.
    async bulkPinProjects() {
      const studioName = this.getSelectedStudioName;
      const targets = this.selectedProjects.filter(
        (p) => p.is_downloaded && !this.pinnedProjects.includes(p.id)
      );
      for (const project of targets) {
        try {
          await SettingsService.PinProject(studioName, project.id);
          if (!this.pinnedProjects.includes(project.id)) {
            this.pinnedProjects.push(project.id);
          }
        } catch (error) {
          console.error("Error pinning project:", project.id, error);
        }
      }
    },
    // Unpins all selected projects that are currently pinned.
    async bulkUnpinProjects() {
      const studioName = this.getSelectedStudioName;
      const targets = this.selectedProjects.filter((p) => this.pinnedProjects.includes(p.id));
      for (const project of targets) {
        try {
          await SettingsService.UnpinProject(studioName, project.id);
          this.pinnedProjects = this.pinnedProjects.filter((id) => id !== project.id);
        } catch (error) {
          console.error("Error unpinning project:", project.id, error);
        }
      }
    },
    // Toggles the closed/archived state of all selected projects matching the
    // requested target state. `targetClosed=true` archives, `false` unarchives.
    async bulkToggleClosedProjects(targetClosed) {
      const notificationStore = useNotificationStore();
      const studioName = this.selectedStudio?.name || "";
      const targets = this.selectedProjects.filter((p) => !!p.is_closed !== !!targetClosed);
      for (const project of targets) {
        const uri = project.has_remote && project.remote ? project.remote : project.uri;
        try {
          await ProjectService.ToggleCloseProject(uri, studioName);
          const idx = this.projects.findIndex((p) => p.id === project.id);
          if (idx !== -1) this.projects[idx].is_closed = targetClosed;
          if (this.activeProject?.id === project.id) {
            this.activeProject.is_closed = targetClosed;
          }
        } catch (error) {
          console.error("Error toggling project closed state:", project.id, error);
          notificationStore.errorNotification("Error updating project", error);
        }
      }
    },
    // Removes the local .clst file for each selected project (server copy stays).
    // Only acts on projects that are downloaded and have a remote.
    async bulkRemoveProjects({ deleteWorkingFiles } = {}) {
      const targets = this.selectedProjects.filter(
        (p) => p.has_remote && p.is_downloaded
      );
      for (const project of targets) {
        try {
          await FSService.DeleteFile(project.uri);
          if (deleteWorkingFiles && project.working_directory) {
            await FSService.DeleteFolder(project.working_directory);
          }
          this.removeProjectFromList(project.uri);
        } catch (error) {
          console.error("Error removing project:", project.id, error);
        }
      }
    },
    async gotoProject(project) {
      const isSameProject = this.activeProject?.uri === project.uri;
      if (!await this.setActiveProject(project)) return false;
      const commonStore = useCommonStore();
      const collectionStore = useCollectionStore();
      const assetStore = useAssetStore();
      const stage = useStageStore();
      const panes = usePaneStore();
      const trayStates = useTrayStates();

      const settingsStore = useSettingsStore();
      if (settingsStore.locationsStale) {
        const notificationStore = useNotificationStore();
        notificationStore.addNotification(
          t("notifications.locationStaleTitle"),
          t("notifications.locationStaleMessage"),
          "danger",
          false
        );
        return;
      }

      await FSService.SetProjectContext(project.uri);
      commonStore.activeWorkspace = "Project";
      commonStore.resetFilters();
      commonStore.snapshotWorkspace();

      collectionStore.collections = [];
      assetStore.assets = [];

      commonStore.navigatorMode = false;
      collectionStore.navigatedCollection = null;

      if (!isSameProject) {
        stage.markedItems = [];
        stage.selectedItems = [];
        stage.selectedItem = null;
        stage.markedAssets = [];
        stage.markedCollections = [];
        stage.markedResources = [];
        stage.firstSelectedAssetId = "";
        stage.lastSelectedAssetId = "";
        stage.firstSelectedCollectionId = "";
        stage.lastSelectedCollectionId = "";
        stage.firstSelectedItemId = "";
        stage.lastSelectedItemId = "";
        collectionStore.selectedCollection = null;
        assetStore.selectedAsset = null;
        this.selectedUntrackedItem = null;
        panes.setPaneVisibility("projectDetails", true);
      }

      stage.expandedCollections = {};
      stage.setStageVisibility("browser", true);
      await this.recordRecentProject(project);
    },
    async recordRecentProject(project) {
      const studio = this.selectedStudio;
      const userId = useUserStore().user?.id;
      if (!project?.id || !studio?.name) return;
      try {
        const recentProjects = await SettingsService.RecordRecentProject({
          id: project.id, name: project.name || '', icon: project.icon || '', uri: project.uri || '',
          studio_name: studio.name, studio_id: studio.id || '', has_remote: Boolean(project.has_remote),
          opened_at: '',
        });
        if (useUserStore().user?.id !== userId) return;
        if (this.selectedStudio?.name === studio.name) this.recentProjects = recentProjects;
        const { useDashboardStore } = await import('./dashboard');
        useDashboardStore().loadRecentProjects();
      } catch (error) {
        console.warn('Unable to record recent project:', error);
      }
    },
    addProjectToList(project) {
      if (!project) return;
      if (this.projects.some((p) => p.id === project.id || p.uri === project.uri)) return;
      const name = (project.name || "").toLowerCase();
      const insertAt = this.projects.findIndex(
        (p) => (p.name || "").toLowerCase().localeCompare(name) > 0
      );
      if (insertAt === -1) {
        this.projects.push(project);
      } else {
        this.projects.splice(insertAt, 0, project);
      }
    },
    // Removes a project from the in-memory list, or for remote projects marks it
    // as not-downloaded so it stays visible and can be re-downloaded.
    // Pass { force: true } to fully remove a remote project (e.g. deleted from the
    // server or left as a collaborator).
    removeProjectFromList(uri, { force = false } = {}) {
      if (!uri) return;
      const removed = this.projects.find((p) => p.uri === uri);

      if (removed && removed.has_remote && !force) {
        removed.is_downloaded = false;
        removed.is_unsynced = false;
        removed.preview = null;
        this.pinnedProjects = this.pinnedProjects.filter((p) => p.uri !== uri);
        this.recentProjects = this.recentProjects.filter((p) => p.uri !== uri);
        if (this.activeProject?.uri === uri) {
          this.activeProject = null;
        }
        this.markedProjectIds = this.markedProjectIds.filter((id) => id !== removed.id);
        this.selectedProjects = this.selectedProjects.filter((p) => p.id !== removed.id);
        if (this.firstSelectedProjectId === removed.id) this.firstSelectedProjectId = this.markedProjectIds[0] || "";
        if (this.lastSelectedProjectId === removed.id) this.lastSelectedProjectId = "";
        return;
      }

      this.projects = this.projects.filter((p) => p.uri !== uri);
      this.pinnedProjects = this.pinnedProjects.filter((p) => p.uri !== uri);
      this.recentProjects = this.recentProjects.filter((p) => p.uri !== uri);
      if (this.activeProject?.uri === uri) {
        this.activeProject = null;
      }
      if (removed) {
        this.markedProjectIds = this.markedProjectIds.filter((id) => id !== removed.id);
        this.selectedProjects = this.selectedProjects.filter((p) => p.id !== removed.id);
        if (this.firstSelectedProjectId === removed.id) this.firstSelectedProjectId = this.markedProjectIds[0] || "";
        if (this.lastSelectedProjectId === removed.id) this.lastSelectedProjectId = "";
      }
    },
    async loadProjects(seq = this.switchSeq, { awaitRefresh = true } = {}) {
      const notificationStore = useNotificationStore();
      const loadSequence = ++studioLoadSequence;
      if (pendingStudioRefresh?.cancel) {
        Promise.resolve(pendingStudioRefresh.cancel()).catch(console.warn);
      }
      pendingStudioRefresh = null;
      this.projectsLoaded = false;
      this.projectListingError = "";

      const studio = this.selectedStudio;
      const studioKey = studioCacheKey(studio);
      const accountID = useUserStore().user?.id;
      const isCurrent = () => seq === this.switchSeq && loadSequence === studioLoadSequence
        && studioCacheKey(this.selectedStudio) === studioKey && useUserStore().user?.id === accountID;
      const applyProjects = async (projects) => {
        if (!isCurrent()) return;
        for (const project of projects) {
          const cachedPreview = projectPreviewCache.get(previewCacheKey(project));
          if (cachedPreview) project.preview = cachedPreview;
        }
        this.projects = projects;
        const refreshed = projects.find(
          project => (project.id === this.activeProject?.id && project.remote === this.activeProject?.remote)
            || (this.activeProject?.uri && project.uri === this.activeProject.uri)
        );
        if (refreshed && this.activeProject) Object.assign(this.activeProject, refreshed);
        this.projectsLoaded = true;
        const { useDashboardStore } = await import('./dashboard');
        if (isCurrent()) useDashboardStore().syncStudioPinnedProjects(studio, this.projects, this.pinnedProjects);
      };

      const supportsCatalog = typeof ProjectService.GetCachedStudioProjects === 'function';
      if (supportsCatalog) {
        try {
          const cached = await ProjectService.GetCachedStudioProjects(studio.id || '', studio.name);
          if (!isCurrent()) return;
          if (cached.available) {
            this.projectListingError = cached.error || "";
            await applyProjects(cached.projects);
          }
        } catch (error) {
          if (!isCurrent()) return;
          console.warn('Could not load cached studio projects:', error);
        }
      }

      const refreshPromise = (async () => {
        try {
          await this.resolveStudioUrl(studio);
        } catch {
          studioUrlCache.delete(studioKey);
          if (isCurrent()) {
            this.studioUrl = studio.url;
            this.studioUrlKey = studioKey;
          }
        }
        if (!isCurrent()) return;

        const studioUrl = this.studioUrl;

        this.ensureStudioCapabilities(studio).catch((error) => {
          console.warn("Unable to negotiate studio API capabilities:", error);
        });

        // Update studio reachability after URL resolution
        import('./studio').then(({ useStudioStore }) => {
          if (!isCurrent()) return;
          const studioStore = useStudioStore();
          if (!isPersonalLikeStudio(studio)) {
            studioStore.checkStudioReachability();
          }
        });

        SettingsService.GetPinnedProjects(studio.name).then((response) => {
          if (!isCurrent()) return;
          this.pinnedProjects = response;
          import('./dashboard').then(({ useDashboardStore }) => {
            if (!isCurrent()) return;
            useDashboardStore().syncStudioPinnedProjects(studio, this.projects, response);
          });
        });
        SettingsService.GetRecentProjects(studio.name).then((response) => {
          if (!isCurrent()) return;
          this.recentProjects = response;
        });

        const args = [studioUrl, studio.name, studio.hosting_mode || '', studio.id || ''];
        const request = supportsCatalog
          ? ProjectService.RefreshStudioProjects(...args)
          : ProjectService.GetStudioProjects(...args);
        pendingStudioRefresh = request;
        try {
          const response = await request;
          if (!isCurrent()) return;
          this.projectListingError = supportsCatalog ? response.error || "" : "";
          await applyProjects(supportsCatalog ? response.projects : response);
        } catch (error) {
          if (!isCurrent()) return;
          this.projectListingError = String(error);
          console.error(error);
          if (!this.projectsLoaded) notificationStore.errorNotification("Error loading projects", error);
        } finally {
          if (pendingStudioRefresh === request) pendingStudioRefresh = null;
        }

        if (!isCurrent()) return;
        this.projectsLoaded = true;

        if (!supportsCatalog && studio.name === 'Personal') {
          this.refreshProjects({ showSkeleton: false, seq });
        }
      })();

      if (awaitRefresh) {
        await refreshPromise;
        return;
      }
      refreshPromise.catch(console.error);
    },
    async reloadActiveProject() {
      if (this.activeProject) {
        await ProjectService.ProjectInfo(this.activeProject.uri)
          .then((response) => {
            this.activeProject.sync_token = response.sync_token;
            if (response.version) {
              this.activeProject.version = response.version;
            }
            // find the project in the projects array and update it
            let projectIndex = this.projects.findIndex((project) => {
              return project.id === this.activeProject.id;
            });
            if (projectIndex !== -1) {
              this.projects[projectIndex] = this.activeProject;
            }

            this.refreshActiveProject();
          })
          .catch((error) => {
            console.error(error);
          });
      }
    },
    async refreshClonedProjectInfo(project) {
      const projectInfo = await ProjectService.ProjectInfo(project.uri);
      const trackedProject = this.projects.find(candidate => candidate.id === project.id) || project;

      Object.assign(trackedProject, {
        sync_token: projectInfo.sync_token,
        preview_id: projectInfo.preview_id,
        name: projectInfo.name,
        icon: projectInfo.icon,
        version: projectInfo.version,
        uri: projectInfo.uri,
        working_directory: projectInfo.working_directory,
        remote: projectInfo.remote,
        has_remote: projectInfo.has_remote,
        is_closed: projectInfo.is_closed,
        ignore_list: projectInfo.ignore_list,
        is_downloaded: true,
        is_tracked: true,
      });

      this.activeProject = trackedProject;
      return trackedProject;
    },
    async refreshProjects({ showSkeleton = true, seq = this.switchSeq } = {}) {
      const stage = useStageStore();
      const listing = this.projects;
      const isCurrent = () => seq === this.switchSeq && this.projects === listing;
      const supportsCatalog = typeof ProjectService.GetCachedStudioProjects === "function";

      if (showSkeleton) {
        this.projectsLoaded = false;
      }

      // Parallelize project status checks
      await Promise.all(listing.map(async (project) => {
        if (!isCurrent()) return;
        if (supportsCatalog && (!project.is_downloaded || !project.is_tracked)) return;
        const exists = await FSService.Exists(project.uri);
        if (!isCurrent()) return;
        if (exists) {
          if (!isCurrent()) return;
          project.is_downloaded = true;
          try {
            const isUnsynced = await SyncService.IsUnsynced(project.uri);
            if (!isCurrent()) return;
            project.is_unsynced = isUnsynced;
          } catch (error) {
            console.log(error);
          }
        } else {
          if (!isCurrent()) return;
          project.is_downloaded = false;
          project.is_unsynced = false;
        }
      }));

      if (!isCurrent()) return;

      if (this.activeProject && stage.activeStage !== 'projects') {
        await this.refreshActiveProject();
      }

      if (showSkeleton && isCurrent()) {
        this.projectsLoaded = true;
      }
    },
    async loadProjectPreview(project) {
      if (!project || !project.uri || !project.is_downloaded || project.is_tracked === false) {
        return "";
      }
      const key = previewCacheKey(project);
      if (projectPreviewCache.has(key)) {
        const cached = projectPreviewCache.get(key);
        project.preview = cached;
        return cached;
      }
      if (projectPreviewRequests.has(key)) {
        const pending = await projectPreviewRequests.get(key);
        if (pending) {
          project.preview = pending;
        }
        return pending;
      }

      const request = (async () => {
        try {
          if (!await FSService.Exists(project.uri)) {
            return "";
          }
          const preview = await ProjectService.GetPreview(project.uri);
          const dataUrl = preview ? "data:image/png;base64," + preview : "";
          projectPreviewCache.set(key, dataUrl);
          if (dataUrl) {
            project.preview = dataUrl;
          }
          return dataUrl;
        } catch (error) {
          console.log(error);
          return "";
        } finally {
          projectPreviewRequests.delete(key);
        }
      })();

      projectPreviewRequests.set(key, request);
      return request;
    },
    async refreshProjectsPreview() {
      // Parallelize preview fetching
      await Promise.all(this.projects.map(async (project) => {
        await this.loadProjectPreview(project);
      }));
    },
    async refreshProjectPreview(projectId) {
      let projectIndex = this.projects.findIndex((project) => {
        return project.id === projectId;
      });
      let project = this.projects[projectIndex];
      if (!project) return;
      for (const cachedKey of Array.from(projectPreviewCache.keys())) {
        if (cachedKey.startsWith(`${project.uri}|`)) {
          projectPreviewCache.delete(cachedKey);
        }
      }
      if (await FSService.Exists(project.uri)) {
        await ProjectService.GetPreview(project.uri)
          .then(async (preview) => {
            const dataUrl = preview ? "data:image/png;base64," + preview : "";
            projectPreviewCache.set(previewCacheKey(project), dataUrl);
            this.projects[projectIndex].preview = dataUrl;
          })
          .catch((error) => {
            console.log(error);
            // notificationStore.errorNotification("Error Loading Data", error)
          });
      }
    },
    async refreshActiveProject() {
      let project = this.getActiveProject;
      if (!project) return;
      if (usePlatformStore().isWeb) {
        project.is_downloaded = true;
        project.is_unsynced = false;
        return;
      }

      if (await FSService.Exists(project.uri)) {
        project.is_downloaded = true;
        await SyncService.IsUnsynced(project.uri)
          .then(async (isUnsynced) => {
            project.is_unsynced = isUnsynced;
          })
          .catch((error) => {
            console.log(error);
            // notificationStore.errorNotification("Error Loading Data", error)
          });
      } else {
        project.is_downloaded = false;
        project.is_unsynced = false;
      }
    },
    async refreshUnsyncedState() {
      const project = this.activeProject;
      if (!project?.uri || !project.is_downloaded || project.is_tracked === false) return;
      try {
        project.is_unsynced = await SyncService.IsUnsynced(project.uri);
        emitter.emit('project-unsynced-changed');
      } catch (error) {
        console.log(error);
      }
    },
    applyStartupPreferences(prefs) {
      if (!prefs) return;
      if (typeof prefs.project_grid_view === 'boolean') {
        this.isProjectGridView = prefs.project_grid_view;
      }
      if (typeof prefs.show_untracked_projects === 'boolean') {
        this.showUntrackedProjects = prefs.show_untracked_projects;
      }
      if (typeof prefs.last_studio === 'string') {
        this.lastStudio = prefs.last_studio;
      }
    },
    applyStudios(data) {
      const previousStudios = new Map(
        this.studios.map((studio) => [studioCacheKey(studio), studio])
      );
      const currentSelectedKey = this.selectedStudio ? studioCacheKey(this.selectedStudio) : "";
      this.studios = data.map((studio) => {
        const previous = previousStudios.get(studioCacheKey(studio));
        if (hasValidStudioCapabilities(previous?.capabilities)) {
          studio.capabilities = previous.capabilities;
        }
        const managedAPI = isPersonalLikeStudio(studio) || studio.hosting_mode === 'cloud'
          ? currentAPIInfo()
          : undefined;
        if (managedAPI && !studio.project_schema) {
          studio.project_schema = CURRENT_PROJECT_SCHEMA;
        }
        this.applyStudioAPI(studio, previous?.api || studio.api || managedAPI);
        return studio;
      });
      const matchStudio = (list, key, name) => (
        (key ? list.find((item) => studioCacheKey(item) === key) : null)
        || list.find((item) => item.name === name)
      );
      if (import.meta.env.VITE_PLATFORM === 'web' && this.webAccessibleStudios.length > 0) {
        this.selectedStudio = matchStudio(this.webAccessibleStudios, currentSelectedKey, this.lastStudio)
          || this.webAccessibleStudios[0];
      } else {
        this.selectedStudio = matchStudio(this.studios, currentSelectedKey, this.lastStudio)
          || this.studios[0];
      }
      const nextSelectedKey = this.selectedStudio ? studioCacheKey(this.selectedStudio) : "";
      if (nextSelectedKey !== currentSelectedKey) {
        this.studioUrl = "";
        this.studioUrlKey = "";
      }
    },
    async loadCachedStudios() {
      if (typeof SettingsService.GetCachedStudios !== 'function') return false;
      try {
        const data = await SettingsService.GetCachedStudios();
        if (!Array.isArray(data) || data.length === 0) return false;
        this.applyStudios(data);
        return true;
      } catch (error) {
        console.warn("Could not load cached studios:", error);
        return false;
      }
    },
    async loadStudios({ awaitUsers = true } = {}) {
      const notificationStore = useNotificationStore();
      await SettingsService.GetStudios()
        .then(async (data) => {
          this.applyStudios(data);

          // Fetch studio users for managed studios so permissions are available immediately
          if (!isPersonalLikeStudio(this.selectedStudio)) {
            const loadUsers = async () => {
              const { useStudioStore } = await import('./studio');
              await useStudioStore().getStudioUsers();
            };
            if (awaitUsers) {
              await loadUsers();
            } else {
              loadUsers().catch((error) => console.warn("Failed to refresh studio users:", error));
            }
          }
        })
        .catch((error) => {
          console.log(error);
          notificationStore.errorNotification("Loading Studios", error);
        });
    },
    async selectStudio(studio) {
      if (this.activeProject && !await useCodeEditorStore().prepareForProjectChange()) return false;
      const commonStore = useCommonStore();
      const seq = ++this.switchSeq;
      const key = studioCacheKey(studio);
      this.activeProject = null;
      this.projects = [];
      this.selectedStudio = studio;
      this.studioUrl = studioUrlCache.get(key) || "";
      this.studioUrlKey = this.studioUrl ? key : "";
      this.clearProjectSelection();
      commonStore.resetFilters();
      commonStore.snapshotWorkspace();
      await this.loadProjects(seq);
      const { useStudioStore } = await import('@/stores/studio');
      const studioStore = useStudioStore();
      studioStore.studioUsers = [];
      if (!isPersonalLikeStudio(studio)) {
        await studioStore.getStudioUsers();
      }
      if (seq === this.switchSeq) {
        SettingsService.SetLastStudio(studio.name);
        const { refreshEntitlements } = await import('@/lib/sync');
        refreshEntitlements();
      }
      return true;
    },
    async refreshUntrackedItems() {
      let untrackedFiles = [];
      let untrackedFolders = [];
      for (let untrackedFile of this.untrackedFiles) {
        let isIgnored = await ProjectService.IsIgnored(
          untrackedFile.item_path + untrackedFile.extension,
          this.activeProject.ignore_list
        );
        if (isIgnored) {
          continue;
        }
        untrackedFiles.push(untrackedFile);
      }
      for (let untrackedFolder of this.untrackedFolders) {
        let isIgnored = await ProjectService.IsIgnored(
          untrackedFolder.item_path,
          this.activeProject.ignore_list
        );
        if (isIgnored) {
          continue;
        }
        untrackedFolders.push(untrackedFolder);
      }
      this.untrackedFiles = untrackedFiles;
      this.untrackedFolders = untrackedFolders;
      await this.rebuildUntrackedAssetIndex();
      await this.rebuildUntrackedCollectionIndex();
    },
    async rebuildUntrackedAssetIndex() {
      let untrackedFilesIndex = {};
      for (let i = 0; i < this.untrackedFiles.length; i++) {
        let untrackedAssetId = this.untrackedFiles[i].id;
        untrackedFilesIndex[untrackedAssetId] = i;
      }
      this.untrackedFilesIndex = untrackedFilesIndex;
    },
    async rebuildUntrackedCollectionIndex() {
      let untrackedFoldersIndex = {};
      for (let i = 0; i < this.untrackedFolders.length; i++) {
        let untrackedCollectionId = this.untrackedFolders[i].id;
        untrackedFoldersIndex[untrackedCollectionId] = i;
      }
      this.untrackedFoldersIndex = untrackedFoldersIndex;
    },
    findUntrackedAsset(id) {
      let untrackedAssetIndex = this.untrackedFilesIndex[id];
      return this.untrackedFiles[untrackedAssetIndex];
    },
    findUntrackedCollection(id) {
      let untrackedFolderIndex = this.untrackedFoldersIndex[id];
      return this.untrackedFolders[untrackedFolderIndex];
    },
    removeUntrackedAsset(id) {
      let untrackedAssetIndex = this.untrackedFilesIndex[id];
      this.untrackedFiles.splice(untrackedAssetIndex, 1);
    },
    removeUntrackedCollection(id) {
      let untrackedFolderIndex = this.untrackedFoldersIndex[id];
      this.untrackedFolders.splice(untrackedFolderIndex, 1);
    },
    async getUntrackedItems() {
      const stage = useStageStore();
      if (stage.activeStage !== "browser") {
        return;
      }
      const userStore = useUserStore();
      const collectionStore = useCollectionStore();
      const assetStore = useAssetStore();
      const ignoredExtensions = ["blend1", ".tif", "tmp"];
      let project = this.activeProject;
      if (project) {

        // let untrackedItems = await ProjectService.GetUntrackedItems(
        //   project.working_directory,
        //   project.uri,
        //   ignoredExtensions
        // );

        // let untrackedFiles = [];
        // let untrackedFolders = [];
        // let projectWorkingDir = project.working_directory;
        // let assets = untrackedItems.assets;
        // let collections = untrackedItems.collections;
        // for (let asset of assets) {
        //   const itemPath = asset.asset_path
        //     .replace(/^\/+|\/+$/g, "")
        //     .replace(/\\/g, "/");
        //   let collectionPath = "";
        //   const itemPathCollections = itemPath.split("/");

        //   if (itemPathCollections.length > 1) {
        //     // Take all elements except the last one
        //     const pathWithoutLast = itemPathCollections.slice(0, -1);
        //     collectionPath = pathWithoutLast.join("/");
        //   }
        //   let untrackedFile = {
        //     ...asset,
        //     asset_type_icon: "generic",
        //     item_path: itemPath,
        //     collection_path: collectionPath,
        //     item_type: "file",
        //     type: "untracked_asset",
        //   };
        //   untrackedFiles.push(untrackedFile);
        // }
        // for (let collection of collections) {
        //   if (collection.file_path == "") {
        //     continue;
        //   }
        //   const itemPath = collection.collection_path
        //     .replace(/^\/+|\/+$/g, "")
        //     .replace(/\\/g, "/");
        //   // Handle collection path calculation
        //   let collectionPath = "";
        //   const itemPathCollections = itemPath.split("/");

        //   if (itemPathCollections.length > 1) {
        //     // Take all elements except the last one
        //     const pathWithoutLast = itemPathCollections.slice(0, -1);
        //     collectionPath = pathWithoutLast.join("/");
        //   }
        //   let untrackedFolder = {
        //     ...collection,
        //     collection_type_icon: "folder",
        //     item_path: itemPath,
        //     collection_path: collectionPath,
        //     item_type: "folder",
        //     type: "untracked_collection",
        //   };
        //   untrackedFolders.push(untrackedFolder);
        // }

        // // Sort function for both files and folders
        // const sortByPathAndName = (a, b) => {
        //   // First compare by collection_path
        //   if (a.collection_path !== b.collection_path) {
        //     return a.collection_path.localeCompare(b.collection_path);
        //   }
        //   // Then compare by name
        //   return a.name.localeCompare(b.name);
        // };

        // // Sort both arrays
        // untrackedFiles.sort(sortByPathAndName);
        // untrackedFolders.sort(sortByPathAndName);

        // this.untrackedFiles = untrackedFiles;
        // this.untrackedFolders = untrackedFolders;

      }
    },
    selectUntrackedItem(item) {
      this.selectedUntrackedItem = item;
    },
    
    // New user management methods
    addNewUsersToProject(projectUri, userEmails) {
      if (!this.newUsers[projectUri]) {
        this.newUsers[projectUri] = [];
      }
      
      // Add only unique emails that aren't already tracked
      const uniqueEmails = userEmails.filter(email => 
        !this.newUsers[projectUri].includes(email)
      );
      
      this.newUsers[projectUri].push(...uniqueEmails);
    },
    
    getNewUsersForProject(projectUri) {
      return this.newUsers[projectUri] || [];
    },
    
    clearNewUsersForProject(projectUri) {
      delete this.newUsers[projectUri];
    },
    
    hasNewUsersForProject(projectUri) {
      return this.newUsers[projectUri] && this.newUsers[projectUri].length > 0;
    },
    
    updateProjectName(projectId, newName, oldName) {
      // Find and update the project in the projects array
      const projectIndex = this.projects.findIndex(p => p.id === projectId);
      if (projectIndex !== -1) {
        const project = this.projects[projectIndex];
        project.name = newName;
        
        // Update URI: replace old name with new name in the path
        if (project.uri) {
          project.uri = project.uri.replace(`${oldName}.clst`, `${newName}.clst`);
        }
        
        // Update remote URL if it exists
        if (project.remote) {
          project.remote = project.remote.replace(`${oldName}`, `${newName}`);
        }
      }
      
      // Update activeProject if it's the one being renamed
      if (this.activeProject && this.activeProject.id === projectId) {
        this.activeProject.name = newName;
        
        // Update URI for active project
        if (this.activeProject.uri) {
          this.activeProject.uri = this.activeProject.uri.replace(`${oldName}.clst`, `${newName}.clst`);
        }
        
        // Update remote URL for active project
        if (this.activeProject.remote) {
          this.activeProject.remote = this.activeProject.remote.replace(`${oldName}`, `${newName}`);
        }
      }
    },

    // Opens a .clst file from an arbitrary location.
    // If the project belongs to a known studio and is already listed, navigates to it.
    // Otherwise, temporarily adds it to the Personal studio project list.
    async openClusttaFile(fileInfo) {
      const notificationStore = useNotificationStore();
      const stage = useStageStore();

      const studioName = fileInfo.studio_name || "Personal";

      // Check if the project's studio matches the currently selected studio
      const matchingStudio = this.studios.find(s => s.name === studioName);

      if (matchingStudio && matchingStudio.name === this.selectedStudio?.name) {
        // Same studio - check if project is already in the list
        const existingProject = this.projects.find(p => p.id === fileInfo.id);
        if (existingProject) {
          await this.gotoProject(existingProject);
          stage.setStageVisibility("browser", true);
          return;
        }
      }

      if (matchingStudio && matchingStudio.name !== "Personal") {
        // Project belongs to a different known studio - switch to it and look for the project
        await this.selectStudio(matchingStudio);
        const existingProject = this.projects.find(p => p.id === fileInfo.id);
        if (existingProject) {
          await this.gotoProject(existingProject);
          stage.setStageVisibility("browser", true);
          return;
        }
      }

      // Project is not in any known studio directory - open temporarily in first studio
      const fallbackStudio = this.studios[0];
      if (fallbackStudio && this.selectedStudio?.name !== fallbackStudio.name) {
        await this.selectStudio(fallbackStudio);
      }

      // Build a temporary ProjectInfo from the file info and add to list
      let projectInfo;
      try {
        projectInfo = await ProjectService.ProjectInfo(fileInfo.file_path);
      } catch (error) {
        notificationStore.errorNotification("Failed to read project file", error);
        return;
      }

      projectInfo.uri = fileInfo.file_path;
      projectInfo.is_downloaded = true;
      projectInfo.is_external = true;

      // Avoid duplicates
      const alreadyAdded = this.projects.find(p => p.id === projectInfo.id);
      if (alreadyAdded) {
        await this.gotoProject(alreadyAdded);
      } else {
        this.projects.unshift(projectInfo);
        await this.gotoProject(projectInfo);
      }

      stage.setStageVisibility("browser", true);
    },
  },
});




