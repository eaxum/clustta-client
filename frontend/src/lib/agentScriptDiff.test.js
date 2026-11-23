import assert from 'node:assert/strict';
import test from 'node:test';
import { buildScriptDiff } from './agentScriptDiff.js';

test('counts inserted, removed, and replaced lines without counting the trailing newline', () => {
  const diff = buildScriptDiff('one\ntwo\nthree\n', 'one\nchanged\nthree\nfour\n');
  assert.equal(diff.added, 2);
  assert.equal(diff.removed, 1);
  assert.deepEqual(diff.rows.filter(row => row.kind === 'added').map(row => row.newLine), [2, 4]);
});

test('handles creation, empty files, and format-only edits', () => {
  assert.equal(buildScriptDiff('', 'one\ntwo\n').added, 2);
  assert.equal(buildScriptDiff('one\n', '').removed, 1);
  assert.equal(buildScriptDiff('', '').rows.length, 0);
  assert.equal(buildScriptDiff('one\r\n', 'one\n').formatOnly, true);
  assert.equal(buildScriptDiff('one', 'one\n').formatOnly, true);
});

test('collapses distant unchanged lines', () => {
  const lines = Array.from({ length: 30 }, (_, index) => `line ${index}`);
  const changed = [...lines];
  changed[15] = 'updated';
  const diff = buildScriptDiff(lines.join('\n'), changed.join('\n'));
  assert.equal(diff.added, 1);
  assert.equal(diff.removed, 1);
  assert.equal(diff.rows.filter(row => row.kind === 'gap').length, 2);
});

test('bounds memory for large rewrites and marks the coarser diff', () => {
  const original = Array.from({ length: 1500 }, (_, index) => `old ${index}`).join('\n');
  const modified = original.replaceAll('old', 'new');
  const diff = buildScriptDiff(original, modified);
  assert.equal(diff.coarse, true);
  assert.equal(diff.added, 1500);
  assert.equal(diff.removed, 1500);
});
