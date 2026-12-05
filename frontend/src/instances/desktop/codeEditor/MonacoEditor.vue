<template>
  <div ref="editorRoot" class="monaco-editor-root" @contextmenu.prevent="showEditorMenu"></div>
</template>

<script setup>
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import * as monaco from 'monaco-editor/editor/editor.api';
import EditorWorker from 'monaco-editor/editor/editor.worker?worker';
import '../../../../node_modules/monaco-editor/esm/vs/base/browser/ui/codicons/codicon/codicon.css';
import 'monaco-editor/editor/contrib/folding/browser/folding';
import 'monaco-editor/languages/definitions/bat/register';
import 'monaco-editor/languages/definitions/cpp/register';
import 'monaco-editor/languages/definitions/csharp/register';
import 'monaco-editor/languages/definitions/css/register';
import 'monaco-editor/languages/definitions/dockerfile/register';
import 'monaco-editor/languages/definitions/go/register';
import 'monaco-editor/languages/definitions/html/register';
import 'monaco-editor/languages/definitions/ini/register';
import 'monaco-editor/languages/definitions/java/register';
import 'monaco-editor/languages/definitions/javascript/register';
import 'monaco-editor/languages/definitions/less/register';
import 'monaco-editor/languages/definitions/lua/register';
import 'monaco-editor/languages/definitions/markdown/register';
import 'monaco-editor/languages/definitions/powershell/register';
import 'monaco-editor/languages/definitions/python/register';
import 'monaco-editor/languages/definitions/rust/register';
import 'monaco-editor/languages/definitions/scss/register';
import 'monaco-editor/languages/definitions/shell/register';
import 'monaco-editor/languages/definitions/typescript/register';
import 'monaco-editor/languages/definitions/xml/register';
import 'monaco-editor/languages/definitions/yaml/register';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useSettingsStore } from '@/stores/settings';
import { useMenu } from '@/stores/menu';
import { useCodeEditorController } from '@/composables/useCodeEditorController';
import { applyClusttaMonacoTheme, clusttaMonacoScrollbar } from '@/lib/monacoTheme';
import { getCodeEditorModel, setCodeEditorModel } from '@/lib/codeEditorModels';
import { codePathsMatch } from '@/lib/codeEditorPaths';
import { useI18n } from 'vue-i18n';

const codeEditor = useCodeEditorStore();
const settings = useSettingsStore();
const menu = useMenu();
const editorController = useCodeEditorController();
const { t } = useI18n();
const editorRoot = ref(null);
let editor = null;
let model = null;
let changeSubscription = null;
let cursorSubscription = null;
let themeObserver = null;
let findMatches = [];
let findIndex = -1;
let applyingDocumentContent = false;

const updateHistoryState = () => {
  codeEditor.setEditorHistoryState(model?.canUndo() || false, model?.canRedo() || false);
};

self.MonacoEnvironment = {
  getWorker() {
    return new EditorWorker();
  },
};

const saveViewState = (path) => {
  if (!path || !editor || !model) return;
  const document = codeEditor.documents.find((item) => codePathsMatch(item.path, path));
  if (document) document.viewState = editor.saveViewState();
};

const applyEditorPreferences = () => {
  const preferences = settings.codeEditorPreferences;
  editor?.updateOptions({
    fontSize: preferences.fontSize,
    wordWrap: preferences.wordWrap,
  });
  model?.updateOptions({
    insertSpaces: preferences.insertSpaces,
    tabSize: preferences.tabSize,
  });
};

