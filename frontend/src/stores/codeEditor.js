import { defineStore } from 'pinia';
import { nextTick } from 'vue';
import { AssetService, CheckpointService, CollectionService, FSService, SettingsService, SyncService } from '@/services';
import emitter from '@/lib/mitt';
import { useStageStore } from '@/stores/stages';
import { canActOnAsset, canCreateCheckpointForItem } from '@/lib/permissions';
import { useAssetStore } from '@/stores/assets';
import { useBrowserTreeStore } from '@/stores/browserTree';
import { useCollectionStore } from '@/stores/collections';
import { useCommonStore } from '@/stores/common';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useTrayStates } from '@/stores/TrayStates';
import { usePaneStore } from '@/stores/panes';
import { useProjectStore } from '@/stores/projects';
import { usePlatformStore } from '@/stores/platform';
import { useUserStore } from '@/stores/users';
import { codePathsMatch, normalizeCodePath } from '@/lib/codeEditorPaths';
import { disposeAllCodeEditorModels, disposeCodeEditorModel } from '@/lib/codeEditorModels';
import { t } from '@/i18n';

const SESSION_SAVE_DELAY = 250;
const OPERATION_LOADING_DELAY = 250;
export const CODE_FILE_RESTORE_STATES = new Set(['modified', 'outdated', 'fetchable', 'missing']);
export const CODE_FILE_MISSING_STATES = new Set(['fetchable', 'missing']);
export const CODE_WORKING_COMPARISON_ID = 'working';
export const CODE_COMPARISON_LATEST = 'latest';
export const CODE_COMPARISON_AGAINST = 'against';
const sessionSaveTimers = new Map();

