<template>
  <div class="code-diff-shell">
    <div class="diff-controls">
      <div class="diff-actions">
        <ActionButton v-if="stageable && hunks.length" class="checkpoint-action" :label="$t('codeEditor.checkpointAll')" :showLabel="true"
          :icon="icons.getAppIcon('plus-stone')" :useAlert="true" :noFilter="true"
          :buttonFunction="checkpointAllChanges" v-tooltip="$t('codeEditor.checkpointAll')" />
        <ActionButton v-if="stageable && hunks.length" class="checkpoint-action"
          :label="$t('codeEditor.checkpointSelectedChanges')" :showLabel="true"
          :icon="icons.getAppIcon('select-stone')" :useAlert="true" :noFilter="true"
          :isDisabled="!selectedHunks.size" :buttonFunction="checkpointSelectedChanges"
          v-tooltip="$t('codeEditor.checkpointSelectedChanges')" />
      </div>
      <div class="diff-selector-slot">
        <DropDownBox v-if="showCheckpointSelector" class="diff-side-selector" :items="checkpointOptions"
          :selectedItem="comparison.modified.id" :onSelect="selectCheckpoint" searchable
          :fullWidth="false" :searchPlaceholder="$t('codeEditor.checkpoints')">
          <template #item="{ item }">
            <div class="checkpoint-option" v-tooltip="item.name">
              <span class="checkpoint-option-message">{{ item.name }}</span>
              <span class="checkpoint-option-date">{{ item.formattedDate }}</span>
            </div>
          </template>
        </DropDownBox>
      </div>
      <div class="diff-close-action">
        <ActionButton :label="$t('codeEditor.close')" :showLabel="true" :icon="icons.getAppIcon('close')"
          :buttonFunction="closeCompare" />
      </div>
    </div>

    <div class="diff-body">
      <div ref="diffRoot" class="code-diff-editor"></div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import * as monaco from 'monaco-editor/editor/editor.api';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import { CODE_COMPARISON_AGAINST, useCodeEditorStore } from '@/stores/codeEditor';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { applyClusttaMonacoTheme, clusttaMonacoScrollbar } from '@/lib/monacoTheme';
import { buildSelectedChangeContent, reverseLineChanges } from '@/lib/codeDiff';
import { canCreateCheckpointForItem } from '@/lib/permissions';
import utils from '@/services/utils';

const codeEditor = useCodeEditorStore();
const icons = useIconStore();
const notificationStore = useNotificationStore();
const { locale, t } = useI18n();
const diffRoot = ref(null);
const hunks = ref([]);
const selectedHunks = ref(new Set());
let diffEditor = null;
let diffSubscription = null;
let hunkMouseSubscription = null;
let originalHunkDecorationIds = [];
let modifiedHunkDecorationIds = [];
let originalModel = null;
let modifiedModel = null;
let themeObserver = null;
let modifiedLayoutSubscription = null;

const comparison = computed(() => codeEditor.comparison);
const showCheckpointSelector = computed(() => (
  comparison.value?.mode === CODE_COMPARISON_AGAINST
));
const checkpointOptions = computed(() => {
  if (!comparison.value) return [];
  return comparison.value.checkpoints.map((checkpoint) => ({
    id: checkpoint.id,
    name: checkpoint.comment || t('components.dependencyGraph.noMessage'),
    selectionValue: checkpoint.id,
    formattedDate: utils.formatDate(checkpoint.created_at, locale.value),
    searchText: `${checkpoint.comment || ''} ${checkpoint.created_at}`,
  }));
});
const stageable = computed(() => (
  !!comparison.value
  && canCreateCheckpointForItem(codeEditor.activeDocument?.asset)
));

const hunkAnchorLine = (hunk, side = 'original') => {
  const isOriginal = side === 'original';
  const lineNumber = Math.max(
    1,
    (isOriginal ? hunk.originalStartLineNumber : hunk.modifiedStartLineNumber)
      || (isOriginal ? hunk.originalEndLineNumber : hunk.modifiedEndLineNumber)
      || 1,
  );
  const model = isOriginal ? originalModel : modifiedModel;
  return Math.min(lineNumber, model?.getLineCount() || lineNumber);
};

const clearHunkDecorations = () => {
  if (!diffEditor) return;
  originalHunkDecorationIds = diffEditor.getOriginalEditor().deltaDecorations(
    originalHunkDecorationIds,
    [],
  );
  modifiedHunkDecorationIds = diffEditor.getModifiedEditor().deltaDecorations(
    modifiedHunkDecorationIds,
    [],
  );
};

const updateHunkDecorations = () => {
  if (!diffEditor || !stageable.value) {
    clearHunkDecorations();
    return;
  }
  const decorationsFor = (side) => hunks.value.map((hunk) => ({
    range: new monaco.Range(
      hunkAnchorLine(hunk, side),
      1,
      hunkAnchorLine(hunk, side),
      1,
    ),
    options: {
      glyphMarginClassName: selectedHunks.value.has(hunk.index)
        ? 'code-diff-hunk-checkbox code-diff-hunk-checkbox-selected'
        : 'code-diff-hunk-checkbox',
      glyphMarginHoverMessage: { value: hunk.label },
    },
  }));
  originalHunkDecorationIds = diffEditor.getOriginalEditor().deltaDecorations(
    originalHunkDecorationIds,
    decorationsFor('original'),
  );
  modifiedHunkDecorationIds = diffEditor.getModifiedEditor().deltaDecorations(
    modifiedHunkDecorationIds,
    decorationsFor('modified'),
  );
};

