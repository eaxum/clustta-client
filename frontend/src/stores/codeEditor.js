import { defineStore } from 'pinia';
import { nextTick } from 'vue';
import { AssetService, CollectionService, FSService, SettingsService } from '@/services';
import emitter from '@/lib/mitt';
import { useStageStore } from '@/stores/stages';
import { canActOnAsset } from '@/lib/permissions';
import { useAssetStore } from '@/stores/assets';
import { useBrowserTreeStore } from '@/stores/browserTree';
import { useCollectionStore } from '@/stores/collections';
import { useCommonStore } from '@/stores/common';
import { usePaneStore } from '@/stores/panes';
import { useProjectStore } from '@/stores/projects';
import { useUserStore } from '@/stores/users';

const normalizedPath = (path) => path?.replace(/\\/g, '/').toLowerCase();
const pathsMatch = (left, right) => normalizedPath(left) === normalizedPath(right);
const SESSION_SAVE_DELAY = 250;
const sessionSaveTimers = new Map();

export const useCodeEditorStore = defineStore('codeEditor', {
  state: () => ({
    documents: [],
    activePath: '',
    searchQuery: '',
    searchResults: [],
    searchLoading: false,
    explorerVisible: true,
    findVisible: false,
    findQuery: '',
    findMatchCount: 0,
    findMatchIndex: 0,
    findFocusRequest: 0,
    loading: false,
    projectId: '',
    projectSessions: {},
    projectSwitchId: 0,
  }),
  getters: {
    activeDocument(state) {
      return state.documents.find((document) => document.path === state.activePath) || null;
    },
  },
  actions: {
    createOpenDocument(document, asset = null, preview = false) {
      const trackedReadOnly = asset?.type !== 'untracked_asset' && asset && !canActOnAsset('update_asset', asset);
      const untrackedReadOnly = asset?.type === 'untracked_asset' && !useUserStore().canDo('update_asset');
      if (trackedReadOnly || untrackedReadOnly) {
        document.classification.editable = false;
        document.classification.read_only = true;
        document.classification.reason = 'permission_denied';
      }
      return {
        ...document,
        asset,
        dirty: false,
        preview,
        savedContent: document.content,
        externalChanged: false,
        saveError: '',
        viewState: null,
      };
    },

    getSessionSnapshot() {
      const documents = this.documents
        .filter((document) => !document.preview)
        .map((document) => ({ path: document.path }));
      const activeDocumentIsSaved = documents.some(({ path }) => pathsMatch(path, this.activePath));
      return {
        documents,
        active_path: activeDocumentIsSaved ? this.activePath : '',
      };
    },

    persistSession(projectId = this.projectId) {
      if (!projectId) return;
      const snapshot = this.getSessionSnapshot();
      window.clearTimeout(sessionSaveTimers.get(projectId));
      sessionSaveTimers.set(projectId, window.setTimeout(() => {
        sessionSaveTimers.delete(projectId);
        SettingsService.SetCodeEditorSession(projectId, snapshot)
          .catch((error) => console.error(error));
      }, SESSION_SAVE_DELAY));
    },

    async switchProject(project) {
      const nextProjectId = project?.id || '';
      if (nextProjectId === this.projectId) return;
      const switchId = ++this.projectSwitchId;

      if (this.projectId) {
        this.projectSessions[this.projectId] = {
          documents: this.documents,
          activePath: this.activePath,
        };
        this.persistSession(this.projectId);
      }

      this.projectId = nextProjectId;
      this.documents = [];
      this.activePath = '';
      this.searchResults = [];
      this.searchQuery = '';
      this.loading = false;
      if (!nextProjectId) return;

      const inMemorySession = this.projectSessions[nextProjectId];
      if (inMemorySession) {
        this.documents = inMemorySession.documents;
        this.activePath = inMemorySession.activePath;
        return;
      }

      this.loading = true;
      try {
        const savedSession = await SettingsService.GetCodeEditorSession(nextProjectId);
        if (switchId !== this.projectSwitchId) return;
        const savedDocuments = Array.isArray(savedSession?.documents) ? savedSession.documents : [];
        const restoredDocuments = [];
        for (const savedDocument of savedDocuments) {
          try {
            const document = await FSService.ReadCodeFile(savedDocument.path);
            if (switchId !== this.projectSwitchId) return;
            restoredDocuments.push(this.createOpenDocument(document));
          } catch (error) {
            console.error(error);
          }
        }
        this.documents = restoredDocuments;
        const activeDocument = restoredDocuments.find((document) => pathsMatch(document.path, savedSession?.active_path));
        this.activePath = activeDocument?.path || restoredDocuments[0]?.path || '';
      } catch (error) {
        console.error(error);
      } finally {
        if (switchId === this.projectSwitchId) this.loading = false;
      }
    },

    async openDocument(path, asset = null, preview = true) {
      if (this.loading) {
        this.projectSwitchId += 1;
        this.loading = false;
      }
      const existing = this.documents.find((document) => pathsMatch(document.path, path));
      if (existing) {
        if (asset) existing.asset = asset;
        if (!preview) existing.preview = false;
        this.activateDocument(path);
        return existing;
      }

      const stage = useStageStore();
      stage.setStageVisibility('codeEditor', true);
      stage.operationActive = true;
      this.loading = true;
      try {
        const document = await FSService.ReadCodeFile(path);
        const resolvedAsset = asset || await this.loadDocumentAsset(document);
        if (preview) {
          this.documents = this.documents.filter((openDocument) => !openDocument.preview || openDocument.dirty);
        }
        const openDocument = this.createOpenDocument(document, resolvedAsset, preview);
        this.documents.push(openDocument);
        this.activateDocument(openDocument.path);
        if (!preview) this.persistSession();
        return openDocument;
      } finally {
        this.loading = false;
        stage.operationActive = false;
      }
    },

    activateDocument(path) {
      const document = this.documents.find((item) => pathsMatch(item.path, path));
      if (!document) return;
      this.activePath = document.path;
      useStageStore().setStageVisibility('codeEditor', true);
      this.syncDocumentContext(document);
      if (!document.asset) this.loadAndSyncDocumentContext(document);
      this.persistSession();
    },

    pinDocument(path = this.activePath) {
      const document = this.documents.find((item) => pathsMatch(item.path, path));
      if (document) {
        document.preview = false;
        this.persistSession();
      }
    },

    updateContent(content) {
      const document = this.activeDocument;
      if (!document?.classification.editable) return;
      document.content = content;
      document.dirty = content !== document.savedContent;
      if (document.dirty) {
        document.preview = false;
        this.persistSession();
      }
    },

    async refreshAssetState(document) {
      const asset = document?.asset;
      if (!asset?.id || asset.type === 'untracked_asset') return;
      try {
        asset.file_status = await AssetService.GetAssetState(
          useProjectStore().activeProject.uri,
          asset.id,
        );
      } catch (error) {
        console.error(error);
      }
    },

    async saveDocument(path = this.activePath) {
      const document = this.documents.find((item) => pathsMatch(item.path, path));
      if (!document || !document.dirty) return document;
      try {
        const saved = await FSService.WriteCodeFile(
          document.path,
          document.content,
          document.content_identity,
        );
        Object.assign(document, saved, {
          dirty: false,
          preview: false,
          savedContent: saved.content,
          externalChanged: false,
          saveError: '',
        });
        await this.refreshAssetState(document);
        return document;
      } catch (error) {
        document.saveError = error.message || String(error);
        throw error;
      }
    },

    async handleExternalChange(path) {
      const document = this.documents.find((item) => pathsMatch(item.path, path));
      if (!document) return;
      let changed;
      try {
        changed = await FSService.ReadCodeFile(path);
      } catch (error) {
        document.externalChanged = true;
        document.saveError = error.message || String(error);
        return;
      }
      if (changed.content_identity === document.content_identity) return;
      if (document.dirty) {
        document.externalChanged = true;
        document.externalIdentity = changed.content_identity;
        return;
      }
      Object.assign(document, changed, {
        dirty: false,
        externalChanged: false,
        saveError: '',
        externalIdentity: '',
        savedContent: changed.content,
      });
      await this.refreshAssetState(document);
    },

    async reloadDocument(path = this.activePath) {
      const index = this.documents.findIndex((item) => pathsMatch(item.path, path));
      if (index < 0) return;
      const changed = await FSService.ReadCodeFile(path);
      this.documents[index] = {
        ...this.documents[index],
        ...changed,
        dirty: false,
        externalChanged: false,
        saveError: '',
        externalIdentity: '',
        savedContent: changed.content,
      };
    },

    async revertDocument(path = this.activePath) {
      await this.reloadDocument(path);
    },

    keepLocalVersion(path = this.activePath) {
      const document = this.documents.find((item) => pathsMatch(item.path, path));
      if (!document) return;
      document.content_identity = document.externalIdentity || document.content_identity;
      document.externalIdentity = '';
      document.externalChanged = false;
      document.saveError = '';
    },

    async saveAll() {
      for (const document of this.documents.filter((item) => item.dirty)) {
        await this.saveDocument(document.path);
      }
    },

    closeDocument(path) {
      const index = this.documents.findIndex((document) => pathsMatch(document.path, path));
      if (index < 0 || this.documents[index].dirty) return false;
      this.documents.splice(index, 1);
      if (pathsMatch(this.activePath, path)) {
        const nextDocument = this.documents[Math.min(index, this.documents.length - 1)];
        this.activePath = nextDocument?.path || '';
        if (!nextDocument) useStageStore().setStageVisibility('browser', true);
      }
      this.persistSession();
      return true;
    },

    resolveDocumentAsset(document) {
      if (document?.asset) return document.asset;
      const candidates = [
        ...useAssetStore().assets,
        ...useProjectStore().untrackedFiles,
        ...Object.values(useBrowserTreeStore().itemsByKey),
      ];
      return candidates.find((item) => pathsMatch(item.file_path || item.path, document?.path)) || null;
    },

    async loadDocumentAsset(document) {
      const cachedAsset = this.resolveDocumentAsset(document);
      if (cachedAsset) return cachedAsset;

      const project = useProjectStore().activeProject;
      const projectRoot = project?.working_directory?.replace(/\\/g, '/').replace(/\/$/, '');
      const documentPath = document?.path?.replace(/\\/g, '/');
      const normalizedProjectRoot = projectRoot?.toLowerCase();
      const normalizedDocumentPath = documentPath?.toLowerCase();
      if (!project?.uri || !projectRoot || !normalizedDocumentPath?.startsWith(`${normalizedProjectRoot}/`)) return null;

      const relativePath = documentPath.slice(projectRoot.length + 1);
      const extensionIndex = relativePath.lastIndexOf('.');
      if (extensionIndex < 0) return null;
      const extension = relativePath.slice(extensionIndex);
      const assetPath = relativePath.slice(0, extensionIndex);
      try {
        return await AssetService.GetAssetByPath(project.uri, assetPath, extension);
      } catch (error) {
        console.debug('Code editor file is not a tracked asset', error);
        return null;
      }
    },

    async loadAndSyncDocumentContext(document = this.activeDocument) {
      const asset = await this.loadDocumentAsset(document);
      if (!asset || !pathsMatch(document?.path, this.activePath)) return;
      document.asset = asset;
      this.syncDocumentContext(document);
    },

    syncDocumentContext(document = this.activeDocument) {
      if (!document) return;
      const asset = this.resolveDocumentAsset(document);
      if (!asset) return;
      document.asset = asset;
      const stage = useStageStore();
      const selectionType = asset.type === 'untracked_asset' ? 'untracked_asset' : (asset.is_resource ? 'resource' : 'asset');
      stage.markedItems = [asset.id];
      stage.selectedItems = [asset];
      stage.firstSelectedItemId = asset.id;
      stage.lastSelectedItemId = '';
      stage.selectItem(asset, selectionType, true);
      usePaneStore().setPaneVisibility(selectionType === 'untracked_asset' ? 'untrackedItemDetails' : 'assetDetails', true);
    },

    async viewCheckpoints() {
      const document = this.activeDocument;
      const asset = await this.loadDocumentAsset(document);
      if (!asset?.id || asset.type === 'untracked_asset') return;
      document.asset = asset;
      this.syncDocumentContext(document);
      usePaneStore().showDetailsPane = true;
      emitter.emit('view-checkpoints');
    },

    revealInExplorer() {
      if (this.activeDocument?.path) FSService.RevealInExplorer(this.activeDocument.path);
    },

    editExternally() {
      if (this.activeDocument?.path) FSService.LaunchFileWith(this.activeDocument.path);
    },

    async viewInProject() {
      const document = this.activeDocument;
      const asset = await this.loadDocumentAsset(document);

      const commonStore = useCommonStore();
      const collectionStore = useCollectionStore();
      commonStore.activeWorkspace = 'Project';
      commonStore.resetFilters();
      if (!asset) {
        commonStore.viewSearchQuery = document?.name || '';
        commonStore.navigatorMode = false;
        collectionStore.navigateToCollection(null);
        useStageStore().setStageVisibility('browser', true);
        await nextTick();
        emitter.emit('refresh-browser', { hardRefresh: true });
        return;
      }

      document.asset = asset;
      if (asset.collection_id) {
        commonStore.navigatorMode = true;
        const parent = await CollectionService.GetCollectionByID(useProjectStore().activeProject.uri, asset.collection_id);
        collectionStore.navigateToCollection(parent || null);
      } else {
        commonStore.navigatorMode = false;
        collectionStore.navigateToCollection(null);
      }
      this.syncDocumentContext(document);
      useStageStore().setStageVisibility('browser', true);
      await nextTick();
      emitter.emit('refresh-browser', { hardRefresh: true });
    },

    showFind() {
      this.findVisible = true;
      this.findFocusRequest += 1;
    },

    hideFind() {
      this.findVisible = false;
      this.findQuery = '';
      this.findMatchCount = 0;
      this.findMatchIndex = 0;
    },

    setFindResult(matchIndex, matchCount) {
      this.findMatchIndex = matchIndex;
      this.findMatchCount = matchCount;
    },

    async searchFiles(projectRoot, query = this.searchQuery) {
      if (!projectRoot) return;
      this.searchQuery = query;
      this.searchLoading = true;
      try {
        this.searchResults = await FSService.SearchCodeFiles(projectRoot, query, 200);
      } catch (error) {
        console.error(error);
        this.searchResults = [];
      } finally {
        this.searchLoading = false;
      }
    },
  },
});
