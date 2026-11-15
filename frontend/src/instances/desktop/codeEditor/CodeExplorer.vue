<template>
  <aside class="code-explorer">
    <CodeSearchPanel />
    <div class="explorer-heading">
      <span class="explorer-title">{{ $t('codeEditor.files') }}</span>
      <ActionButton
        v-if="codeEditor.searchLoading"
        :icon="getAppIcon('loading')"
        :isLoading="true"
        v-tooltip="$t('common.loading')"
      />
      <ActionButton
        v-else
        :icon="getAppIcon('refresh')"
        :buttonFunction="refreshFiles"
        v-tooltip="$t('codeEditor.refreshFiles')"
      />
    </div>
    <div class="explorer-files app-scrollbar">
      <template v-if="showSkeleton">
        <div v-for="index in SKELETON_ROW_COUNT" :key="index" class="explorer-skeleton">
          <span class="skeleton-icon"></span>
          <span class="skeleton-name" :style="{ width: `${52 + index * 6}%` }"></span>
        </div>
      </template>
      <button
        v-for="file in showSkeleton ? [] : explorerFiles"
        :key="file.path"
        class="explorer-file"
        :class="{ active: codeEditor.activePath === file.path, missing: file.missing }"
        :disabled="stage.operationActive"
        type="button"
        @click="openFile(file)"
        @dblclick="openPinned(file)"
      >
        <img class="explorer-file-icon" :src="getCodeFileIcon(file)" alt="">
        <span class="file-name">{{ file.name }}</span>
        <span v-if="file.line" class="file-line">{{ file.line }}</span>
        <ActionButton
          v-if="file.missing"
          class="explorer-file-action"
          :icon="getAppIcon('fetch')"
          :buttonFunction="() => fetchFile(file.path)"
          v-tooltip="$t('codeEditor.fetchFile')"
        />
        <ActionButton
          v-else-if="canCreateCheckpoint(file)"
          class="explorer-file-action"
          :icon="getAppIcon('plus-stone')"
          :buttonFunction="() => createCheckpoint(file)"
          :useDanger="true"
          :noFilter="true"
          v-tooltip="$t('codeEditor.createCheckpoint')"
        />
      </button>
    </div>
  </aside>
</template>

<script setup>
import { computed, watch } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import CodeSearchPanel from '@/instances/desktop/codeEditor/CodeSearchPanel.vue';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { getCodeFileIcon } from '@/lib/codeFileIcons';
import { useIconStore } from '@/stores/icons';
import emitter from '@/lib/mitt';

const codeEditor = useCodeEditorStore();
const projectStore = useProjectStore();
const stage = useStageStore();
const iconStore = useIconStore();
const SKELETON_ROW_COUNT = 5;
const showSkeleton = computed(() => (
  (codeEditor.loading || codeEditor.searchLoading) && codeEditor.searchResults.length === 0
));

const explorerFiles = computed(() => codeEditor.explorerFiles);

const getAppIcon = (name) => iconStore.getAppIcon(name);
const canCreateCheckpoint = (file) => (
  file.asset?.type === 'untracked_asset'
  && codeEditor.documentState({ asset: file.asset }).canCreateCheckpoint
);

const refreshFiles = async () => {
  emitter.emit('refresh-browser', { hardRefresh: true });
  await codeEditor.refreshExplorer(
    projectStore.activeProject.working_directory,
    codeEditor.searchQuery,
  );
};

const fetchFile = async (path) => {
  await codeEditor.revertDocument(path);
  await refreshFiles();
};

const createCheckpoint = async (file) => {
  let document = codeEditor.documentForPath(file.path);
  if (!document) document = await codeEditor.openDocument(file.path, file.asset, true);
  if (document) await codeEditor.createCheckpoint(document.path);
};

const openFile = (file) => {
  if (file.missing) {
    codeEditor.activateDocument(file.path);
    return;
  }
  codeEditor.openDocument(file.path, file.asset || null, true);
};

const openPinned = async (file) => {
  if (file.missing) {
    codeEditor.pinDocument(file.path);
    codeEditor.activateDocument(file.path);
    return;
  }
  await codeEditor.openDocument(file.path, file.asset || null, false);
};

watch(
  () => [
    projectStore.activeProject?.working_directory,
    projectStore.activeProject?.id,
    codeEditor.projectReadyId,
  ],
  async ([projectRoot, activeProjectId, readyProjectId]) => {
    if (!projectRoot || activeProjectId !== readyProjectId) return;
    await codeEditor.searchFiles(projectRoot, '');
  },
  { immediate: true },
);
</script>

<style scoped>
.code-explorer {
  display: flex;
  flex: 0 0 240px;
  flex-direction: column;
  min-width: 180px;
  padding: .35rem;
  background-color: var(--surface-2);
  border-radius: var(--normal-radius);
  color: var(--text);
  font-family: var(--font-family-interface);
}

.explorer-heading {
  display: flex;
  min-height: 34px;
  align-items: center;
  justify-content: space-between;
  padding: .2rem .35rem .1rem .65rem;
}

.explorer-title {
  color: var(--text-muted);
  font-size: 11px;
  font-weight: 600;
  text-transform: uppercase;
}

.explorer-files {
  display: flex;
  flex-direction: column;
  gap: .15rem;
  overflow: auto;
}

.explorer-file {
  display: flex;
  width: 100%;
  height: 38px;
  align-items: center;
  gap: .5rem;
  padding: .42rem .6rem;
  border: 0;
  border-radius: var(--normal-radius);
  background: transparent;
  color: var(--text);
  cursor: pointer;
  font-family: inherit;
  font-size: var(--font-size-interface);
  text-align: left;
}

.explorer-skeleton {
  display: flex;
  align-items: center;
  gap: .5rem;
  padding: .55rem .6rem;
}

.skeleton-icon,
.skeleton-name {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
  animation: skeleton-pulse 1.2s ease-in-out infinite alternate;
}

.skeleton-icon {
  width: 17px;
  height: 17px;
}

.skeleton-name {
  height: 12px;
}

@keyframes skeleton-pulse {
  from {
    opacity: .35;
  }

  to {
    opacity: .8;
  }
}

.explorer-file:hover,
.explorer-file.active {
  background-color: var(--selected-soft);
}

.explorer-file.missing {
  color: var(--text-muted);
}

.explorer-file.missing .explorer-file-icon,
.explorer-file.missing .file-name {
  opacity: .55;
}

.explorer-file-action {
  visibility: hidden;
  margin-left: auto;
  opacity: 1;
}

.explorer-file:hover .explorer-file-action,
.explorer-file:focus-within .explorer-file-action {
  visibility: visible;
}

.explorer-file:focus-visible {
  outline: var(--solid-line);
  outline-offset: -1px;
}

.explorer-file:disabled {
  cursor: default;
  opacity: .45;
}

.explorer-file-icon {
  flex: 0 0 auto;
  width: 17px;
  height: 17px;
}

.file-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.file-line {
  margin-left: auto;
  color: var(--text-soft);
  font-size: 11px;
}
</style>
