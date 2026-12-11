import { defineStore } from 'pinia';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { IntegrationService, SettingsService, StatusService, StudioIntegrationService } from '@/services';

const INTEGRATION_CREDENTIAL_REQUIRED = 'INTEGRATION_CREDENTIAL_REQUIRED';
let initializationPromise = null;

export const useIntegrationStore = defineStore('integrations', {
  state: () => ({
    availableIntegrations: [],    // All registered integrations
    linkedIntegration: null,      // Current project's linked integration
    tokens: {},                   // Stored credentials keyed by integration ID.
    isInitialized: false,
    activeProjectUri: null,
    authenticationRequest: null,
    directoryMappingReturnTo: null,
    isLoading: false,
    isAuthenticating: false,
    syncPreview: null,            // Current sync preview data
    isSyncing: false,
    lastSyncAt: null,
    // Type mapping state
    typeMappings: null,           // Current sync options with type mappings
    missingTypes: [],             // Types that need to be created
    externalCollectionTypes: [],      // Collection types from external system
    externalAssetTypes: [],        // Asset types from external system
    localCollectionTypes: [],         // Clustta collection types
    localAssetTypes: [],           // Clustta asset types
    // Status mapping state
    externalStatuses: [],          // Task statuses from external system
    localStatuses: [],             // Clustta statuses

    // Studio-scoped integration config (server-managed, e.g. Kitsu listener)
    studioConfig: {},              // { kitsu: { ...view } }
    studioConfigError: {},         // { kitsu: 'message' } inline save/test error per integration
    isSavingStudioConfig: false,
    isTestingStudioConfig: false,
    activeStudioIntegrationId: null, // Integration currently being edited in the studio config modal
  }),

  getters: {
    // Get API URL for a specific integration
    getApiUrl: (state) => (integrationId) => {
      return state.tokens[integrationId]?.apiUrl || null;
    },

    // Check if authenticated with a specific integration
    isAuthenticated: (state) => (integrationId) => {
      return !!state.tokens[integrationId]?.token;
    },

    // Get the linked integration type
    linkedIntegrationId: (state) => {
      return state.linkedIntegration?.integration_id || null;
    },

    // Get integration info by ID
    getIntegration: (state) => (integrationId) => {
      return state.availableIntegrations.find(i => i.id === integrationId) || null;
    },

    // Collections to be synced (from preview)
    collectionsToSync: (state) => {
      if (!state.syncPreview) return [];
      return state.syncPreview.collections || [];
    },

    // Assets to be synced (from preview)
    assetsToSync: (state) => {
      if (!state.syncPreview) return [];
      return state.syncPreview.assets || [];
    },

    // Legacy getter for backward compatibility - builds tree from preview_items
    syncPreviewTree: (state) => {
      if (!state.syncPreview?.preview_items) return [];

      const items = [];
      const groupedAssets = new Map();
      const operationPriority = { relink: 5, update: 4, create: 3, link: 2, skip: 1, virtual: 0 };
      const attentionPriority = { ambiguous: 7, missing: 6, ...operationPriority };
      const getAttentionAction = (item) => {
        if (item.mapping_status === 'missing' || item.mapping_status === 'ambiguous') {
          return item.mapping_status;
        }
        return item.action;
      };
      const sortAlphabetically = (values) => [...values].sort((left, right) => {
        return String(left.name || '').localeCompare(String(right.name || ''), undefined, {
          numeric: true,
          sensitivity: 'base',
        });
      });

      for (const item of state.syncPreview.preview_items) {
        if (item.item_type !== 'asset') {
          items.push(item);
          continue;
        }

        const key = [
          item.parent_path || '/',
          item.name || '',
          item.template_extension || '',
        ].join('|');
        const existing = groupedAssets.get(key);
        const taskType = item.external_type || item.type_name || '';
        if (existing) {
          if (taskType && !existing.task_types.includes(taskType)) {
            existing.task_types.push(taskType);
          }
          existing.external_ids.push(item.external_id);
          existing.external_types.push(item.external_type);
          if (item.action !== 'skip' && item.external_id) {
            existing.selectable_ids.push(item.external_id);
          }
          existing.selected = existing.selected || item.selected;
          if ((operationPriority[item.action] || 0) > (operationPriority[existing.action] || 0)) {
            existing.action = item.action;
          }
          if ((attentionPriority[getAttentionAction(item)] || 0) > (attentionPriority[getAttentionAction(existing)] || 0)) {
            existing.mapping_status = item.mapping_status;
          }
          continue;
        }

        const grouped = {
          ...item,
          id: `asset-group-${key}`,
          task_types: taskType ? [taskType] : [],
          external_ids: item.external_id ? [item.external_id] : [],
          external_types: item.external_type ? [item.external_type] : [],
          selectable_ids: item.action !== 'skip' && item.external_id ? [item.external_id] : [],
        };
        groupedAssets.set(key, grouped);
        items.push(grouped);
      }

      // Group items by parent_path
      const childrenMap = new Map();
      for (const item of items) {
        const parent = item.parent_path || '/';
        if (!childrenMap.has(parent)) {
          childrenMap.set(parent, []);
        }
        childrenMap.get(parent).push(item);
      }

      // Recursively build tree structure
      const buildNode = (item) => {
        const children = sortAlphabetically(childrenMap.get(item.collection_path) || []);
        const childNodes = children.map(buildNode);
        const itemType = item.item_type === 'asset' ? 'asset' : 'collection';
        const selectableIds = item.selectable_ids
          || (item.action !== 'skip' && item.external_id ? [item.external_id] : []);
        let attentionAction = getAttentionAction(item);
        for (const child of childNodes) {
          if ((attentionPriority[child.attention_action] || 0) > (attentionPriority[attentionAction] || 0)) {
            attentionAction = child.attention_action;
          }
        }
        return {
          id: item.id,
          type: itemType,
          name: item.name,
          collection_type_name: item.type_name,
          collection_type_icon: item.type_icon || 'folder',
          asset_type_name: item.type_name,
          asset_type_icon: item.type_icon || 'generic',
          external_id: item.external_id,
          external_ids: item.external_ids || (item.external_id ? [item.external_id] : []),
          external_type: item.external_type,
          external_types: item.external_types || (item.external_type ? [item.external_type] : []),
          task_types: item.task_types || [],
          external_type_id: item.external_type_id,
          collection_path: item.collection_path,
          parent_path: item.parent_path,
          action: item.action,
          attention_action: attentionAction,
          mapping_status: item.mapping_status,
          selected: item.selected,
          selection_keys: selectableIds.map(id => `${itemType}:${id}`),
          is_virtual: item.is_virtual,
          has_children: item.has_children,
          template_id: item.template_id,
          template_extension: item.template_extension,
          children: childNodes,
        };
      };

      // Start from root items
      const rootItems = sortAlphabetically(childrenMap.get('/') || []);
      return rootItems.map(buildNode);
    },
  },

  actions: {
    // Load available integrations from backend
    async loadAvailableIntegrations() {
      try {
        const integrations = await IntegrationService.GetAvailableIntegrations();
        this.availableIntegrations = integrations || [];
      } catch (error) {
        console.error('Failed to load integrations:', error);
        this.availableIntegrations = [];
      }
    },

    // Load linked integration for current project
    async loadLinkedIntegration() {
      const projectStore = useProjectStore();
      const projectUri = projectStore.activeProject?.uri || null;
      this.activeProjectUri = projectUri;
      this.syncPreview = null;

      if (!projectUri) {
        this.linkedIntegration = null;
        return;
      }

      try {
        const integration = await IntegrationService.GetLinkedIntegration(projectUri);
        if (projectStore.activeProject?.uri !== projectUri) return;
        this.linkedIntegration = integration;
      } catch (error) {
        if (projectStore.activeProject?.uri !== projectUri) return;
        // No integration linked - this is expected for most projects
        this.linkedIntegration = null;
      }
    },

    // Authenticate with an integration
    async authenticate(integrationId, credentials) {
      const notificationStore = useNotificationStore();
      this.isAuthenticating = true;

      try {
        const result = await IntegrationService.Authenticate(integrationId, credentials);

        if (result.success) {
          // Store token locally
          this.tokens[integrationId] = {
            token: result.access_token,
            refreshToken: result.refresh_token,
            expiresAt: result.expires_at,
            apiUrl: credentials.api_url || '',
            userId: result.user_id,
            userName: result.user_name,
            userEmail: result.user_email,
          };
          await this.saveTokens();
          return { success: true, user: result };
        } else {
          notificationStore.addNotification(result.error || 'Authentication failed', '', 'error');
          return { success: false, error: result.error };
        }
      } catch (error) {
        notificationStore.addNotification(error.message || 'Authentication failed', '', 'error');
        return { success: false, error: error.message };
      } finally {
        this.isAuthenticating = false;
      }
    },

    // Disconnect from an integration (remove stored token)
    async disconnect(integrationId) {
      delete this.tokens[integrationId];
      await SettingsService.DeleteIntegrationCredential(integrationId);
    },

    requestAuthentication(integrationId, returnTo = null) {
      this.authenticationRequest = { integrationId, returnTo };
    },

    clearAuthenticationRequest() {
      this.authenticationRequest = null;
    },

    requestDirectoryMapping(returnTo = null) {
      this.directoryMappingReturnTo = returnTo;
    },

    consumeDirectoryMappingReturnTo() {
      const returnTo = this.directoryMappingReturnTo;
      this.directoryMappingReturnTo = null;
      return returnTo;
    },

    // Get external projects for an integration
    async getExternalProjects(integrationId) {
      const tokenData = this.tokens[integrationId];
      if (!tokenData?.token) {
        throw new Error('Not authenticated with ' + integrationId);
      }

      try {
        return await IntegrationService.GetExternalProjects(
          integrationId,
          tokenData.token,
          tokenData.apiUrl
        );
      } catch (error) {
        console.error('Failed to get external projects:', error);
        throw error;
      }
    },

    // Link current project to an external project
    async linkProject(integrationId, externalProjectId, externalProjectName, syncOptions = {}) {
      const projectStore = useProjectStore();
      const notificationStore = useNotificationStore();
      const tokenData = this.tokens[integrationId];

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }
      if (!tokenData?.token) {
        throw new Error('Not authenticated with ' + integrationId);
      }

      try {
        const result = await IntegrationService.LinkProject(
          String(projectStore.activeProject.uri),
          String(integrationId),
          String(externalProjectId || ''),
          String(externalProjectName || ''),
          String(tokenData.apiUrl || ''),
          JSON.stringify(syncOptions),
          String(tokenData.userId || '')
        );
        this.linkedIntegration = result;
        notificationStore.addNotification('Project linked to ' + externalProjectName, '', 'success');
        return result;
      } catch (error) {
        notificationStore.addNotification(error.message || 'Failed to link project', '', 'error');
        throw error;
      }
    },

    // Unlink current project from external integration
    async unlinkProject() {
      const projectStore = useProjectStore();
      const notificationStore = useNotificationStore();

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }

      try {
        await IntegrationService.UnlinkProject(projectStore.activeProject.uri);
        this.linkedIntegration = null;
        this.syncPreview = null;
        notificationStore.addNotification('Integration unlinked', '', 'success');
      } catch (error) {
        notificationStore.addNotification(error.message || 'Failed to unlink project', '', 'error');
        throw error;
      }
    },

    // Get sync preview
    async getSyncPreview() {
      const projectStore = useProjectStore();
      const tokenData = this.tokens[this.linkedIntegration?.integration_id];

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }
      if (!this.linkedIntegration) {
        throw new Error('No integration linked to this project');
      }
      if (!tokenData?.token) {
        const error = new Error(`Connect ${this.linkedIntegration.integration_id} to continue`);
        error.code = INTEGRATION_CREDENTIAL_REQUIRED;
        throw error;
      }

      this.isLoading = true;
      try {
        const preview = await IntegrationService.GetSyncPreview(
          projectStore.activeProject.uri,
          tokenData.token
        );
        this.syncPreview = preview;
        return preview;
      } finally {
        this.isLoading = false;
      }
    },

    // Execute sync - creates all items from sync preview
    async executeSync(selectedKeys = null) {
      const projectStore = useProjectStore();
      const notificationStore = useNotificationStore();

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }

      this.isSyncing = true;
      try {
        const selectedCollections = this.collectionsToSync.filter(collection => {
          if (collection.action === 'skip') return false;
          return !selectedKeys || selectedKeys.has(`collection:${collection.external_id}`);
        });
        const selectedAssets = this.assetsToSync.filter(asset => {
          if (asset.action === 'skip') return false;
          return !selectedKeys || selectedKeys.has(`asset:${asset.external_id}`);
        });
        await IntegrationService.ExecuteSync(
          projectStore.activeProject.uri,
          JSON.stringify(selectedCollections),
          JSON.stringify(selectedAssets)
        );
        this.lastSyncAt = new Date().toISOString();
        const integrationName = this.availableIntegrations.find(integration => {
          return integration.id === this.linkedIntegration?.integration_id;
        })?.name || 'Integration';
        notificationStore.addNotification(`${integrationName} import completed`, '', 'success');
      } catch (error) {
        notificationStore.addNotification(error.message || 'Sync failed', '', 'error');
        throw error;
      } finally {
        this.isSyncing = false;
      }
    },

    // Save tokens to user settings 
    async saveTokens() {
      try {
        for (const [integrationId, tokenData] of Object.entries(this.tokens)) {
          await SettingsService.SaveIntegrationCredential({
            integration_id: integrationId,
            user_id: tokenData.userId || '',
            user_name: tokenData.userName || '',
            user_email: tokenData.userEmail || '',
            access_token: tokenData.token || '',
            refresh_token: tokenData.refreshToken || '',
            expires_at: tokenData.expiresAt || 0,
            api_url: tokenData.apiUrl || '',
            created_at: tokenData.createdAt || new Date().toISOString(),
            updated_at: new Date().toISOString(),
          });
        }
      } catch (error) {
        console.error('Failed to save integration tokens:', error);
      }
    },

    // Load tokens from user settings 
    async loadTokens() {
      try {
        // Load for each known integration
        for (const integration of this.availableIntegrations) {
          try {
            const cred = await SettingsService.GetIntegrationCredential(integration.id);
            if (cred && cred.access_token) {
              this.tokens[integration.id] = {
                token: cred.access_token,
                refreshToken: cred.refresh_token,
                apiUrl: cred.api_url,
                userId: cred.user_id,
                userName: cred.user_name,
                userEmail: cred.user_email,
                expiresAt: cred.expires_at,
                createdAt: cred.created_at,
              };
            }
          } catch (e) {
            // No credentials for this integration - expected
          }
        }
      } catch (error) {
        console.error('Failed to load integration tokens:', error);
        this.tokens = {};
      }
    },

    // Initialize store and load credentials
    async initialize() {
      if (this.isInitialized) return;
      if (initializationPromise) return initializationPromise;

      initializationPromise = (async () => {
        await this.loadAvailableIntegrations();
        await this.loadTokens();
        this.isInitialized = true;
      })();

      try {
        await initializationPromise;
      } finally {
        initializationPromise = null;
      }
    },

    async initializeForActiveProject() {
      const projectStore = useProjectStore();
      const projectUri = projectStore.activeProject?.uri || null;
      if (!projectUri || !projectStore.activeProjectCanQuery) {
        this.activeProjectUri = null;
        this.linkedIntegration = null;
        this.syncPreview = null;
        return;
      }
      if (this.activeProjectUri !== projectUri) {
        this.linkedIntegration = null;
        this.syncPreview = null;
      }
      await this.initialize();
      await this.loadLinkedIntegration();
    },

    // Load type mappings from backend
    async loadTypeMappings() {
      const projectStore = useProjectStore();
      if (!projectStore.activeProject?.uri) {
        this.typeMappings = null;
        return;
      }

      try {
        const mappings = await IntegrationService.GetTypeMappings(projectStore.activeProject.uri);
        this.typeMappings = mappings;
        return mappings;
      } catch (error) {
        console.error('Failed to load type mappings:', error);
        this.typeMappings = null;
      }
    },

    // Save type mappings to backend
    async saveTypeMappings(syncOptions) {
      const projectStore = useProjectStore();
      const notificationStore = useNotificationStore();

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }

      try {
        await IntegrationService.SaveTypeMappings(projectStore.activeProject.uri, syncOptions);
        this.typeMappings = syncOptions;
        notificationStore.addNotification('Type mappings saved', '', 'success');
      } catch (error) {
        notificationStore.addNotification(error.message || 'Failed to save type mappings', '', 'error');
        throw error;
      }
    },

    // Save directory structure to backend (merges with existing sync options)
    async saveDirectoryStructure(directoryStructure) {
      const projectStore = useProjectStore();

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }

      // Merge with existing type mappings
      const syncOptions = {
        ...this.typeMappings,
        directory_structure: directoryStructure,
      };

      try {
        await IntegrationService.SaveTypeMappings(projectStore.activeProject.uri, syncOptions);
        this.typeMappings = syncOptions;
      } catch (error) {
        throw error;
      }
    },

    // Save asset type templates to backend (merges with existing sync options)
    async saveAssetTypeTemplates(assetTypeTemplates) {
      const projectStore = useProjectStore();

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }

      // Merge with existing type mappings
      const syncOptions = {
        ...this.typeMappings,
        asset_type_templates: assetTypeTemplates,
      };

      try {
        await IntegrationService.SaveTypeMappings(projectStore.activeProject.uri, syncOptions);
        this.typeMappings = syncOptions;
      } catch (error) {
        throw error;
      }
    },

    // Fetch external types from integration
    async getExternalTypes() {
      const projectStore = useProjectStore();
      const tokenData = this.tokens[this.linkedIntegration?.integration_id];

      if (!projectStore.activeProject?.uri || !tokenData?.token) {
        throw new Error('Not ready to fetch types');
      }

      try {
        const result = await IntegrationService.GetExternalTypes(
          projectStore.activeProject.uri,
          tokenData.token
        );
        // Result is [collectionTypes, assetTypes]
        this.externalCollectionTypes = result[0] || [];
        this.externalAssetTypes = result[1] || [];
        return { collectionTypes: this.externalCollectionTypes, assetTypes: this.externalAssetTypes };
      } catch (error) {
        console.error('Failed to get external types:', error);
        throw error;
      }
    },

    // Get missing types that need to be created
    async getMissingTypes() {
      const projectStore = useProjectStore();
      const tokenData = this.tokens[this.linkedIntegration?.integration_id];

      if (!projectStore.activeProject?.uri || !tokenData?.token) {
        throw new Error('Not ready to check types');
      }

      this.isLoading = true;
      try {
        const missing = await IntegrationService.GetMissingTypes(
          projectStore.activeProject.uri,
          tokenData.token
        );
        this.missingTypes = missing || [];
        return this.missingTypes;
      } catch (error) {
        console.error('Failed to get missing types:', error);
        throw error;
      } finally {
        this.isLoading = false;
      }
    },

    // Create missing types in Clustta
    async createMissingTypes(typesToCreate) {
      const projectStore = useProjectStore();
      const notificationStore = useNotificationStore();

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }

      this.isLoading = true;
      try {
        await IntegrationService.CreateMissingTypes(projectStore.activeProject.uri, typesToCreate);
        // Reload type mappings after creation
        await this.loadTypeMappings();
        // Reload local types
        await this.getLocalTypes();
        this.missingTypes = [];
        notificationStore.addNotification(`Created ${typesToCreate.length} type(s)`, '', 'success');
      } catch (error) {
        notificationStore.addNotification(error.message || 'Failed to create types', '', 'error');
        throw error;
      } finally {
        this.isLoading = false;
      }
    },

    // Load local Clustta types
    async getLocalTypes() {
      const projectStore = useProjectStore();

      if (!projectStore.activeProject?.uri) {
        this.localCollectionTypes = [];
        this.localAssetTypes = [];
        return;
      }

      try {
        const result = await IntegrationService.GetLocalTypes(projectStore.activeProject.uri);
        // Result is [collectionTypes, assetTypes]
        this.localCollectionTypes = result[0] || [];
        this.localAssetTypes = result[1] || [];
        return { collectionTypes: this.localCollectionTypes, assetTypes: this.localAssetTypes };
      } catch (error) {
        console.error('Failed to get local types:', error);
        this.localCollectionTypes = [];
        this.localAssetTypes = [];
      }
    },

    // Fetch external statuses from integration
    async getExternalStatuses() {
      const projectStore = useProjectStore();
      const tokenData = this.tokens[this.linkedIntegration?.integration_id];

      if (!projectStore.activeProject?.uri || !tokenData?.token) {
        throw new Error('Not ready to fetch statuses');
      }

      try {
        const statuses = await IntegrationService.GetExternalStatuses(
          projectStore.activeProject.uri,
          tokenData.token
        );
        this.externalStatuses = statuses || [];
        return this.externalStatuses;
      } catch (error) {
        console.error('Failed to get external statuses:', error);
        throw error;
      }
    },

    // Load local Clustta statuses
    async getLocalStatuses() {
      const projectStore = useProjectStore();

      if (!projectStore.activeProject?.uri) {
        this.localStatuses = [];
        return;
      }

      try {
        const statuses = await StatusService.GetStatuses(projectStore.activeProject.uri);
        this.localStatuses = statuses || [];
        return this.localStatuses;
      } catch (error) {
        console.error('Failed to get local statuses:', error);
        this.localStatuses = [];
      }
    },

    // Save status mappings (Clustta status ID → external status ID)
    async saveStatusMappings(statusMappings) {
      const projectStore = useProjectStore();
      const notificationStore = useNotificationStore();

      if (!projectStore.activeProject?.uri) {
        throw new Error('No active project');
      }

      try {
        await IntegrationService.SaveStatusMappings(projectStore.activeProject.uri, statusMappings);
        if (this.typeMappings) {
          this.typeMappings.status_mappings = statusMappings;
        }
        notificationStore.addNotification('Status mappings saved', '', 'success');
      } catch (error) {
        notificationStore.addNotification(error.message || 'Failed to save status mappings', '', 'error');
        throw error;
      }
    },

    // Reset store state (called when project changes)
    // Note: tokens are NOT reset because they are user-level, not project-level
    reset() {
      initializationPromise = null;
      this.isInitialized = false;
      this.activeProjectUri = null;
      this.authenticationRequest = null;
      this.linkedIntegration = null;
      this.syncPreview = null;
      this.isSyncing = false;
      this.typeMappings = null;
      this.missingTypes = [];
      this.externalCollectionTypes = [];
      this.externalAssetTypes = [];
      this.localCollectionTypes = [];
      this.localAssetTypes = [];
      this.externalStatuses = [];
      this.localStatuses = [];
    },

    // Track which integration the studio config modal is editing.
    setActiveStudioIntegration(integrationId) {
      this.activeStudioIntegrationId = integrationId;
    },

    // Clear the inline error for a studio integration (e.g. when the user edits a field).
    clearStudioIntegrationError(integrationId) {
      if (this.studioConfigError[integrationId]) {
        const next = { ...this.studioConfigError };
        delete next[integrationId];
        this.studioConfigError = next;
      }
    },

    // Load the studio-scoped configuration for an integration (e.g. Kitsu service account).
    async loadStudioIntegrationConfig(studioId, integrationId) {
      const notificationStore = useNotificationStore();
      try {
        const view = await StudioIntegrationService.GetStudioIntegration(studioId, integrationId);
        this.studioConfig = { ...this.studioConfig, [integrationId]: view };
        this.clearStudioIntegrationError(integrationId);
        return view;
      } catch (error) {
        notificationStore.addNotification('Failed to load integration config', error.message || String(error), 'error');
        return null;
      }
    },

    // Save (create or update) the studio-scoped integration config.
    // Returns the refreshed view or null on failure.
    async saveStudioIntegrationConfig(studioId, integrationId, payload) {
      const notificationStore = useNotificationStore();
      this.isSavingStudioConfig = true;
      this.clearStudioIntegrationError(integrationId);
      try {
        const view = await StudioIntegrationService.SaveStudioIntegration(studioId, integrationId, payload);
        this.studioConfig = { ...this.studioConfig, [integrationId]: view };
        notificationStore.addNotification('Integration saved', '', 'success');
        if (view?.warning) {
          notificationStore.addNotification('Integration warning', view.warning, 'warning');
        }
        return view;
      } catch (error) {
        const message = error?.message || String(error);
        this.studioConfigError = { ...this.studioConfigError, [integrationId]: message };
        return null;
      } finally {
        this.isSavingStudioConfig = false;
      }
    },

    // Run a live credential check without persisting.
    async testStudioIntegrationConfig(studioId, integrationId, payload) {
      const notificationStore = useNotificationStore();
      this.isTestingStudioConfig = true;
      try {
        const warning = await StudioIntegrationService.TestStudioIntegration(studioId, integrationId, payload || {});
        notificationStore.addNotification('Connection successful', '', 'success');
        if (warning) {
          notificationStore.addNotification('Integration warning', warning, 'warning');
        }
        return true;
      } catch (error) {
        notificationStore.addNotification('Connection failed', error.message || String(error), 'error');
        return false;
      } finally {
        this.isTestingStudioConfig = false;
      }
    },

    // Delete the studio-scoped integration config and stop the listener.
    async deleteStudioIntegrationConfig(studioId, integrationId) {
      const notificationStore = useNotificationStore();
      try {
        await StudioIntegrationService.DeleteStudioIntegration(studioId, integrationId);
        const next = { ...this.studioConfig };
        delete next[integrationId];
        this.studioConfig = next;
        notificationStore.addNotification('Integration removed', '', 'success');
        return true;
      } catch (error) {
        notificationStore.addNotification('Failed to remove integration', error.message || String(error), 'error');
        return false;
      }
    },

    // Toggle the enabled flag of an already-configured studio integration.
    // Calls a dedicated server endpoint that doesn't require re-supplying credentials.
    async setStudioIntegrationEnabled(studioId, integrationId, enabled) {
      const notificationStore = useNotificationStore();
      const previous = this.studioConfig[integrationId];
      if (previous) {
        this.studioConfig = { ...this.studioConfig, [integrationId]: { ...previous, enabled } };
      }
      try {
        const view = await StudioIntegrationService.SetStudioIntegrationEnabled(studioId, integrationId, enabled);
        this.studioConfig = { ...this.studioConfig, [integrationId]: view };
        return view;
      } catch (error) {
        if (previous) {
          this.studioConfig = { ...this.studioConfig, [integrationId]: previous };
        }
        notificationStore.addNotification('Failed to update integration', error.message || String(error), 'error');
        return null;
      }
    },
  },
});
