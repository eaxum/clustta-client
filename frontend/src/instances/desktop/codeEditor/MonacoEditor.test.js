import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('./MonacoEditor.vue', import.meta.url), 'utf8');

test('registers the collapse all editor command and hotkey', () => {
  assert.match(source, /collapseAll: 'editor\.foldAll'/);
  assert.match(
    source,
    /id: 'clustta-collapse-all'.*menus\.collapseAll.*CtrlCmd.*Shift.*KeyH.*runCommand\('collapseAll'\)/s,
  );
});
