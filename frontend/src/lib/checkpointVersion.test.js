import test from 'node:test';
import assert from 'node:assert/strict';
import {
  checkpointCommentText,
  checkpointVersionedLabel,
  formatCheckpointVersion,
} from './checkpointVersion.js';

test('formatCheckpointVersion zero-pads to four digits', () => {
  assert.equal(formatCheckpointVersion(5), 'v0005');
  assert.equal(formatCheckpointVersion(1234), 'v1234');
  assert.equal(formatCheckpointVersion(12345), 'v12345');
});

test('formatCheckpointVersion returns empty for missing or non-positive numbers', () => {
  for (const value of [0, -1, undefined, null, NaN, 'x', 1.5]) {
    assert.equal(formatCheckpointVersion(value), '');
  }
});

test('checkpointCommentText hides only the auto label for the same number', () => {
  assert.equal(checkpointCommentText('v0005', 5), '');
  assert.equal(checkpointCommentText('v0005', 6), 'v0005');
  assert.equal(checkpointCommentText('Fix rig', 5), 'Fix rig');
  assert.equal(checkpointCommentText('v0005', 0), 'v0005');
  assert.equal(checkpointCommentText(undefined, 5), '');
});

test('checkpointVersionedLabel combines label and comment', () => {
  assert.equal(checkpointVersionedLabel('Fix rig', 5), 'v0005 · Fix rig');
  assert.equal(checkpointVersionedLabel('v0005', 5), 'v0005');
  assert.equal(checkpointVersionedLabel('Fix rig', 0), 'Fix rig');
  assert.equal(checkpointVersionedLabel('', 0), '');
});