const createModel = (_path, previousPath) => {
  const document = codeEditor.activeDocument;
  if (!document || !editor) return;
  saveViewState(previousPath);
  changeSubscription?.dispose();
  cursorSubscription?.dispose();
  model = getCodeEditorModel(document.path);
  if (!model) {
    model = setCodeEditorModel(document.path, monaco.editor.createModel(
      document.content,
      document.classification.language_id || 'plaintext',
      monaco.Uri.file(document.path),
    ));
  } else {
    monaco.editor.setModelLanguage(model, document.classification.language_id || 'plaintext');
  }
  editor.setModel(model);
  if (document.classification.line_ending === 'CRLF') {
    model.setEOL(monaco.editor.EndOfLineSequence.CRLF);
  }
  editor.updateOptions({ readOnly: !document.classification.editable });
  applyEditorPreferences();
  if (document.viewState) editor.restoreViewState(document.viewState);
  changeSubscription = model.onDidChangeContent(() => {
    if (!applyingDocumentContent) codeEditor.updateContent(model.getValue());
    updateHistoryState();
    if (codeEditor.findVisible) runFind('search', codeEditor.findQuery);
  });
  cursorSubscription = editor.onDidChangeCursorPosition(({ position }) => {
    codeEditor.setEditorPosition(position.lineNumber, position.column);
  });
  syncDocumentContent();
  const position = editor.getPosition();
  if (position) codeEditor.setEditorPosition(position.lineNumber, position.column);
  updateHistoryState();
  if (codeEditor.findVisible) runFind('search', codeEditor.findQuery);
};

const applyClusttaTheme = () => {
  if (!editor) return;
  applyClusttaMonacoTheme(monaco);
};

const syncDocumentContent = () => {
  const document = codeEditor.activeDocument;
  if (!document || !model || model.uri.fsPath !== monaco.Uri.file(document.path).fsPath) return;
  if (model.getValue() === document.content) return;
  const viewState = editor.saveViewState();
  applyingDocumentContent = true;
  try {
    model.setValue(document.content);
  } finally {
    applyingDocumentContent = false;
  }
  if (viewState) editor.restoreViewState(viewState);
  updateHistoryState();
};

const runCommand = (requestedCommand) => {
  const commands = {
    collapseAll: 'editor.foldAll',
    undo: 'undo',
    redo: 'redo',
  };
  const command = commands[requestedCommand];
  if (command) editor?.trigger('clustta', command, null);
};

const getSnapshot = () => {
  if (!editor || !model) return null;
  const selection = editor.getSelection();
  const position = editor.getPosition();
  return {
    cursor: position ? { line: position.lineNumber, column: position.column } : null,
    selection: selection ? {
      text: model.getValueInRange(selection),
      start_line: selection.startLineNumber,
      start_column: selection.startColumn,
      end_line: selection.endLineNumber,
      end_column: selection.endColumn,
    } : null,
  };
};

const applyAgentContent = (content, expectedRevision, expectedSession, originalContent) => {
  const document = codeEditor.activeDocument;
  if (!document || !editor || !model || getCodeEditorModel(document.path) !== model) {
    return { success: false, error: 'The active script is not available.' };
  }
  if (!document.classification.editable) {
    return { success: false, error: 'The active script is read-only.' };
  }
  if (document.revision !== expectedRevision || document.sessionId !== expectedSession
    || document.content !== originalContent || model.getValue() !== originalContent) {
    return { success: false, error: 'The script changed after the Agent read it.' };
  }
  if (model.getValue() === content) {
    return { success: true, path: document.path, revision: document.revision, dirty: document.dirty };
  }
  editor.pushUndoStop();
  const applied = editor.executeEdits('clustta-agent', [{ range: model.getFullModelRange(), text: content }]);
  editor.pushUndoStop();
  if (!applied) return { success: false, error: 'The script edit could not be applied.' };
  return { success: true, path: document.path, revision: document.revision, dirty: document.dirty };
};

const selectFindMatch = () => {
  if (!editor || findIndex < 0 || !findMatches[findIndex]) return;
  const range = findMatches[findIndex].range;
  editor.setSelection(range);
  editor.revealRangeInCenterIfOutsideViewport(range);
};

