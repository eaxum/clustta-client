<template>
  <div ref="diffRoot" class="code-diff-editor"></div>
</template>

<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue';
import * as monaco from 'monaco-editor/editor/editor.api';
import { useCodeEditorStore } from '@/stores/codeEditor';

const codeEditor = useCodeEditorStore();
const diffRoot = ref(null);
let diffEditor = null;
let originalModel = null;
let modifiedModel = null;

const disposeModels = () => {
  originalModel?.dispose();
  modifiedModel?.dispose();
  originalModel = null;
  modifiedModel = null;
};

const updateModels = () => {
  const document = codeEditor.activeDocument;
  if (!document || !diffEditor) return;
  disposeModels();
  const language = document.classification.language_id || 'plaintext';
  originalModel = monaco.editor.createModel(document.externalContent || '', language);
  modifiedModel = monaco.editor.createModel(document.content, language);
  diffEditor.setModel({ original: originalModel, modified: modifiedModel });
};

watch(() => [codeEditor.activePath, codeEditor.activeDocument?.externalContent], updateModels);

onMounted(() => {
  diffEditor = monaco.editor.createDiffEditor(diffRoot.value, {
    automaticLayout: true,
    originalEditable: false,
    readOnly: true,
    renderSideBySide: true,
    scrollBeyondLastLine: false,
  });
  updateModels();
});

onBeforeUnmount(() => {
  diffEditor?.dispose();
  disposeModels();
});
</script>

<style scoped>
.code-diff-editor {
  width: 100%;
  height: 100%;
  min-height: 0;
}
</style>
