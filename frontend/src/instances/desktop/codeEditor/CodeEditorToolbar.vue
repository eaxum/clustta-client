<template>
  <div class="code-editor-toolbar">
    <ActionButton
      :icon="getAppIcon(fileState.icon)"
      :isInactive="!fileStateAction"
      :buttonFunction="fileStateAction"
      :useAlert="fileState.alert"
      :useDanger="fileState.danger"
      :noFilter="fileState.noFilter"
      v-tooltip="fileState.label"
    />
    <div class="toolbar-divider"></div>
    <ActionButton :label="'File'" :showLabel="true" :showIcon="false" @click="showFileMenu" />
    <ActionButton :label="'Edit'" :showLabel="true" :showIcon="false" @click="showEditMenu" />
    <ActionButton :label="'View'" :showLabel="true" :showIcon="false" @click="showViewMenu" />
    <div class="toolbar-spacer"></div>
    <ActionButton
      v-if="canViewCheckpoints"
      :icon="getAppIcon('checkpoint-stone')"
      :buttonFunction="codeEditor.viewCheckpoints"
      v-tooltip="'Checkpoints'"
    />
    <ActionButton
      v-if="canViewCheckpoints"
      :icon="getAppIcon('console')"
      :buttonFunction="codeEditor.viewChat"
      v-tooltip="'Chat'"
    />
    <ActionButton
      :icon="panes.showDetailsPane ? getAppIcon('collapse-right') : getAppIcon('collapse-left')"
      :buttonFunction="toggleDetailsPane"
      v-tooltip="{ text: panes.showDetailsPane ? 'Hide details' : 'Show details', shortcut: 'toggleDetails' }"
    />
  </div>
</template>

<script setup>
import { computed } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { CODE_FILE_RESTORE_STATES, useCodeEditorStore } from '@/stores/codeEditor';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { usePaneStore } from '@/stores/panes';
import { useRevealLabel } from '@/composables/useRevealLabel';
import { canCreateCheckpointForItem } from '@/lib/permissions';

const codeEditor = useCodeEditorStore();
const iconStore = useIconStore();
const menu = useMenu();
const panes = usePaneStore();
const { showLabel } = useRevealLabel();
const FILE_STATE_ACTION_STATES = new Set(['outdated', 'fetchable', 'missing']);

const canViewCheckpoints = computed(() => {
  const asset = codeEditor.activeDocument?.asset;
  return !!asset?.id && asset.type !== 'untracked_asset';
});

const canCreateCheckpoint = computed(() => {
  const asset = codeEditor.activeDocument?.asset;
  const hasCheckpointChanges = asset?.type === 'untracked_asset' || asset?.file_status === 'modified';
  return hasCheckpointChanges && canCreateCheckpointForItem(asset);
});

const fileState = computed(() => {
  const document = codeEditor.activeDocument;
  const asset = codeEditor.activeDocument?.asset;
  if (!asset) return { icon: 'checkpoint-stone', label: 'Checkpoint state unavailable' };
  if (document?.fileMissing && asset.id) {
    return { icon: 'fetch', label: 'File is missing - restore latest checkpoint' };
  }
  if (asset.type === 'untracked_asset') {
    return { icon: 'plus-stone', label: 'Not checkpointed', danger: true, noFilter: true };
  }
  const states = {
    fetchable: { icon: 'fetch', label: 'Checkpoint available to fetch' },
    missing: { icon: 'alert', label: 'File missing', danger: true, noFilter: true },
    modified: { icon: 'plus-stone', label: 'File has uncheckpointed changes', alert: true, noFilter: true },
    normal: { icon: 'circle-check-go', label: 'Latest checkpoint', noFilter: true },
    outdated: { icon: 'circle-check', label: 'File is not at the latest checkpoint', alert: true, noFilter: true },
  };
  return states[asset.file_status] || { icon: 'checkpoint-stone', label: 'Checkpoint state unavailable' };
});

