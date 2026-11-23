import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('./CodeDiffEditor.vue', import.meta.url), 'utf8');
const template = source.slice(0, source.indexOf('<script setup>'));

test('only Diff Against shows a centered checkpoint selector', () => {
  assert.match(template, /class="diff-selector-slot"/);
  assert.match(template, /DropDownBox v-if="showCheckpointSelector"/);
  assert.match(source, /comparison\.value\?\.mode === CODE_COMPARISON_AGAINST/);
  assert.doesNotMatch(template, /codeEditor\.currentFile|arrow-right/);
  assert.match(source, /grid-template-columns: minmax\(0, 1fr\) minmax\(200px, 320px\) minmax\(0, 1fr\)/);
});

test('checkpoint actions use responsive labels, tooltips, and distinct stone icons', () => {
  assert.match(template, /class="diff-actions".*codeEditor\.checkpointAll.*plus-stone.*useAlert="true".*noFilter="true".*v-tooltip/s);
  assert.match(template, /codeEditor\.checkpointSelectedChanges.*select-stone.*useAlert="true".*noFilter="true".*isDisabled="!selectedHunks\.size".*v-tooltip/s);
  assert.match(template, /class="diff-close-action".*codeEditor\.close.*getAppIcon\('close'\)/s);
  assert.match(source, /@container \(max-width: 900px\).*checkpoint-action.*button-label.*display: none/s);
});

test('decorates both diff editors so the hunk rail survives inline mode', () => {
  assert.match(source, /getOriginalEditor\(\)\.deltaDecorations/);
  assert.match(source, /getModifiedEditor\(\)\.deltaDecorations/);
  assert.match(source, /modifiedEditor\.updateOptions\(\{ glyphMargin: true \}\)/);
  assert.match(source, /monaco-editor \.glyph-margin/);
});