const disposeModels = () => {
  clearHunkDecorations();
  originalModel?.dispose();
  modifiedModel?.dispose();
  originalModel = null;
  modifiedModel = null;
};

const comparisonContent = () => {
  const document = codeEditor.activeDocument;
  if (comparison.value) {
    return {
      original: comparison.value.original.content,
      modified: comparison.value.modified.content,
    };
  }
  return {
    original: document?.content || '',
    modified: document?.externalContent || '',
  };
};

const updateHunks = () => {
  const changes = diffEditor?.getLineChanges() || [];
  hunks.value = changes.map((change, index) => {
    const start = change.originalStartLineNumber || change.modifiedStartLineNumber;
    const end = change.originalEndLineNumber || start;
    return {
      ...change,
      index,
      label: start === end
        ? t('codeEditor.changedLine', { line: start })
        : t('codeEditor.changedLines', { start, end }),
    };
  });
  selectedHunks.value = new Set(
    [...selectedHunks.value].filter((index) => index < hunks.value.length),
  );
  updateHunkDecorations();
};

const updateModels = () => {
  const document = codeEditor.activeDocument;
  if (!document || !diffEditor) return;
  disposeModels();
  const language = document.classification.language_id || 'plaintext';
  const content = comparisonContent();
  originalModel = monaco.editor.createModel(content.original, language);
  modifiedModel = monaco.editor.createModel(content.modified, language);
  diffEditor.setModel({ original: originalModel, modified: modifiedModel });
  selectedHunks.value = new Set();
};

const selectCheckpoint = async (id) => {
  try {
    await codeEditor.setCheckpointComparison(id);
  } catch (error) {
    notificationStore.errorNotification(t('codeEditor.compareFailed'), error);
  }
};

const setHunkSelected = (index, selected) => {
  const nextSelection = new Set(selectedHunks.value);
  if (selected) nextSelection.add(index);
  else nextSelection.delete(index);
  selectedHunks.value = nextSelection;
  updateHunkDecorations();
};

const toggleHunkFromGlyphMargin = (event, side) => {
  if (event.target.type !== monaco.editor.MouseTargetType.GUTTER_GLYPH_MARGIN) return;
  if (!event.target.element?.closest('.code-diff-hunk-checkbox')) return;
  const lineNumber = event.target.position?.lineNumber;
  const hunk = hunks.value.find((item) => hunkAnchorLine(item, side) === lineNumber);
  if (!hunk) return;
  event.event.preventDefault();
  event.event.stopPropagation();
  setHunkSelected(hunk.index, !selectedHunks.value.has(hunk.index));
};

const checkpointAllChanges = () => {
  codeEditor.createCheckpointFromContent(
    comparisonContent().original,
    comparison.value.original.contentIdentity,
  );
};

const checkpointSelectedChanges = () => {
  if (!selectedHunks.value.size) return;
  const content = comparisonContent();
  const stagedContent = buildSelectedChangeContent({
    changes: reverseLineChanges(hunks.value),
    modifiedContent: content.original,
    originalContent: content.modified,
    selectedIndexes: selectedHunks.value,
    lineEnding: codeEditor.activeDocument?.classification.line_ending || 'LF',
  });
  codeEditor.createCheckpointFromContent(
    stagedContent,
    comparison.value.original.contentIdentity,
  );
};

const closeCompare = () => codeEditor.hideExternalCompare();

watch(() => [
  codeEditor.activePath,
  codeEditor.activeDocument?.externalContent,
  comparison.value?.original.content,
  comparison.value?.modified.content,
], updateModels);

onMounted(() => {
  diffEditor = monaco.editor.createDiffEditor(diffRoot.value, {
    automaticLayout: true,
    enableSplitViewResizing: false,
    glyphMargin: true,
    originalEditable: false,
    readOnly: true,
    renderSideBySide: true,
    scrollbar: clusttaMonacoScrollbar,
    scrollBeyondLastLine: false,
    theme: 'clustta',
  });
  applyClusttaMonacoTheme(monaco);
  themeObserver = new MutationObserver(() => nextTick(() => applyClusttaMonacoTheme(monaco)));
  themeObserver.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['data-mode', 'data-tint', 'style'],
  });
  diffSubscription = diffEditor.onDidUpdateDiff(updateHunks);
  hunkMouseSubscription = [
    diffEditor.getOriginalEditor().onMouseDown((event) => (
      toggleHunkFromGlyphMargin(event, 'original')
    )),
    diffEditor.getModifiedEditor().onMouseDown((event) => (
      toggleHunkFromGlyphMargin(event, 'modified')
    )),
  ];
  modifiedLayoutSubscription = diffEditor.getModifiedEditor().onDidLayoutChange(() => {
    const isInline = !diffRoot.value?.querySelector('.monaco-diff-editor.side-by-side');
    const modifiedEditor = diffEditor?.getModifiedEditor();
    if (isInline && !modifiedEditor?.getOption(monaco.editor.EditorOption.glyphMargin)) {
      modifiedEditor.updateOptions({ glyphMargin: true });
    }
  });
  diffEditor.getModifiedEditor().updateOptions({ glyphMargin: true });
  updateModels();
});

