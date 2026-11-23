import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('./CodeEditorToolbar.vue', import.meta.url), 'utf8');
const fileMenu = source.slice(source.indexOf('const showFileMenu'), source.indexOf('const showEditMenu'));
const viewMenu = source.slice(source.indexOf('const showViewMenu'), source.indexOf('</script>'));

test('exposes checkpoint comparison as File Diff rather than a View command', () => {
  assert.match(fileMenu, /id: 'diff'.*label: t\('codeEditor\.diff'\).*action: compareCheckpoints/s);
  assert.doesNotMatch(viewMenu, /compare-checkpoints|action: compareCheckpoints/);
  assert.match(viewMenu, /id: 'view-checkpoints'/);
});