const rangesMatch = (firstRange, secondRange) => (
  firstRange?.startLineNumber === secondRange?.startLineNumber
  && firstRange?.startColumn === secondRange?.startColumn
  && firstRange?.endLineNumber === secondRange?.endLineNumber
  && firstRange?.endColumn === secondRange?.endColumn
);

const getSelectedText = () => {
  const selection = editor?.getSelection();
  if (!selection || selection.isEmpty()) return '';
  return model?.getValueInRange(selection) || '';
};

const runFind = (action, query = '') => {
  if (action === 'close') {
    findMatches = [];
    findIndex = -1;
    codeEditor.setFindResult(0, 0);
    editor?.focus();
    return;
  }
  if (!model || !query) {
    findMatches = [];
    findIndex = -1;
    codeEditor.setFindResult(0, 0);
    return;
  }
  if (action === 'search') {
    findMatches = model.findMatches(query, false, false, false, null, false);
    const selection = editor?.getSelection();
    const selectedMatchIndex = findMatches.findIndex(({ range }) => rangesMatch(range, selection));
    findIndex = selectedMatchIndex >= 0 ? selectedMatchIndex : (findMatches.length ? 0 : -1);
  } else if (action === 'previous' && findMatches.length) {
    findIndex = (findIndex - 1 + findMatches.length) % findMatches.length;
  } else if (action === 'next' && findMatches.length) {
    findIndex = (findIndex + 1) % findMatches.length;
  }
  codeEditor.setFindResult(findIndex + 1, findMatches.length);
  selectFindMatch();
};

const openFind = () => {
  const selectedText = getSelectedText();
  if (selectedText) codeEditor.findQuery = selectedText;
  codeEditor.showFind();
  if (codeEditor.findQuery) runFind('search', codeEditor.findQuery);
};

const selectNextInstance = () => {
  if (!editor || !model) return;
  let selection = editor.getSelection();
  let query = selection && !selection.isEmpty() ? model.getValueInRange(selection) : codeEditor.findQuery;

  if (!query) {
    const position = editor.getPosition();
    const word = position ? model.getWordAtPosition(position) : null;
    if (!word || !position) return;
    query = word.word;
    selection = new monaco.Selection(
      position.lineNumber,
      word.startColumn,
      position.lineNumber,
      word.endColumn,
    );
    editor.setSelection(selection);
    codeEditor.findQuery = query;
    findMatches = model.findMatches(query, false, false, false, null, false);
    findIndex = findMatches.findIndex(({ range }) => rangesMatch(range, selection));
    codeEditor.setFindResult(findIndex + 1, findMatches.length);
    return;
  }

  findMatches = model.findMatches(query, false, false, false, null, false);
  const currentIndex = findMatches.findIndex(({ range }) => rangesMatch(range, selection));
  if (currentIndex >= findMatches.length - 1) return;

  if (currentIndex >= 0) {
    findIndex = currentIndex + 1;
  } else {
    const selectionEnd = model.getOffsetAt(selection.getEndPosition());
    findIndex = findMatches.findIndex(({ range }) => model.getOffsetAt(range.getStartPosition()) >= selectionEnd);
    if (findIndex < 0) return;
  }

  codeEditor.findQuery = query;
  codeEditor.setFindResult(findIndex + 1, findMatches.length);
  selectFindMatch();
};

const runReplace = (action, query = '', replacement = '') => {
  if (!model || !query || codeEditor.activeDocument?.classification.read_only) return;
  if (action === 'replace') {
    if (findIndex < 0 || !findMatches[findIndex]) runFind('search', query);
    const match = findMatches[findIndex];
    if (!match) return;
    editor.executeEdits('clustta-replace', [{ range: match.range, text: replacement }]);
    runFind('search', query);
    return;
  }
  if (action !== 'replace-all') return;
  const matches = model.findMatches(query, false, false, false, null, false);
  if (!matches.length) return;
  editor.executeEdits('clustta-replace-all', matches.map(({ range }) => ({
    range,
    text: replacement,
  })));
  runFind('search', query);
};

