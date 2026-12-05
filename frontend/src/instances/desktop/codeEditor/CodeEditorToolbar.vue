<template>
  <div class="code-editor-toolbar">
    <ActionButton
      :icon="getAppIcon('folder')"
      :isActive="codeEditor.explorerVisible"
      :buttonFunction="codeEditor.toggleExplorer"
      v-tooltip="{ text: codeEditor.explorerVisible ? $t('codeEditor.hideBrowser') : $t('codeEditor.showBrowser'), shortcut: 'toggleCodeBrowser' }"
    />
    <div class="toolbar-divider"></div>
    <ActionButton :label="$t('codeEditor.file')" :showLabel="true" :showIcon="false" @click="showFileMenu" />
    <ActionButton :label="$t('codeEditor.edit')" :showLabel="true" :showIcon="false" @click="showEditMenu" />
    <ActionButton :label="$t('codeEditor.script')" :showLabel="true" :showIcon="false" @click="showScriptMenu" />
    <ActionButton :label="$t('codeEditor.view')" :showLabel="true" :showIcon="false" @click="showViewMenu" />
    <div class="toolbar-spacer"></div>
    <div class="toolbar-actions">
      <ActionButton
        v-if="canViewCheckpoints"
        :icon="getAppIcon('checkpoint-stone')"
        :buttonFunction="codeEditor.viewCheckpoints"
        v-tooltip="$t('codeEditor.checkpoints')"
      />
      <ActionButton
        :icon="getAppIcon('console')"
        :buttonFunction="codeEditor.viewChat"
        v-tooltip="$t('codeEditor.chat')"
      />
      <ActionButton
        :icon="getAppIcon(fileState.icon)"
        :isInactive="!fileStateAction"
        :buttonFunction="fileStateAction"
        :useAlert="fileState.alert"
        :useDanger="fileState.danger"
        :noFilter="fileState.noFilter"
        v-tooltip="fileState.label"
      />
      <ActionButton
        :icon="panes.showDetailsPane ? getAppIcon('collapse-right') : getAppIcon('collapse-left')"
        :buttonFunction="toggleDetailsPane"
        v-tooltip="{ text: panes.showDetailsPane ? $t('codeEditor.hideDetails') : $t('codeEditor.showDetails'), shortcut: 'toggleDetails' }"
      />
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import {
  CODE_COMPARISON_AGAINST,
  CODE_COMPARISON_LATEST,
  CODE_FILE_RESTORE_STATES,
  useCodeEditorStore,
} from '@/stores/codeEditor';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { usePaneStore } from '@/stores/panes';
import { useNotificationStore } from '@/stores/notifications';
import { useRevealLabel } from '@/composables/useRevealLabel';
import { useCodeEditorController } from '@/composables/useCodeEditorController';
import { useI18n } from 'vue-i18n';

const codeEditor = useCodeEditorStore();
const iconStore = useIconStore();
const menu = useMenu();
const panes = usePaneStore();
const notificationStore = useNotificationStore();
const { showLabel } = useRevealLabel();
const editorController = useCodeEditorController();
const { t } = useI18n();
const documentState = computed(() => codeEditor.activeDocumentState);
const canViewCheckpoints = computed(() => documentState.value.canViewAssetPanes);
const SHOW_DIFF_AGAINST = false;

const fileState = computed(() => {
  const states = {
    missing: { icon: 'alert', label: t('codeEditor.fileMissing'), danger: true, noFilter: true },
    untracked: { icon: 'plus-stone', label: t('codeEditor.notCheckpointed'), danger: true, noFilter: true },
    modified: { icon: 'plus-stone', label: t('codeEditor.fileHasChanges'), alert: true, noFilter: true },
    normal: { icon: 'circle-check-go', label: t('codeEditor.latestCheckpoint'), noFilter: true },
    outdated: { icon: 'circle-check', label: t('codeEditor.fileOutdated'), alert: true, noFilter: true },
    unavailable: { icon: 'checkpoint-stone', label: t('codeEditor.checkpointStateUnavailable') },
  };
  if (documentState.value.missing && documentState.value.canFetch) {
    return { icon: 'fetch', label: t('codeEditor.fileMissingRestore') };
  }
  return states[documentState.value.kind] || states.unavailable;
});

const fileStateAction = computed(() => {
  if (!documentState.value.primaryAction) return null;
  return () => codeEditor.runPrimaryDocumentAction();
});

const getAppIcon = (name) => iconStore.getAppIcon(name);
const toggleDetailsPane = codeEditor.toggleDetailsPane;
const saveActive = async () => {
  try {
    await codeEditor.saveDocument();
  } catch (error) {
    console.error(error);
  }
};
const openFind = () => {
  if (!editorController.openFind()) codeEditor.showFind();
};