export const useCodeEditorStore = defineStore('codeEditor', {
  state: () => ({
    documents: [],
    activePath: '',
    searchQuery: '',
    searchResults: [],
    searchLoading: false,
    explorerVisible: false,
    findVisible: false,
    findQuery: '',
    replaceQuery: '',
    replaceVisible: false,
    findMatchCount: 0,
    findMatchIndex: 0,
    findFocusRequest: 0,
    canUndo: false,
    canRedo: false,
    cursorColumn: 1,
    cursorLine: 1,
    codeFileTypes: [],
    loading: false,
    projectId: '',
    projectSessions: {},
    projectSwitchId: 0,
    projectReadyId: '',
    searchRequestId: 0,
    comparison: null,
    checkpointDraft: null,
  }),
  getters: {
    activeDocument(state) {
      return state.documents.find((document) => codePathsMatch(document.path, state.activePath)) || null;
    },
    dirtyDocuments(state) {
      return state.documents.filter((document) => document.dirty);
    },
    documentForPath: (state) => (path) => (
      state.documents.find((document) => codePathsMatch(document.path, path)) || null
    ),
    documentState: () => (document) => {
      const asset = document?.asset;
      const tracked = !!asset?.id && asset.type !== 'untracked_asset';
      const untracked = asset?.type === 'untracked_asset';
      const status = asset?.file_status || '';
      const missing = !!document?.fileMissing || CODE_FILE_MISSING_STATES.has(status);
      const outdated = status === 'outdated';
      const modified = status === 'modified';
      const canCreateCheckpoint = !!asset && canCreateCheckpointForItem(asset)
        && (untracked || modified);
      const hasExternalConflict = !!document?.externalChanged && !missing;
      const showOutdatedBanner = outdated && !hasExternalConflict && !document?.saveError;
      let kind = 'unavailable';
      if (missing) kind = 'missing';
      else if (untracked) kind = 'untracked';
      else if (modified) kind = 'modified';
      else if (outdated) kind = 'outdated';
      else if (status === 'normal') kind = 'normal';

      return {
        canCreateCheckpoint,
        canFetch: missing && tracked,
        canViewAssetPanes: tracked,
        hasExternalConflict,
        kind,
        missing,
        modified,
        outdated,
        primaryAction: missing && tracked
          ? 'fetch'
          : (outdated ? 'fetch' : (canCreateCheckpoint ? 'checkpoint' : '')),
        showBanner: missing || showOutdatedBanner || hasExternalConflict || !!document?.saveError,
        showOutdatedBanner,
        tracked,
        untracked,
      };
    },
    activeDocumentState() {
      return this.documentState(this.activeDocument);
    },
    explorerFiles(state) {
      const projectStore = useProjectStore();
      const browserTree = useBrowserTreeStore();
      const documentsByPath = new Map(
        state.documents.map((document) => [normalizeCodePath(document.path), document]),
      );
      const untrackedFilesByPath = new Map(
        projectStore.untrackedFiles.map((file) => [
          normalizeCodePath(file.file_path || file.path),
          file,
        ]),
      );
      const sourceFiles = state.searchQuery.trim()
        ? state.searchResults
        : Object.values(browserTree.itemsByKey)
          .filter((item) => {
            const path = item.file_path || item.pointer;
            if (!path || !['asset', 'resource', 'untracked_asset'].includes(item.type)) return false;
            const itemName = item.name || path.split(/[/\\]/).pop();
            const extension = item.extension || '';
            const name = (extension && !itemName.toLowerCase().endsWith(extension.toLowerCase())
              ? `${itemName}${extension}`
              : itemName).toLowerCase();
            return state.codeFileTypes.some((fileType) => (
              fileType.filenames.some((filename) => filename.toLowerCase() === name)
              || fileType.extensions.some((extension) => name.endsWith(extension))
            ));
          })
          .map((item) => {
            const extension = item.extension || '';
            const path = item.file_path || item.pointer;
            const itemName = item.name || path.split(/[/\\]/).pop();
            const name = extension && !itemName.toLowerCase().endsWith(extension.toLowerCase())
              ? `${itemName}${extension}`
              : itemName;
            const fileType = state.codeFileTypes.find((type) => (
              type.filenames.some((filename) => filename.toLowerCase() === name.toLowerCase())
              || type.extensions.some((suffix) => name.toLowerCase().endsWith(suffix))
            ));
            return {
              path,
              name,
              asset: item,
              language_id: fileType?.language_id || 'plaintext',
            };
          });
      const files = sourceFiles.map((file) => {
        const document = documentsByPath.get(normalizeCodePath(file.path));
        const asset = document?.asset || file.asset || untrackedFilesByPath.get(normalizeCodePath(file.path));
        return { ...file, asset, missing: this.documentState(document).missing };
      });
      const resultPaths = new Set(files.map((file) => normalizeCodePath(file.path)));
      const query = state.searchQuery.trim().toLowerCase();
      for (const document of state.documents) {
        if (resultPaths.has(normalizeCodePath(document.path))) continue;
        if (query && !document.name.toLowerCase().includes(query)) continue;
        files.push({ ...document, missing: this.documentState(document).missing });
      }
      return files;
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
        revision: 0,
        sessionId: crypto.randomUUID(),
        preview,
        savedContent: document.content,
        externalChanged: false,
        externalCheckQueued: false,
        externalIdentity: '',
        externalContent: '',
        compareVisible: false,
        diskOperationActive: false,
        fileMissing: false,
        saveError: '',
        viewState: null,
      };
    },

    createMissingDocument(savedDocument) {
      const path = savedDocument.path;
      const normalizedDocumentPath = path.replace(/\\/g, '/');
      const document = this.createOpenDocument({
        path,
        name: savedDocument.name || normalizedDocumentPath.split('/').pop(),
        content: '',
        content_identity: '',
        classification: savedDocument.classification || {
          language_id: 'plaintext',
          editable: false,
          read_only: true,
          reason: 'missing',
        },
      });
      document.externalChanged = true;
      document.fileMissing = true;
      return document;
    },

    getSessionSnapshot() {
      const documents = this.documents
        .filter((document) => !document.preview)
        .map((document) => ({
          path: document.path,
          name: document.name,
          classification: document.classification,
        }));
      const activeDocumentIsSaved = documents.some(({ path }) => codePathsMatch(path, this.activePath));
      return {
        documents,
        active_path: activeDocumentIsSaved ? this.activePath : '',
      };
    },

    persistSession(projectId = this.projectId) {
      if (usePlatformStore().isWeb || !projectId) return;
      const snapshot = this.getSessionSnapshot();
      window.clearTimeout(sessionSaveTimers.get(projectId));
      sessionSaveTimers.set(projectId, window.setTimeout(() => {
        sessionSaveTimers.delete(projectId);
        SettingsService.SetCodeEditorSession(projectId, snapshot)
          .catch((error) => console.error(error));
      }, SESSION_SAVE_DELAY));
    },

    async switchProject(project) {
      if (usePlatformStore().isWeb) return;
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
      disposeAllCodeEditorModels();
      this.documents = [];
      this.activePath = '';
      this.searchResults = [];
      this.searchQuery = '';
      this.searchRequestId += 1;
      this.searchLoading = false;
      this.comparison = null;
      this.checkpointDraft = null;
      this.loading = false;
      this.projectReadyId = '';
      if (!nextProjectId) return;

      const inMemorySession = this.projectSessions[nextProjectId];
      if (inMemorySession) {
        this.documents = inMemorySession.documents;
        this.activePath = inMemorySession.activePath;
        await this.restoreProjectSessionContext();
        if (switchId === this.projectSwitchId) this.projectReadyId = nextProjectId;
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
            const document = await FSService.ReadCodeFile(
              useProjectStore().activeProject.uri,
              savedDocument.path,
            );
            if (switchId !== this.projectSwitchId) return;
            restoredDocuments.push(this.createOpenDocument(document));
          } catch (error) {
            const exists = await FSService.Exists(savedDocument.path);
            if (switchId !== this.projectSwitchId) return;
            if (exists) {
              console.error(error);
              continue;
            }
            restoredDocuments.push(this.createMissingDocument(savedDocument));
          }
        }
        if (switchId !== this.projectSwitchId) return;
        this.documents = restoredDocuments;
        const activeDocument = restoredDocuments.find((document) => codePathsMatch(document.path, savedSession?.active_path));
        this.activePath = activeDocument?.path || restoredDocuments[0]?.path || '';
        await this.restoreProjectSessionContext();
      } catch (error) {
        console.error(error);
      } finally {
        if (switchId === this.projectSwitchId) {
          this.projectReadyId = nextProjectId;
          this.loading = false;
        }
      }
    },

    async prepareForProjectChange() {
      return this.prepareDirtyDocuments(this.dirtyDocuments);
    },

    async prepareForDestructiveOperation(paths = []) {
      const normalizedPaths = paths.filter(Boolean).map(normalizeCodePath);
      const documents = normalizedPaths.length
        ? this.dirtyDocuments.filter((document) => {
          const documentPath = normalizeCodePath(document.path);
          return normalizedPaths.some((path) => (
            documentPath === path || documentPath.startsWith(`${path}/`)
          ));
        })
        : this.dirtyDocuments;
      return this.prepareDirtyDocuments(documents);
    },

    async prepareDirtyDocuments(documents) {
      if (!documents.length) return true;
      const modals = useDesktopModalStore();
      const trayStates = useTrayStates();

      if (modals.activeModal) {
        modals.disableAllModals();
        await nextTick();
      }

      return new Promise((resolve) => {
        let settled = false;
        const finish = (result) => {
          if (settled) return;
          settled = true;
          trayStates.popUpModalCancelFunction = null;
          trayStates.popUpModalSecondaryFunction = null;
          modals.setModalVisibility('popUpModal', false);
          resolve(result);
        };
        const discard = () => {
          for (const document of documents) {
            document.content = document.savedContent;
            document.dirty = false;
          }
          finish(true);
        };
        const save = async () => {
          trayStates.popUpModalLoading = true;
          try {
            for (const document of documents) await this.saveDocument(document.path);
            if (documents.every((document) => !document.dirty)) finish(true);
          } catch (error) {
            console.error(error);
          } finally {
            trayStates.popUpModalLoading = false;
          }
        };

        trayStates.popUpModalTitle = t('codeEditor.modified');
        trayStates.popUpModalMessage = t('codeEditor.saveChangesBeforeContinue');
        trayStates.popUpModalIcon = 'file';
        trayStates.popUpModalButtons = [
          t('common.cancel'),
          t('common.discard'),
          t('codeEditor.save'),
        ];
        trayStates.popUpModalCancelFunction = () => finish(false);
        trayStates.popUpModalSecondaryFunction = discard;
        trayStates.popUpModalFunction = save;
        modals.setModalVisibility('popUpModal', true);
      });
    },

    async restoreProjectSessionContext() {
      if (useStageStore().activeStage !== 'codeEditor') return;
      const document = this.activeDocument;
      if (document && !document.asset) document.asset = await this.loadDocumentAsset(document);
      if (document?.asset) this.syncDocumentContext(document);
      await this.validateOpenDocuments();
    },

    async openDocument(path, asset = null, preview = true) {
      if (this.loading) {
        this.projectSwitchId += 1;
        this.loading = false;
        this.projectReadyId = this.projectId;
      }
      const existing = this.documentForPath(path);
      if (existing) {
        if (asset) existing.asset = asset;
        if (!preview) existing.preview = false;
        this.activateDocument(path);
        return existing;
      }

      const stage = useStageStore();
      const enteringEditor = stage.activeStage !== 'codeEditor';
      stage.setStageVisibility('codeEditor', true);
      if (enteringEditor) usePaneStore().showDetailsPane = false;
      let showStageOperation = false;
      const stageOperationTimer = stage.operationActive
        ? null
        : window.setTimeout(() => {
          showStageOperation = true;
          stage.operationActive = true;
        }, OPERATION_LOADING_DELAY);
      this.loading = true;
      try {
        const document = await FSService.ReadCodeFile(
          useProjectStore().activeProject.uri,
          path,
        );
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
        if (stageOperationTimer) window.clearTimeout(stageOperationTimer);
        this.loading = false;
        if (showStageOperation) stage.operationActive = false;
      }
    },

    activateDocument(path) {
      const document = this.documentForPath(path);
      if (!document) return;
      this.activePath = document.path;
      const stage = useStageStore();
      const enteringEditor = stage.activeStage !== 'codeEditor';
      stage.setStageVisibility('codeEditor', true);
      if (enteringEditor) usePaneStore().showDetailsPane = false;
      this.syncDocumentContext(document);
      if (document.asset) this.validateDocumentState(document);
      else this.loadAndSyncDocumentContext(document);
      this.persistSession();
    },

    pinDocument(path = this.activePath) {
      const document = this.documentForPath(path);
      if (document) {
        document.preview = false;
        this.persistSession();
      }
    },

    updateContent(content) {
      const document = this.activeDocument;
      if (!document?.classification.editable) return;
      if (document.content === content) return;
      document.content = content;
      document.revision += 1;
      document.dirty = content !== document.savedContent;
      if (document.dirty) {
        document.preview = false;
        this.persistSession();
      }
    },

    applyDiskDocument(document, changed) {
      const revision = (document.revision || 0) + 1;
      Object.assign(document, changed, {
        dirty: false,
        revision,
        externalChanged: false,
        externalIdentity: '',
        externalContent: '',
        compareVisible: false,
        fileMissing: false,
        saveError: '',
        savedContent: changed.content,
      });
    },

    async applyReadFailure(document, error) {
      const fileExists = await FSService.Exists(document.path);
      document.externalChanged = true;
      document.compareVisible = false;
      document.fileMissing = !fileExists;
      document.saveError = fileExists ? (error.message || String(error)) : '';
      if (!fileExists && !document.dirty) {
        document.content = '';
        document.savedContent = '';
      }
      await this.refreshAssetState(document);
    },

    async reconcileExternalDocument(document) {
      let changed;
      try {
        changed = await FSService.ReadCodeFile(
          useProjectStore().activeProject.uri,
          document.path,
        );
      } catch (error) {
        await this.applyReadFailure(document, error);
        return;
      }
      document.fileMissing = false;
      await this.refreshAssetState(document);
      if (changed.content_identity === document.content_identity) {
        document.externalChanged = false;
        document.externalIdentity = '';
        document.externalContent = '';
        document.compareVisible = false;
        document.saveError = '';
        return;
      }
      if (document.dirty) {
        document.externalChanged = true;
        document.externalIdentity = changed.content_identity;
        document.externalContent = changed.content;
        document.saveError = '';
        return;
      }
      this.applyDiskDocument(document, changed);
    },

    async finishDiskOperation(document, projectPath = useProjectStore().activeProject?.uri) {
      document.diskOperationActive = false;
      if (!document.externalCheckQueued) return;
      document.externalCheckQueued = false;
      if (projectPath !== useProjectStore().activeProject?.uri) return;
      await this.reconcileExternalDocument(document);
    },

    async refreshAssetState(document, projectPath = useProjectStore().activeProject?.uri) {
      const asset = document?.asset;
      if (!asset?.id || asset.type === 'untracked_asset') return;
      try {
        asset.file_status = await AssetService.GetAssetState(
          projectPath,
          asset.id,
        );
      } catch (error) {
        console.error(error);
      }
    },

    async saveDocument(path = this.activePath) {
      const document = this.documentForPath(path);
      if (!document || !document.dirty) return document;
      if (document.diskOperationActive) throw new Error('A file operation is already in progress.');
      const projectPath = useProjectStore().activeProject.uri;
      const content = document.content;
      const revision = document.revision;
      document.diskOperationActive = true;
      try {
        const saved = await FSService.WriteCodeFile(
          projectPath,
          document.path,
          content,
          document.content_identity,
        );
        if (document.revision === revision && document.content === content) {
          this.applyDiskDocument(document, saved);
        } else {
          // A save must not replace typing that happened while the disk write was pending.
          document.savedContent = saved.content;
          document.content_identity = saved.content_identity;
          document.dirty = document.content !== saved.content;
          document.saveError = '';
        }
        document.preview = false;
        await this.refreshAssetState(document, projectPath);
        await this.finishDiskOperation(document, projectPath);
        return document;
      } catch (error) {
        const saveError = error.message || String(error);
        document.diskOperationActive = false;
        document.externalCheckQueued = false;
        if (projectPath === useProjectStore().activeProject?.uri) await this.reconcileExternalDocument(document);
        if (!document.fileMissing) document.saveError = saveError;
        throw error;
      }
    },

    async handleExternalChange(path) {
      const document = this.documentForPath(path);
      if (!document) return;
      if (document.diskOperationActive) {
        document.externalCheckQueued = true;
        return;
      }
      await this.reconcileExternalDocument(document);
    },

    async validateDocumentState(document = this.activeDocument) {
      if (!document) return;
      if (document.diskOperationActive) {
        document.externalCheckQueued = true;
        return;
      }
      await this.reconcileExternalDocument(document);
    },

    async validateOpenDocuments() {
      await Promise.all(this.documents.map((document) => this.validateDocumentState(document)));
    },

    async refreshExplorer(projectRoot, query = this.searchQuery) {
      await Promise.all([
        this.validateOpenDocuments(),
        this.searchFiles(projectRoot, query),
      ]);
    },

    async reloadDocument(path = this.activePath) {
      const document = this.documentForPath(path);
      if (!document) return;
      const canReload = !document.dirty || await this.prepareDirtyDocuments([document]);
      if (!canReload) return;
      document.diskOperationActive = true;
      try {
        const changed = await FSService.ReadCodeFile(
          useProjectStore().activeProject.uri,
          path,
        );
        this.applyDiskDocument(document, changed);
        await this.refreshAssetState(document);
      } catch (error) {
        await this.applyReadFailure(document, error);
      } finally {
        await this.finishDiskOperation(document);
      }
    },

    async revertDocument(path = this.activePath) {
      const document = this.documentForPath(path);
      if (!document) return;
      const canRevert = !document.dirty || await this.prepareDirtyDocuments([document]);
      if (!canRevert) return;
      const asset = await this.loadDocumentAsset(document);
      const canRestoreAsset = asset?.id && asset.type !== 'untracked_asset';
      const shouldRestoreCheckpoint = canRestoreAsset
        && (document.fileMissing || CODE_FILE_RESTORE_STATES.has(asset.file_status));
      if (!shouldRestoreCheckpoint) {
        await this.reloadDocument(path);
        return;
      }

      const stage = useStageStore();
      const projectStore = useProjectStore();
      document.diskOperationActive = true;
      stage.operationActive = true;
      try {
        await CheckpointService.Revert(
          projectStore.activeProject.uri,
          projectStore.getActiveProjectUrl,
          [asset.id],
        );
        const changed = await FSService.ReadCodeFile(
          projectStore.activeProject.uri,
          document.path,
        );
        this.applyDiskDocument(document, changed);
        await this.refreshAssetState(document);
        await this.refreshProjectUnsyncedState();
      } catch (error) {
        document.saveError = error.message || String(error);
        await this.refreshAssetState(document);
        document.fileMissing = !(await FSService.Exists(document.path));
        console.error(error);
      } finally {
        await this.finishDiskOperation(document);
        stage.operationActive = false;
      }
    },

    async refreshProjectUnsyncedState() {
      const project = useProjectStore().activeProject;
      if (!project?.has_remote) return;
      try {
        project.is_unsynced = await SyncService.IsUnsynced(project.uri);
      } catch (error) {
        console.error(error);
      }
    },

    keepLocalVersion(path = this.activePath) {
      const document = this.documentForPath(path);
      if (!document) return;
      document.content_identity = document.externalIdentity || document.content_identity;
      document.externalIdentity = '';
      document.externalContent = '';
      document.externalChanged = false;
      document.compareVisible = false;
      document.saveError = '';
    },

    showExternalCompare(path = this.activePath) {
      const document = this.documentForPath(path);
      if (document?.externalChanged && !document.fileMissing) {
        this.clearVisibleComparisons();
        this.comparison = null;
        document.compareVisible = true;
      }
    },

    hideExternalCompare() {
      const document = this.activeDocument;
      if (document) document.compareVisible = false;
      this.comparison = null;
    },

    clearVisibleComparisons() {
      for (const document of this.documents) document.compareVisible = false;
    },

    async loadCheckpointComparisonSide(checkpoint) {
      const document = this.activeDocument;
      const asset = await this.loadDocumentAsset(document);
      if (!document || !asset?.id) return null;
      const project = useProjectStore().activeProject;
      if (!checkpoint.is_downloaded) {
        await SyncService.DownloadCheckpoint(project.uri, useProjectStore().getActiveProjectUrl, checkpoint.id);
        checkpoint.is_downloaded = true;
      }
      const checkpointDocument = await CheckpointService.ReadCodeCheckpoint(
        project.uri,
        asset.id,
        checkpoint.id,
      );
      return {
        id: checkpoint.id,
        label: checkpoint.comment || checkpoint.id.slice(0, 8),
        content: checkpointDocument.content,
        contentIdentity: checkpointDocument.content_identity,
      };
    },

    async currentFileComparisonSide(document = this.activeDocument) {
      if (!document) return null;
      const project = useProjectStore().activeProject;
      const currentFile = await FSService.ReadCodeFile(project.uri, document.path);
      return {
        id: CODE_WORKING_COMPARISON_ID,
        label: t('codeEditor.currentFile'),
        content: currentFile.content,
        contentIdentity: currentFile.content_identity,
      };
    },

    async openCheckpointComparison(mode = CODE_COMPARISON_LATEST) {
      const document = this.activeDocument;
      const asset = await this.loadDocumentAsset(document);
      if (!document || !asset?.id || asset.type === 'untracked_asset') return;
      if (mode === CODE_COMPARISON_LATEST && !this.documentState(document).modified) return;
      document.asset = asset;
      const project = useProjectStore().activeProject;
      const checkpoints = await CheckpointService.GetCheckpoints(project.uri, asset.id);
      if (!checkpoints.length) return;
      const [currentFile, checkpoint] = await Promise.all([
        this.currentFileComparisonSide(document),
        this.loadCheckpointComparisonSide(checkpoints[0]),
      ]);
      if (!currentFile || !checkpoint) return;
      this.clearVisibleComparisons();
      this.comparison = {
        assetId: asset.id,
        checkpoints,
        mode,
        original: currentFile,
        modified: checkpoint,
        path: document.path,
      };
      document.compareVisible = true;
    },

    async setCheckpointComparison(id) {
      const comparison = this.comparison;
      const document = this.activeDocument;
      if (!comparison || !document || !codePathsMatch(comparison.path, document.path)) return;
      const checkpoint = comparison.checkpoints.find((item) => item.id === id);
      if (!checkpoint) return;
      const value = await this.loadCheckpointComparisonSide(checkpoint);
      if (value) comparison.modified = value;
    },

    async createCheckpointFromContent(content, expectedIdentity) {
      const document = this.activeDocument;
      const asset = await this.loadDocumentAsset(document);
      if (!document || !asset?.id || !canCreateCheckpointForItem(asset)) return;
      this.checkpointDraft = {
        assetId: asset.id,
        content,
        encoding: document.classification.encoding || 'utf-8',
        expectedIdentity,
      };
      await this.createCheckpoint(document.path, true);
    },

    clearCheckpointDraft() {
      this.checkpointDraft = null;
    },

    async saveAll() {
      for (const document of this.documents.filter((item) => item.dirty)) {
        await this.saveDocument(document.path);
      }
    },

    async runPrimaryDocumentAction(path = this.activePath) {
      const document = this.documentForPath(path);
      const action = this.documentState(document).primaryAction;
      if (action === 'fetch') return this.revertDocument(path);
      if (action === 'checkpoint') return this.createCheckpoint(path);
      return null;
    },

    toggleExplorer() {
      this.explorerVisible = !this.explorerVisible;
    },

    toggleDetailsPane() {
      const panes = usePaneStore();
      panes.showDetailsPane = !panes.showDetailsPane;
    },

    discardDocument(path) {
      const document = this.documentForPath(path);
      if (!document) return false;
      document.content = document.savedContent;
      document.dirty = false;
      return this.closeDocument(path);
    },

    closeDocument(path) {
      const index = this.documents.findIndex((document) => codePathsMatch(document.path, path));
      if (index < 0 || this.documents[index].dirty) return false;
      disposeCodeEditorModel(path);
      this.documents.splice(index, 1);
      if (codePathsMatch(this.comparison?.path, path)) this.comparison = null;
      if (codePathsMatch(this.activePath, path)) {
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
      return candidates.find((item) => codePathsMatch(item.file_path || item.path, document?.path)) || null;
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
      if (!asset || !codePathsMatch(document?.path, this.activePath)) return;
      document.asset = asset;
      this.syncDocumentContext(document);
      await this.validateDocumentState(document);
    },

    syncDocumentContext(document = this.activeDocument) {
      if (!document) return;
      const asset = this.resolveDocumentAsset(document);
      if (!asset) return;
      document.asset = asset;
      const selectionType = asset.type === 'untracked_asset' ? 'untracked_asset' : (asset.is_resource ? 'resource' : 'asset');
      const panes = usePaneStore();
      panes.setContext(asset);
      const assetPaneNames = new Set(['assetDetails', 'checkpoints', 'dependencies', 'console']);
      const paneName = selectionType === 'untracked_asset' && panes.activeModal !== 'console'
        ? 'untrackedItemDetails'
        : (assetPaneNames.has(panes.activeModal) ? panes.activeModal : 'assetDetails');
      panes.setPaneVisibility(paneName, true);
    },

    async viewCheckpoints() {
      await this.openDocumentPane('checkpoints');
    },

    async viewChat() {
      await this.openDocumentPane('console');
    },

    async openDocumentPane(paneName) {
      const document = this.activeDocument;
      if (!document) return;
      if (paneName === 'console') {
        const panes = usePaneStore();
        panes.showDetailsPane = true;
        panes.setPaneVisibility('console', true);
        return;
      }
      const asset = await this.loadDocumentAsset(document);
      if (!asset?.id || asset.type === 'untracked_asset') return;
      document.asset = asset;
      this.syncDocumentContext(document);
      const panes = usePaneStore();
      panes.showDetailsPane = true;
      await nextTick();
      panes.setPaneVisibility(paneName, true);
    },

    async createCheckpoint(path = this.activePath, keepDraft = false) {
      const document = this.documentForPath(path);
      if (!document) return;
      const asset = await this.loadDocumentAsset(document);
      if (!asset || !canCreateCheckpointForItem(asset)) return;
      document.asset = asset;
      if (!keepDraft) this.clearCheckpointDraft();
      this.syncDocumentContext(document);
      useAssetStore().selectAsset(asset);
      useDesktopModalStore().setModalVisibility('createCheckpointModal', true);
    },

    setEditorHistoryState(canUndo, canRedo) {
      this.canUndo = canUndo;
      this.canRedo = canRedo;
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
      const stage = useStageStore();
      const selectionType = asset.type === 'untracked_asset' ? 'untracked_asset' : (asset.is_resource ? 'resource' : 'asset');
      stage.markedItems = [asset.id];
      stage.selectedItems = [asset];
      stage.firstSelectedItemId = asset.id;
      stage.lastSelectedItemId = '';
      stage.selectItem(asset, selectionType, true);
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
      this.replaceQuery = '';
      this.replaceVisible = false;
      this.findMatchCount = 0;
      this.findMatchIndex = 0;
    },

    setFindResult(matchIndex, matchCount) {
      this.findMatchIndex = matchIndex;
      this.findMatchCount = matchCount;
    },

    setEditorPosition(line, column) {
      this.cursorLine = line;
      this.cursorColumn = column;
    },

    async initializeCodeFileTypes() {
      if (this.codeFileTypes.length) return;
      try {
        this.codeFileTypes = await FSService.ListCodeFileTypes();
      } catch (error) {
        console.error(error);
      }
    },

    async searchFiles(projectRoot, query = this.searchQuery) {
      if (!projectRoot) return;
      const requestId = ++this.searchRequestId;
      this.searchQuery = query;
      if (!query.trim()) {
        this.searchResults = [];
        this.searchLoading = false;
        return;
      }
      this.searchLoading = true;
      try {
        const ignoreList = useProjectStore().activeProject?.ignore_list || [];
        const results = await FSService.SearchCodeFiles(
          useProjectStore().activeProject.uri,
          query,
          200,
          ignoreList,
        );
        if (requestId === this.searchRequestId) this.searchResults = results;
      } catch (error) {
        if (requestId === this.searchRequestId) {
          console.error(error);
          this.searchResults = [];
        }
      } finally {
        if (requestId === this.searchRequestId) this.searchLoading = false;
      }
    },
  },
});
