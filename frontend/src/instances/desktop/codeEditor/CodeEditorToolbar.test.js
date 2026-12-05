import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('./CodeEditorToolbar.vue', import.meta.url), 'utf8');
const fileMenu = source.slice(source.indexOf('const showFileMenu'), source.indexOf('const showEditMenu'));
const viewMenu = source.slice(source.indexOf('const showViewMenu'), source.indexOf('</script>'));

test('exposes selective checkpoint in the File menu', () => {
  assert.match(fileMenu, /id: 'divider-save'.*id: 'selective-checkpoint'.*codeEditor\.selectiveCheckpoint.*select-stone.*disabled: !documentState\.value\.modified.*action: compareLatestCheckpoint/s);
  assert.match(source, /const SHOW_DIFF_AGAINST = false/);
  assert.match(fileMenu, /SHOW_DIFF_AGAINST.*id: 'diff-against'.*action: compareAgainstCheckpoint/s);
  assert.match(source, /const compareAgainstCheckpoint = \(\) => compareCheckpoint\(CODE_COMPARISON_AGAINST\)/);
  assert.doesNotMatch(viewMenu, /compareLatestCheckpoint|compareAgainstCheckpoint/);
  assert.match(viewMenu, /id: 'view-checkpoints'/);
});

test('places explorer on the left and file state before the collapse action', () => {
  const template = source.slice(0, source.indexOf('<script setup>'));
  assert.match(template, /getAppIcon\('folder'\).*codeEditor\.toggleExplorer/s);
  assert.match(template, /codeEditor\.viewCheckpoints.*codeEditor\.viewChat.*fileState\.icon.*toggleDetailsPane/s);
});

test('exposes collapse all in the View menu', () => {
  assert.match(
    viewMenu,
    /id: 'collapse-all'.*menus\.collapseAll.*collapse-up.*shortcut: 'collapseAll'.*runCommand\('collapseAll'\)/s,
  );
});