const fileStateAction = computed(() => {
  const status = codeEditor.activeDocument?.asset?.file_status;
  if (codeEditor.activeDocument?.fileMissing || FILE_STATE_ACTION_STATES.has(status)) {
    return () => codeEditor.revertDocument();
  }
  if (canCreateCheckpoint.value) return () => codeEditor.createCheckpoint();
  return null;
});

const getAppIcon = (name) => iconStore.getAppIcon(name);
const toggleDetailsPane = () => { panes.showDetailsPane = !panes.showDetailsPane; };
const saveActive = async () => {
  try {
    await codeEditor.saveDocument();
  } catch (error) {
    console.error(error);
  }
};

const showFileMenu = (event) => menu.showCodeEditorMenu(event, [
  { id: 'save', label: 'Save', icon: 'circle-check', shortcut: 'save', disabled: !codeEditor.activeDocument?.dirty, action: saveActive },
  { id: 'save-all', label: 'Save All', icon: 'circle-check', shortcut: 'saveAll', action: codeEditor.saveAll },
  {
    id: 'revert',
    label: 'Revert File',
    icon: 'revert',
    disabled: !codeEditor.activeDocument?.dirty
      && !codeEditor.activeDocument?.externalChanged
      && !CODE_FILE_RESTORE_STATES.has(codeEditor.activeDocument?.asset?.file_status),
    action: codeEditor.revertDocument,
  },
  { id: 'divider-1', divider: true },
  { id: 'view-in-project', label: 'View in project', icon: 'folder', disabled: !codeEditor.activeDocument, action: codeEditor.viewInProject },
  { id: 'view-in-explorer', label: showLabel.value, icon: 'folder-arrow-up-right', action: codeEditor.revealInExplorer },
  { id: 'edit-externally', label: 'Edit externally', icon: 'launch', action: codeEditor.editExternally },
], { anchor: true, position: 'bottom' });

const showEditMenu = (event) => menu.showCodeEditorMenu(event, [
  { id: 'undo', label: 'Undo', icon: 'undo', shortcut: 'undo', disabled: !codeEditor.canUndo, action: () => window.dispatchEvent(new CustomEvent('code-editor-command', { detail: 'undo' })) },
  { id: 'redo', label: 'Redo', icon: 'revert', shortcut: 'redo', disabled: !codeEditor.canRedo, action: () => window.dispatchEvent(new CustomEvent('code-editor-command', { detail: 'redo' })) },
  { id: 'divider-1', divider: true },
  { id: 'find', label: 'Find', icon: 'file-search', shortcut: 'find', action: codeEditor.showFind },
], { anchor: true, position: 'bottom' });

const showViewMenu = (event) => menu.showCodeEditorMenu(event, [
  ...(canViewCheckpoints.value ? [
    { id: 'view-checkpoints', label: 'Checkpoints', icon: 'checkpoint-stone', action: codeEditor.viewCheckpoints },
    { id: 'view-chat', label: 'Chat', icon: 'console', action: codeEditor.viewChat },
  ] : []),
  {
    id: 'toggle-code-browser',
    label: codeEditor.explorerVisible ? 'Hide Browser' : 'Show Browser',
    icon: 'folder',
    shortcut: 'toggleCodeBrowser',
    action: () => { codeEditor.explorerVisible = !codeEditor.explorerVisible; },
  },
  {
    id: 'toggle-details',
    label: 'Details',
    icon: 'info',
    shortcut: 'toggleDetails',
    action: toggleDetailsPane,
  },
], { anchor: true, position: 'bottom' });

</script>

<style scoped>
.code-editor-toolbar {
  display: flex;
  align-items: center;
  min-height: 38px;
  padding: 0 .45rem;
  background-color: var(--surface-2);
  border-bottom-left-radius: var(--small-radius);
  border-bottom-right-radius: var(--small-radius);
}

.toolbar-divider {
  width: 1px;
  height: 18px;
  margin: 0 .35rem;
  background-color: var(--surface-4);
}

.toolbar-spacer {
  flex: 1;
}
</style>