const showFileMenu = (event) => menu.showCommandMenu(event, [
  { id: 'save', label: t('codeEditor.save'), icon: 'circle-check', shortcut: 'save', disabled: !codeEditor.activeDocument?.dirty, action: saveActive },
  { id: 'save-all', label: t('codeEditor.saveAll'), icon: 'circle-check', shortcut: 'saveAll', action: codeEditor.saveAll },
  ...(canViewCheckpoints.value ? [
    { id: 'divider-save', divider: true },
    {
      id: 'selective-checkpoint',
      label: t('codeEditor.selectiveCheckpoint'),
      icon: 'select-stone',
      noFilter: true,
      useAlert: true,
      disabled: !documentState.value.modified,
      action: compareLatestCheckpoint,
    },
    ...(SHOW_DIFF_AGAINST ? [{
      id: 'diff-against',
      label: t('codeEditor.diffAgainst'),
      icon: 'checkpoint-stone',
      action: compareAgainstCheckpoint,
    }] : []),
  ] : []),
  {
    id: 'revert',
    label: t('codeEditor.revertFile'),
    icon: 'revert',
    confirmInline: true,
    noFilter: true,
    useAlert: true,
    disabled: !codeEditor.activeDocument?.dirty
      && !codeEditor.activeDocument?.externalChanged
      && !CODE_FILE_RESTORE_STATES.has(codeEditor.activeDocument?.asset?.file_status),
    action: codeEditor.revertDocument,
  },
  { id: 'divider-1', divider: true },
  { id: 'view-in-project', label: t('codeEditor.viewInProject'), icon: 'folder', disabled: !codeEditor.activeDocument, action: codeEditor.viewInProject },
  { id: 'view-in-explorer', label: showLabel.value, icon: 'folder-arrow-up-right', action: codeEditor.revealInExplorer },
  { id: 'edit-externally', label: t('codeEditor.editExternally'), icon: 'launch', action: codeEditor.editExternally },
], { anchor: true, position: 'bottom' });

const showEditMenu = (event) => menu.showCommandMenu(event, [
  { id: 'undo', label: t('codeEditor.undo'), icon: 'undo', shortcut: 'undo', disabled: !codeEditor.canUndo, action: () => editorController.runCommand('undo') },
  { id: 'redo', label: t('codeEditor.redo'), icon: 'revert', shortcut: 'redo', disabled: !codeEditor.canRedo, action: () => editorController.runCommand('redo') },
  { id: 'divider-1', divider: true },
  { id: 'find', label: t('codeEditor.find'), icon: 'file-search', shortcut: 'find', action: openFind },
], { anchor: true, position: 'bottom' });

const openChat = () => {
  panes.showDetailsPane = true;
  panes.setPaneVisibility('console', true);
};

const compareCheckpoint = async (mode) => {
  try {
    await codeEditor.openCheckpointComparison(mode);
  } catch (error) {
    notificationStore.errorNotification(t('codeEditor.compareFailed'), error);
  }
};
const compareLatestCheckpoint = () => compareCheckpoint(CODE_COMPARISON_LATEST);
const compareAgainstCheckpoint = () => compareCheckpoint(CODE_COMPARISON_AGAINST);

const showScriptMenu = (event) => menu.showCommandMenu(event, [
  { id: 'run', label: t('codeEditor.run'), icon: 'play-pause' },
  { id: 'create-hook', label: t('codeEditor.createHook'), icon: 'hook' },
  { id: 'add-to-chat', label: t('codeEditor.addToChat'), icon: 'console', action: openChat },
  { id: 'script-settings', label: t('codeEditor.settings'), icon: 'settings' },
], { anchor: true, position: 'bottom' });

const showViewMenu = (event) => menu.showCommandMenu(event, [
  {
    id: 'collapse-all',
    label: t('menus.collapseAll'),
    icon: 'collapse-up',
    shortcut: 'collapseAll',
    action: () => editorController.runCommand('collapseAll'),
  },
  { id: 'divider-collapse', divider: true },
  ...(canViewCheckpoints.value ? [
    { id: 'view-checkpoints', label: t('codeEditor.checkpoints'), icon: 'checkpoint-stone', action: codeEditor.viewCheckpoints },
  ] : []),
  { id: 'view-chat', label: t('codeEditor.chat'), icon: 'console', action: codeEditor.viewChat },
  {
    id: 'toggle-code-browser',
    label: codeEditor.explorerVisible ? t('codeEditor.hideBrowser') : t('codeEditor.showBrowser'),
    icon: 'folder',
    shortcut: 'toggleCodeBrowser',
    action: codeEditor.toggleExplorer,
  },
  {
    id: 'toggle-details',
    label: t('codeEditor.details'),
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

.toolbar-actions {
  display: flex;
  align-items: center;
  gap: .35rem;
}
</style>
