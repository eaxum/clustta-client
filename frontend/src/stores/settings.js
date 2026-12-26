import { defineStore } from "pinia";
import { SettingsService } from '@/services';
import { useProjectStore } from './projects';

const DEFAULT_INTERFACE_TEXT_SIZE = 13;
const MINIMUM_INTERFACE_TEXT_SIZE = 13;
const MAXIMUM_INTERFACE_TEXT_SIZE = 15;
const DEFAULT_INTERFACE_FONT = 'sora';
const DEFAULT_STARTUP_VIEW = 'dashboard';
const VALID_STARTUP_VIEWS = Object.freeze(['dashboard', 'recent_studio']);
const INTERFACE_FONTS = Object.freeze([
  'sora',
  'inter',
  'jetbrains-mono',
  'sour-gummy',
]);

const isValidInterfaceTextSize = (size) => (
  Number.isInteger(size)
  && size >= MINIMUM_INTERFACE_TEXT_SIZE
  && size <= MAXIMUM_INTERFACE_TEXT_SIZE
);

const isValidInterfaceFont = (font) => INTERFACE_FONTS.includes(font);

export const useSettingsStore = defineStore("settings", {
  state: () => ({
    bridgeEnabled: false,
    startupPreferencesLoaded: false,
    startupView: DEFAULT_STARTUP_VIEW,
    interfaceFont: DEFAULT_INTERFACE_FONT,
    interfaceTextSize: DEFAULT_INTERFACE_TEXT_SIZE,
    minimizeOnClose: true,
    motionPreference: 'system',
    overwriteDroppedFiles: true,
    openTextFilesInClustta: false,
    codeEditorPreferences: {
      tabSize: 4,
      insertSpaces: true,
      wordWrap: 'off',
      fontSize: 14,
    },
    pendingTab: null,
    pendingExtensionPackagePath: '',
    showTypeIcons: true,
    showFileTypeIcons: true,
    locationsStale: false,
    projectEnvironmentVariables: [],
    preLaunchHooks: [],
    selectedPreLaunchHook: null,
    systemBookmarksHealth: { projects_dir_stale: false, shared_projects_dir_stale: false },
    modalStates: {
      general: false,
      profile: false,
      billing: false,
      accountsecurity: false,
      appearance: false,
      behavior: false,
      experimental: false,
      helpabout: false,
      templates: false,
      collaborators: false,
      tags: false,
      workflows: false,
      roles: false,
      collectiontypes: false,
      assettypes: false,
      
      ignorelist: false,
      usertemplates: false,
      projecttemplates: false,
      directories: false,
      userintegrations: false,
      extensions: false,
      advanced: false,
      hooks: false,

      integrations: false,

      
      studio: false,
      studioprojects: false,
      studiocollaborators: false,
      authentication: false,
      studiomail: false,
      studiointegrations: false,
      auditlogs: false,
    },

    activeModal: null,
    activeModalName: "",
    selectedStage: null,
    modalMaskVisible: false,
    showAssetCheckboxes: false,
    expandAllSubassets: false,
    firstSelectedAssetId: "",
    lastSelectedAssetId: "",

    sidePaneActive: false,

    allAssets: [],
    allAssetsCollapsed: true,

    markedAssets: [],
    allAssetsMarked: true,

    templateContexts: [
      { id: "templates", nameKey: "settings.templates", name: "Templates", icon: "file" },
      { id: "assettypes", nameKey: "settings.assetTypes", name: "Asset types", icon: "brush" },
      { id: "collectiontypes", nameKey: "settings.collectionTypes", name: "Collection types", icon: "folder" },
      { id: "ignorelist", nameKey: "settings.ignoreList", name: "Ignore List", icon: "file-watch" },
    ],
  }),
  getters: {},
  actions: {
    async loadPreLaunchHooks(projectPath) {
      const settings = await SettingsService.GetPreLaunchHookSettings(projectPath);
      this.preLaunchHooks = settings?.hooks || [];
      this.projectEnvironmentVariables = settings?.environment_variables || [];
    },

    async savePreLaunchHooks(projectPath, hooks) {
      const settings = await SettingsService.SetPreLaunchHookSettings(projectPath, {
        version: 1,
        environment_variables: this.projectEnvironmentVariables,
        hooks,
      });
      this.preLaunchHooks = settings?.hooks || [];
      this.projectEnvironmentVariables = settings?.environment_variables || [];
      void useProjectStore().refreshUnsyncedState();
      return settings;
    },

    async saveProjectEnvironmentVariables(projectPath, environmentVariables) {
      const settings = await SettingsService.SetProjectEnvironmentVariables(projectPath, {
        version: 1,
        environment_variables: environmentVariables,
        hooks: [],
      });
      this.preLaunchHooks = settings?.hooks || [];
      this.projectEnvironmentVariables = settings?.environment_variables || [];
      void useProjectStore().refreshUnsyncedState();
      return settings;
    },

    // Refreshes the stale state of project locations (macOS security-scoped bookmarks).
    // Sets locationsStale to true when any configured location's bookmark needs re-selection.
    async refreshLocationsHealth() {
      try {
        const healthStatuses = await SettingsService.CheckAllLocationsHealth();
        const systemHealth = await SettingsService.CheckSystemBookmarksHealth();
        this.systemBookmarksHealth = systemHealth;
        const locationsStale = healthStatuses.some((h) => h.stale);
        const systemStale = systemHealth.projects_dir_stale || systemHealth.shared_projects_dir_stale;
        this.locationsStale = locationsStale || systemStale;
      } catch (error) {
        console.log(error);
      }
    },
    applyStartupPreferences(prefs) {
      if (!prefs) return;
      this.startupView = VALID_STARTUP_VIEWS.includes(prefs.startup_view)
        ? prefs.startup_view
        : DEFAULT_STARTUP_VIEW;
      this.interfaceFont = isValidInterfaceFont(prefs.interface_font)
        ? prefs.interface_font
        : DEFAULT_INTERFACE_FONT;
      this.interfaceTextSize = isValidInterfaceTextSize(prefs.interface_text_size)
        ? prefs.interface_text_size
        : DEFAULT_INTERFACE_TEXT_SIZE;
      this.motionPreference = prefs.motion_preference || 'system';
      if (typeof prefs.show_type_icons === 'boolean') this.showTypeIcons = prefs.show_type_icons;
      if (typeof prefs.show_file_type_icons === 'boolean') this.showFileTypeIcons = prefs.show_file_type_icons;
      if (typeof prefs.overwrite_dropped_files === 'boolean') this.overwriteDroppedFiles = prefs.overwrite_dropped_files;
      if (typeof prefs.open_text_files_in_clustta === 'boolean') this.openTextFilesInClustta = prefs.open_text_files_in_clustta;
      this.applyMotionPreference();
      this.applyInterfaceTextSize();
      this.applyInterfaceFont();
      this.startupPreferencesLoaded = true;
    },

    // Loads the bridge enabled state from user settings.
    async initializeBridge() {
      try {
        this.bridgeEnabled = await SettingsService.GetBridgeEnabled();
      } catch (error) {
        console.log(error);
      }
    },

    // Toggles the bridge on or off and persists the setting.
    async toggleBridge() {
      const newValue = !this.bridgeEnabled;
      await SettingsService.SetBridgeEnabled(newValue);
      this.bridgeEnabled = newValue;
    },

    // Loads the minimize on close state from user settings.
    async initializeMinimizeOnClose() {
      try {
        this.minimizeOnClose = await SettingsService.GetMinimizeOnClose();
      } catch (error) {
        console.log(error);
      }
    },

    // Toggles minimize on close and persists the setting.
    async toggleMinimizeOnClose() {
      const newValue = !this.minimizeOnClose;
      await SettingsService.SetMinimizeOnClose(newValue);
      this.minimizeOnClose = newValue;
    },

    async initializeMotionPreference() {
      try {
        this.motionPreference = await SettingsService.GetMotionPreference();
      } catch (error) {
        console.error(error);
        this.motionPreference = 'system';
      }
      this.applyMotionPreference();
    },

    async setMotionPreference(preference) {
      await SettingsService.SetMotionPreference(preference);
      this.motionPreference = preference;
      this.applyMotionPreference();
    },

    applyMotionPreference() {
      document.documentElement.dataset.motion = this.motionPreference;
    },

    async initializeInterfaceTextSize() {
      try {
        const size = await SettingsService.GetInterfaceTextSize();
        this.interfaceTextSize = isValidInterfaceTextSize(size) ? size : DEFAULT_INTERFACE_TEXT_SIZE;
      } catch (error) {
        console.error(error);
        this.interfaceTextSize = DEFAULT_INTERFACE_TEXT_SIZE;
      }
      this.applyInterfaceTextSize();
    },

    async setInterfaceTextSize(size) {
      const numericSize = Number(size);
      if (!isValidInterfaceTextSize(numericSize)) {
        throw new RangeError(`Interface text size must be between ${MINIMUM_INTERFACE_TEXT_SIZE}px and ${MAXIMUM_INTERFACE_TEXT_SIZE}px`);
      }
      await SettingsService.SetInterfaceTextSize(numericSize);
      this.interfaceTextSize = numericSize;
      this.applyInterfaceTextSize();
    },

    applyInterfaceTextSize() {
      document.documentElement.style.setProperty('--font-size-interface', `${this.interfaceTextSize}px`);
    },

    async initializeInterfaceFont() {
      try {
        const font = await SettingsService.GetInterfaceFont();
        this.interfaceFont = isValidInterfaceFont(font) ? font : DEFAULT_INTERFACE_FONT;
      } catch (error) {
        console.error(error);
        this.interfaceFont = DEFAULT_INTERFACE_FONT;
      }
      this.applyInterfaceFont();
    },

    async setInterfaceFont(font) {
      if (!isValidInterfaceFont(font)) {
        throw new RangeError(`Unsupported interface font: ${font}`);
      }
      await SettingsService.SetInterfaceFont(font);
      this.interfaceFont = font;
      this.applyInterfaceFont();
    },

    applyInterfaceFont() {
      document.documentElement.dataset.interfaceFont = this.interfaceFont;
    },

    // Loads the overwrite dropped files state from user settings.
    async initializeOverwriteDroppedFiles() {
      try {
        this.overwriteDroppedFiles = await SettingsService.GetOverwriteDroppedFiles();
      } catch (error) {
        console.log(error);
      }
    },

    // Toggles overwrite dropped files and persists the setting.
    async toggleOverwriteDroppedFiles() {
      const newValue = !this.overwriteDroppedFiles;
      await SettingsService.SetOverwriteDroppedFiles(newValue);
      this.overwriteDroppedFiles = newValue;
    },

    async initializeOpenTextFilesInClustta() {
      try {
        this.openTextFilesInClustta = await SettingsService.GetOpenTextFilesInClustta();
      } catch (error) {
        console.error(error);
        this.openTextFilesInClustta = false;
      }
    },

    async toggleOpenTextFilesInClustta() {
      const newValue = !this.openTextFilesInClustta;
      await SettingsService.SetOpenTextFilesInClustta(newValue);
      this.openTextFilesInClustta = newValue;
    },

    async initializeCodeEditorPreferences() {
      try {
        const preferences = await SettingsService.GetCodeEditorPreferences();
        this.codeEditorPreferences = {
          tabSize: preferences.tab_size,
          insertSpaces: preferences.insert_spaces,
          wordWrap: preferences.word_wrap,
          fontSize: preferences.font_size,
        };
      } catch (error) {
        console.error(error);
      }
    },

    async setCodeEditorPreferences(preferences) {
      const nextPreferences = { ...this.codeEditorPreferences, ...preferences };
      await SettingsService.SetCodeEditorPreferences({
        tab_size: nextPreferences.tabSize,
        insert_spaces: nextPreferences.insertSpaces,
        word_wrap: nextPreferences.wordWrap,
        font_size: nextPreferences.fontSize,
      });
      this.codeEditorPreferences = nextPreferences;
    },

    async initializeStartupView() {
      try {
        const view = await SettingsService.GetStartupView();
        this.startupView = VALID_STARTUP_VIEWS.includes(view) ? view : DEFAULT_STARTUP_VIEW;
      } catch (error) {
        console.warn('Failed to load startup view:', error);
        this.startupView = DEFAULT_STARTUP_VIEW;
      }
    },

    async setStartupView(view) {
      const nextView = VALID_STARTUP_VIEWS.includes(view) ? view : DEFAULT_STARTUP_VIEW;
      await SettingsService.SetStartupView(nextView);
      this.startupView = nextView;
    },

    // Loads the show type icons state from user settings.
    async initializeShowTypeIcons() {
      try {
        this.showTypeIcons = await SettingsService.GetShowTypeIcons();
      } catch (error) {
        console.log(error);
      }
    },

    // Toggles show type icons and persists the setting.
    async toggleShowTypeIcons() {
      const newValue = !this.showTypeIcons;
      await SettingsService.SetShowTypeIcons(newValue);
      this.showTypeIcons = newValue;
    },

    // Loads the show file type icons state from user settings.
    async initializeShowFileTypeIcons() {
      try {
        this.showFileTypeIcons = await SettingsService.GetShowFileTypeIcons();
      } catch (error) {
        console.log(error);
      }
    },

    // Toggles show file type icons and persists the setting.
    async toggleShowFileTypeIcons() {
      const newValue = !this.showFileTypeIcons;
      await SettingsService.SetShowFileTypeIcons(newValue);
      this.showFileTypeIcons = newValue;
    },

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
      }
      this.selectedStage = modalName;
      // console.log(modalName);
    },
    disableAllModals() {
      for (const modalName in this.modalStates) {
        this.modalStates[modalName] = false;
      }
      this.activeModal = null;
      this.modalMaskVisible = false;
    },
    isAnyModalActive() {
      return Object.values(this.modalStates).some((isVisible) => isVisible);
    },
    toggleAssetCheckboxVisibility() {
      this.showAssetCheckboxes = !this.showAssetCheckboxes;
    },

    toggleSubassets(id) {
      //check if active sequence's index is included and then add it if not
      if (this.allAssets.includes(id)) {
        this.allAssets = this.allAssets.filter((i) => i !== id);
      } else {
        this.allAssets.push(id);
      }

      //collapse/expand all sequences based on whether the allAssets is empty
      if (this.allAssets.length >= 0) {
        this.allAssetsCollapsed = false;
      }
      if (this.allAssets.length == 0) {
        this.allAssetsCollapsed = true;
      }
    },

    toggleSubassetVisibility(fullData) {
      //ifthere are open sequences collapse all
      if (this.allAssets.length != 0) {
        this.allAssetsCollapsed = !this.allAssetsCollapsed;
        this.allAssets = [];
      } else {
        //if there are none, expand all
        const idArray = fullData.map((asset) => asset.id);
        this.allAssetsCollapsed = !this.allAssetsCollapsed;
        this.allAssets = idArray;
      }
    },

    markAsset(id) {
      //check if active sequence's id is included and then add it if not
      if (this.markedAssets.includes(id)) {
        this.markedAssets = this.markedAssets.filter((i) => i !== id);
        console.log(this.markedAssets);
      } else {
        this.markedAssets.push(id);
        console.log(this.markedAssets);
      }

      //collapse/expand all sequences based on whether the markedAssets is empty

      if (this.markedAssets.length >= 2) {
        this.allAssetsMarked = false;
      } else {
        this.allAssetsMarked = true;
        console.log(this.allAssetsMarked);
      }
    },
  },
});
