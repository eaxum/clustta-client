import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('./CodeEditorHost.vue', import.meta.url), 'utf8');
const template = source.slice(0, source.indexOf('<script setup>'));

test('hides the editor toolbar while a comparison is visible', () => {
  assert.match(
    template,
    /<CodeEditorToolbar v-if="!codeEditor\.activeDocument\?\.compareVisible" \/>/,
  );
});
