<template>
  <div class="code-editor-toolbar">
    <ActionButton
      :icon="getAppIcon(fileState.icon)"
      :isInactive="!canViewCheckpoints"
      :buttonFunction="codeEditor.viewCheckpoints"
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
      :icon="panes.showDetailsPane ? getAppIcon('collapse-right') : getAppIcon('collapse-left')"
      :buttonFunction="toggleDetailsPane"
      v-tooltip="{ text: panes.showDetailsPane ? 'Hide details' : 'Show details', shortcut: 'toggleDetails' }"
    />
  </div>
</template>

<script setup>
import { computed } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { usePaneStore } from '@/stores/panes';
import { useRevealLabel } from '@/composables/useRevealLabel';

const codeEditor = useCodeEditorStore();
const iconStore = useIconStore();
const menu = useMenu();
const panes = usePaneStore();
const { showLabel } = useRevealLabel();

const canViewCheckpoints = computed(() => {
  const asset = codeEditor.activeDocument?.asset;
  return !!asset?.id && asset.type !== 'untracked_asset';
});

const fileState = computed(() => {
  const asset = codeEditor.activeDocument?.asset;
  if (!asset) return { icon: 'checkpoint-stone', label: 'Checkpoint state unavailable' };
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
  { id: 'revert', label: 'Revert File', icon: 'revert', disabled: !codeEditor.activeDocument?.dirty, action: codeEditor.revertDocument },
  { id: 'divider-1', divider: true },
  { id: 'view-in-project', label: 'View in project', icon: 'folder', disabled: !codeEditor.activeDocument, action: codeEditor.viewInProject },
  { id: 'view-in-explorer', label: showLabel.value, icon: 'folder-arrow-up-right', action: codeEditor.revealInExplorer },
  { id: 'edit-externally', label: 'Edit externally', icon: 'launch', action: codeEditor.editExternally },
], { anchor: true, position: 'bottom' });

const showEditMenu = (event) => menu.showCodeEditorMenu(event, [
  { id: 'undo', label: 'Undo', icon: 'undo', shortcut: 'undo', action: () => window.dispatchEvent(new CustomEvent('code-editor-command', { detail: 'undo' })) },
  { id: 'redo', label: 'Redo', icon: 'revert', shortcut: 'redo', action: () => window.dispatchEvent(new CustomEvent('code-editor-command', { detail: 'redo' })) },
  { id: 'divider-1', divider: true },
  { id: 'find', label: 'Find', icon: 'file-search', shortcut: 'find', action: codeEditor.showFind },
], { anchor: true, position: 'bottom' });

const showViewMenu = (event) => menu.showCodeEditorMenu(event, [
  {
    id: 'toggle-code-browser',
    label: codeEditor.explorerVisible ? 'Hide Code Browser' : 'Show Code Browser',
    icon: 'folder',
    shortcut: 'toggleCodeBrowser',
    action: () => { codeEditor.explorerVisible = !codeEditor.explorerVisible; },
  },
  {
    id: 'toggle-details',
    label: panes.showDetailsPane ? 'Hide Details' : 'Show Details',
    icon: panes.showDetailsPane ? 'collapse-right' : 'collapse-left',
    shortcut: 'toggleDetails',
    action: toggleDetailsPane,
  },
  { id: 'divider-1', divider: true },
  { id: 'view-checkpoints', label: 'View checkpoints/history', icon: 'checkpoint-stone', disabled: !canViewCheckpoints.value, action: codeEditor.viewCheckpoints },
], { anchor: true, position: 'bottom' });

</script>

<style scoped>
.code-editor-toolbar {
  display: flex;
  align-items: center;
  min-height: 38px;
  padding: 0 .45rem;
  background-color: var(--surface-2);
  /* border-radius: var(--small-radius); */
  border-bottom-left-radius: var(--small-radius);
  border-bottom-right-radius: var(--small-radius);
  /* outline: var(--transparent-line); */
  /* outline-offset: -1px; */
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