const controller = { applyAgentContent, getSnapshot, openFind, runCommand, runFind, runReplace };

const showEditorMenu = (event) => menu.showCommandMenu(event, [
  { id: 'cut', label: t('common.cut'), icon: 'scissors', action: () => editor?.trigger('clustta', 'editor.action.clipboardCutAction', null) },
  { id: 'copy', label: t('common.copy'), icon: 'copy', action: () => editor?.trigger('clustta', 'editor.action.clipboardCopyAction', null) },
  { id: 'paste', label: t('common.paste'), icon: 'clipboard', action: () => editor?.trigger('clustta', 'editor.action.clipboardPasteAction', null) },
  { id: 'divider-1', divider: true },
  { id: 'find', label: t('codeEditor.find'), icon: 'file-search', action: openFind },
]);

watch(() => codeEditor.activePath, createModel);
watch(
  () => [codeEditor.activeDocument?.content, codeEditor.activeDocument?.content_identity],
  syncDocumentContent,
);
watch(() => settings.codeEditorPreferences, applyEditorPreferences, { deep: true });

onMounted(async () => {
  await settings.initializeCodeEditorPreferences();
  editor = monaco.editor.create(editorRoot.value, {
    automaticLayout: true,
    contextmenu: false,
    disableMonospaceOptimizations: true,
    fontFamily: 'JetBrains Mono, monospace',
    fontLigatures: false,
    folding: true,
    foldingStrategy: 'auto',
    showFoldingControls: 'mouseover',
    minimap: { enabled: false },
    padding: { top: 12 },
    scrollbar: clusttaMonacoScrollbar,
    scrollBeyondLastLine: false,
    theme: 'clustta',
  });
  applyClusttaTheme();
  themeObserver = new MutationObserver(() => nextTick(applyClusttaTheme));
  themeObserver.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ['data-mode', 'data-tint', 'style'],
  });
  editor.addAction({
    id: 'clustta-save-file',
    label: t('codeEditor.save'),
    keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyS],
    run: () => codeEditor.saveDocument(),
  });
  editor.addAction({
    id: 'clustta-find',
    label: t('codeEditor.find'),
    keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyF],
    run: openFind,
  });
  editor.addAction({
    id: 'clustta-select-next-instance',
    label: t('codeEditor.nextMatch'),
    keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyCode.KeyD],
    run: selectNextInstance,
  });
  editor.addAction({
    id: 'clustta-collapse-all',
    label: t('menus.collapseAll'),
    keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyMod.Shift | monaco.KeyCode.KeyH],
    run: () => runCommand('collapseAll'),
  });
  editor.addAction({
    id: 'clustta-save-all',
    label: t('codeEditor.saveAll'),
    keybindings: [monaco.KeyMod.CtrlCmd | monaco.KeyMod.Shift | monaco.KeyCode.KeyS],
    run: () => codeEditor.saveAll(),
  });
  createModel();
  document.fonts.ready.then(() => {
    monaco.editor.remeasureFonts();
    editor?.layout();
  });
  editorController.registerController(controller);
});

onBeforeUnmount(() => {
  editorController.unregisterController(controller);
  saveViewState(codeEditor.activePath);
  themeObserver?.disconnect();
  changeSubscription?.dispose();
  cursorSubscription?.dispose();
  editor?.dispose();
  codeEditor.setEditorHistoryState(false, false);
});
</script>

<style scoped>
.monaco-editor-root {
  width: 100%;
  height: 100%;
  overflow: hidden;
  background-color: var(--surface-1);
}

.monaco-editor-root :deep(.monaco-scrollable-element > .scrollbar > .slider) {
  border-radius: var(--large-radius);
}

.monaco-editor-root :deep(.monaco-scrollable-element > .scrollbar.vertical) {
  right: 2px !important;
}

.monaco-editor-root :deep(.monaco-scrollable-element > .scrollbar.horizontal) {
  bottom: 2px !important;
}
</style>