onBeforeUnmount(() => {
  themeObserver?.disconnect();
  diffSubscription?.dispose();
  hunkMouseSubscription?.forEach((subscription) => subscription.dispose());
  modifiedLayoutSubscription?.dispose();
  clearHunkDecorations();
  diffEditor?.dispose();
  disposeModels();
});
</script>

<style scoped>
.code-diff-shell {
  container-type: inline-size;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}

.diff-controls {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(200px, 320px) minmax(0, 1fr);
  align-items: center;
  gap: .5rem;
  min-height: 44px;
  padding: .3rem .75rem;
  background-color: var(--surface-2);
  box-sizing: border-box;
}

.diff-actions {
  display: flex;
  align-items: center;
  gap: .5rem;
  justify-self: start;
}

.diff-selector-slot {
  width: 100%;
  min-width: 0;
}

.diff-side-selector {
  width: 100%;
}

.diff-close-action {
  display: flex;
  align-items: center;
  justify-self: end;
}

.checkpoint-option {
  display: flex;
  flex-direction: column;
  gap: .25rem;
  width: 100%;
  min-width: 0;
  padding: .5rem;
  box-sizing: border-box;
}

.checkpoint-option-message,
.checkpoint-option-date {
  overflow: hidden;
  color: var(--text-muted);
  font-family: var(--font-family-interface);
  font-weight: 400;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.checkpoint-option-message {
  font-size: 14px;
}

.checkpoint-option-date {
  font-size: 12px;
}

.diff-body {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
  padding: .35rem;
  background-color: var(--surface-2);
  box-sizing: border-box;
}

.code-diff-editor {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  border-radius: var(--small-radius);
}

.code-diff-editor :deep(.monaco-diff-editor.side-by-side .editor.original) {
  left: 0 !important;
  width: calc(50% - .25rem) !important;
  overflow: hidden;
  border: 1px solid var(--surface-4) !important;
  border-radius: var(--large-radius);
  box-shadow: none !important;
  box-sizing: border-box;
}

.code-diff-editor :deep(.monaco-diff-editor.side-by-side .editor.modified) {
  left: calc(50% + .25rem) !important;
  width: calc(50% - .25rem) !important;
  overflow: hidden;
  border: 1px solid var(--surface-4) !important;
  border-radius: var(--large-radius);
  box-shadow: none !important;
  box-sizing: border-box;
}

.code-diff-editor :deep(.monaco-scrollable-element > .scrollbar > .slider) {
  border-radius: var(--large-radius);
}

.code-diff-editor :deep(.monaco-scrollable-element > .scrollbar.vertical) {
  right: 2px !important;
}

.code-diff-editor :deep(.monaco-scrollable-element > .scrollbar.horizontal) {
  bottom: 2px !important;
}

.code-diff-editor :deep(.monaco-editor .glyph-margin) {
  border-right: 1px solid var(--surface-4);
  background-color: var(--surface-2);
  box-sizing: border-box;
}

.code-diff-editor :deep(.monaco-diff-editor.side-by-side .editor.modified .code-diff-hunk-checkbox) {
  display: none;
}

.code-diff-editor :deep(.code-diff-hunk-checkbox) {
  cursor: pointer;
  z-index: 2;
}

.code-diff-editor :deep(.code-diff-hunk-checkbox::before) {
  position: absolute;
  top: 50%;
  left: 50%;
  width: 15px;
  height: 15px;
  border: 1.5px solid var(--border-strong);
  border-radius: var(--tiny-radius);
  background-color: var(--surface-1);
  box-sizing: border-box;
  content: '';
  transform: translate(-50%, -50%);
  transition: all .2s ease-in-out;
}

.code-diff-editor :deep(.code-diff-hunk-checkbox:hover::before) {
  border-color: var(--accent);
}

.code-diff-editor :deep(.code-diff-hunk-checkbox-selected::before) {
  border-color: var(--accent);
  background-color: var(--accent);
}

.code-diff-editor :deep(.code-diff-hunk-checkbox-selected::after) {
  position: absolute;
  top: 50%;
  left: 50%;
  width: 5px;
  height: 9px;
  margin-top: -1px;
  border: solid var(--accent-fg);
  border-width: 0 2px 2px 0;
  border-bottom-right-radius: var(--tiny-radius);
  content: '';
  transform: translate(-50%, -50%) rotate(45deg);
}

@container (max-width: 900px) {
  .checkpoint-action :deep(.button-label) {
    display: none;
  }
}
</style>
