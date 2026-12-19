import { defineStore } from "pinia";
import {
  SettingsService,
} from "@/services";
import { useCollectionStore } from "@/stores/collections";

const cloneFilterList = (filters) => JSON.parse(JSON.stringify(filters ?? []));

const VIEW_MODE_COLUMNS = 'columns';
const VIEW_MODE_GRID = 'grid';
const VIEW_MODE_KANBAN = 'kanban';
const VIEW_MODE_LIST = 'list';
const VALID_VIEW_MODES = new Set([VIEW_MODE_LIST, VIEW_MODE_GRID, VIEW_MODE_KANBAN, VIEW_MODE_COLUMNS]);
const GRID_MIN_WIDTH = 240;

export const useCommonStore = defineStore("common", {
  state: () => ({
    activeFilters: [],
    resourceFilters: [],
    assetFilters: [],
    collectionFilters: [],
    hasAssignees: false,
    noAssignees: false,
    reloadFilters: false,
    showFullPath: false,
    hideExtensions: true,
    showThumbs: true,
    showUntracked: true,
    showCollections: true,
    showAssets: true,
    onlyAssets: false,
    onlyCollections: false,
    showTasks: true,
    showResources: true,
    showChildCollections: true,
    showChildAssets: true,
    showChildResources: true,
    showDependencies: true,
    useDeep: false,
    navigatorMode: false,
    viewMode: VIEW_MODE_LIST,
    defaultViewMode: VIEW_MODE_LIST,
    previousViewMode: null,
    sortBy: 'name',
    sortOrder: 'asc',
    gridSize: 200,
    gridMinWidth: GRID_MIN_WIDTH,
    listItemHeight: 42,
    listItemGap: 2,

    filterDependencyAssets: true,
    filterDependencyCollections: true,
    filterDependencyResources: true,

    viewSearchQuery: "",
    workspaceSearchQuery: "",
    fileStates: [
      { name: "normal", type: "state", icon: "circle-check-go" },
      { name: "modified", type: "state", icon: "plus-stone" },
      { name: "outdated", type: "state", icon: "circle-check-alert" },
      { name: "fetchable", type: "state", icon: "fetch" },
      { name: "missing", type: "state", icon: "alert" },
    ],
    syncOptions: [
      { name: "All", active: false, icon: "four-squares" },
      {
        name: "Only Latest Checkpoints",
        active: true,
        icon: "layers",
      },
      { name: "Dependencies", active: true, icon: "dependency" },
      { name: "All Assets/Resources", active: false, icon: "brush" },
      { name: "Templates", active: false, icon: "file" },
    ],
    workspaces: [],
    projectWorkflows: [],
    activeWorkspace: "Project",
    savedWorkspaceSnapshot: null,
    ghostCardStyle: {
      leaving: false,
      pos: { x: 0, y: 0 },
      width: 0,
      cursorDistance: { x: 0, y: 0 },
      transform: "",
    },
  }),
  getters: {
    useColumns: (state) => state.viewMode === VIEW_MODE_COLUMNS,
    useGrid: (state) => state.viewMode === VIEW_MODE_GRID,
    getCollections: (state) => {
      return state.collections;
    },
    getAssets: (state) => {
      return state.assets;
    },
    getResources: (state) => {
      return state.resources;
    },
    isWorkspaceDirty: (state) => {
      if (!state.savedWorkspaceSnapshot) return false;
      const snap = state.savedWorkspaceSnapshot;
      const collectionStore = useCollectionStore();
      const currentPath = collectionStore.navigatedCollection?.collection_path
        || collectionStore.navigatedCollection?.item_path
        || null;
      return (
        JSON.stringify(state.assetFilters) !== JSON.stringify(snap.assetFilters) ||
        JSON.stringify(state.collectionFilters) !== JSON.stringify(snap.collectionFilters) ||
        JSON.stringify(state.resourceFilters) !== JSON.stringify(snap.resourceFilters) ||
        state.showCollections !== snap.showCollections ||
        state.showAssets !== snap.showAssets ||
        state.onlyAssets !== snap.onlyAssets ||
        state.onlyCollections !== snap.onlyCollections ||
        state.showTasks !== snap.showTasks ||
        state.showResources !== snap.showResources ||
        state.showChildCollections !== snap.showChildCollections ||
        state.showChildAssets !== snap.showChildAssets ||
        state.showChildResources !== snap.showChildResources ||
        state.showDependencies !== snap.showDependencies ||
        state.useDeep !== snap.useDeep ||
        state.hasAssignees !== snap.hasAssignees ||
        state.noAssignees !== snap.noAssignees ||
        state.viewSearchQuery !== snap.workspaceSearchQuery ||
        state.viewMode !== snap.viewMode ||
        currentPath !== snap.collectionPath
      );
    },
  },
  actions: {
    applyStartupPreferences(prefs) {
      if (!prefs) return;
      if (VALID_VIEW_MODES.has(prefs.default_view_mode)) {
        this.defaultViewMode = prefs.default_view_mode;
        this.viewMode = prefs.default_view_mode;
      }
      if (typeof prefs.show_untracked === 'boolean') {
        this.showUntracked = prefs.show_untracked;
      }
    },
    async initializePreferences() {
      const [modeResult, untrackedResult] = await Promise.allSettled([
        SettingsService.GetDefaultViewMode(),
        SettingsService.GetUntrackedVisibility(),
      ]);
      this.applyStartupPreferences({
        default_view_mode: modeResult.status === 'fulfilled' ? modeResult.value : undefined,
        show_untracked: untrackedResult.status === 'fulfilled' ? untrackedResult.value : undefined,
      });
    },
    setActiveWorkspace(workspace) {
      this.activeWorkspace = workspace.name;
      this.assetFilters = cloneFilterList(workspace.filters.assetFilters);
      this.collectionFilters = cloneFilterList(workspace.filters.collectionFilters);
      this.resourceFilters = cloneFilterList(workspace.filters.resourceFilters);

      this.showCollections = workspace.filters.showCollections;
      this.showAssets = workspace.filters.showAssets;
      this.onlyAssets = workspace.filters.onlyAssets;
      this.onlyCollections = workspace.filters.onlyCollections ?? false;
      if (this.onlyAssets) this.onlyCollections = false;
      if (this.onlyCollections) this.onlyAssets = false;
      this.showTasks = workspace.filters.showTasks ?? true;
      this.showResources = workspace.filters.showResources;
      this.showChildCollections = workspace.filters.showChildCollections;
      this.showChildAssets = workspace.filters.showChildAssets;
      this.showChildResources = workspace.filters.showChildResources;
      this.showDependencies = workspace.filters.showDependencies;
      this.useDeep = workspace.filters.useDeep;

      this.hasAssignees = workspace.filters.hasAssignees;
      this.noAssignees = workspace.filters.noAssignees;

      this.workspaceSearchQuery = workspace.workspaceSearchQuery;
      this.viewSearchQuery = workspace.workspaceSearchQuery || '';
      this.applyViewMode(workspace.viewMode || this.defaultViewMode);
      this.snapshotWorkspace();
    },
    applyViewMode(mode) {
      this.viewMode = VALID_VIEW_MODES.has(mode) ? mode : VIEW_MODE_LIST;
    },
    snapshotWorkspace() {
      const collectionStore = useCollectionStore();
      this.savedWorkspaceSnapshot = {
        assetFilters: JSON.parse(JSON.stringify(this.assetFilters)),
        collectionFilters: JSON.parse(JSON.stringify(this.collectionFilters)),
        resourceFilters: JSON.parse(JSON.stringify(this.resourceFilters)),
        showCollections: this.showCollections,
        showAssets: this.showAssets,
        onlyAssets: this.onlyAssets,
        onlyCollections: this.onlyCollections,
        showTasks: this.showTasks,
        showResources: this.showResources,
        showChildCollections: this.showChildCollections,
        showChildAssets: this.showChildAssets,
        showChildResources: this.showChildResources,
        showDependencies: this.showDependencies,
        useDeep: this.useDeep,
        hasAssignees: this.hasAssignees,
        noAssignees: this.noAssignees,
        workspaceSearchQuery: this.viewSearchQuery,
        viewMode: this.viewMode,
        collectionPath: collectionStore.navigatedCollection?.collection_path
          || collectionStore.navigatedCollection?.item_path
          || null,
      };
    },
    getCurrentWorkspaceState() {
      return {
        assetFilters: cloneFilterList(this.assetFilters),
        collectionFilters: cloneFilterList(this.collectionFilters),
        resourceFilters: cloneFilterList(this.resourceFilters),
        showCollections: this.showCollections,
        showAssets: this.showAssets,
        onlyAssets: this.onlyAssets,
        onlyCollections: this.onlyCollections,
        showTasks: this.showTasks,
        showResources: this.showResources,
        showChildCollections: this.showChildCollections,
        showChildAssets: this.showChildAssets,
        showChildResources: this.showChildResources,
        showDependencies: this.showDependencies,
        useDeep: this.useDeep,
        hasAssignees: this.hasAssignees,
        noAssignees: this.noAssignees,
      };
    },
    resetFilters() {
        (this.showCollections = true),
        (this.showAssets = true),
        (this.onlyAssets = false),
        (this.onlyCollections = false),
        (this.showTasks = true),
        (this.showResources = true),
        (this.showChildCollections = true),
        (this.showChildAssets = true),
        (this.showChildResources = true),
        (this.useDeep = false);
      this.hasAssignees = false;
      this.noAssignees = false;
      this.showDependencies = true;
      this.assetFilters = [];
      this.collectionFilters = [];
      this.resourceFilters = [];
      this.workspaceSearchQuery = "";
      this.viewSearchQuery = "";
      this.applyViewMode(this.defaultViewMode);
    },
    async setUntrackedVisibility(value) {
      this.showUntracked = value;
      defaultShowUntracked = value;
      await SettingsService.SetUntrackedVisibility(value);
    },
    setListView() {
      this.applyViewMode(VIEW_MODE_LIST);
    },
    setGridView() {
      this.applyViewMode(VIEW_MODE_GRID);
    },
    setColumnsView() {
      this.applyViewMode(VIEW_MODE_COLUMNS);
    },
    setKanbanView() {
      if (this.viewMode !== VIEW_MODE_KANBAN) {
        this.previousViewMode = this.viewMode;
      }
      this.applyViewMode(VIEW_MODE_KANBAN);
    },
    restorePreviousView() {
      const target = this.previousViewMode && this.previousViewMode !== VIEW_MODE_KANBAN
        ? this.previousViewMode
        : VIEW_MODE_LIST;
      this.previousViewMode = null;
      switch (target) {
        case VIEW_MODE_COLUMNS: this.setColumnsView(); break;
        case VIEW_MODE_GRID: this.setGridView(); break;
        default: this.setListView(); break;
      }
    },
    async setDefaultViewMode(mode) {
      const viewMode = VALID_VIEW_MODES.has(mode) ? mode : VIEW_MODE_LIST;
      await SettingsService.SetDefaultViewMode(viewMode);
      this.defaultViewMode = viewMode;
      this.applyViewMode(viewMode);
    },
  },
});
