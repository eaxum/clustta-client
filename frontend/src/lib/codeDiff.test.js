import assert from 'node:assert/strict';
import test from 'node:test';
import { buildSelectedChangeContent, reverseLineChanges } from './codeDiff.js';

const replacement = {
  originalStartLineNumber: 2,
  originalEndLineNumber: 2,
  modifiedStartLineNumber: 2,
  modifiedEndLineNumber: 2,
};

test('builds a snapshot with only selected replacements', () => {
  const changes = [
    replacement,
    {
      originalStartLineNumber: 4,
      originalEndLineNumber: 4,
      modifiedStartLineNumber: 4,
      modifiedEndLineNumber: 4,
    },
  ];
  const content = buildSelectedChangeContent({
    changes,
    modifiedContent: 'one\nchanged two\nthree\nchanged four',
    originalContent: 'one\ntwo\nthree\nfour',
    selectedIndexes: new Set([1]),
    lineEnding: 'LF',
  });

  assert.equal(content, 'one\ntwo\nthree\nchanged four');
});

test('applies selected insertions and deletions', () => {
  const insertion = {
    originalStartLineNumber: 1,
    originalEndLineNumber: 0,
    modifiedStartLineNumber: 2,
    modifiedEndLineNumber: 2,
  };
  const deletion = {
    originalStartLineNumber: 3,
    originalEndLineNumber: 3,
    modifiedStartLineNumber: 4,
    modifiedEndLineNumber: 0,
  };
  const content = buildSelectedChangeContent({
    changes: [insertion, deletion],
    modifiedContent: 'one\ninserted\ntwo\nfour',
    originalContent: 'one\ntwo\nthree\nfour',
    selectedIndexes: new Set([0, 1]),
    lineEnding: 'LF',
  });

  assert.equal(content, 'one\ninserted\ntwo\nfour');
});

test('preserves the requested line ending', () => {
  const content = buildSelectedChangeContent({
    changes: [replacement],
    modifiedContent: 'one\r\ntwo changed\r\nthree',
    originalContent: 'one\r\ntwo\r\nthree',
    selectedIndexes: new Set([0]),
    lineEnding: 'CRLF',
  });

  assert.equal(content, 'one\r\ntwo changed\r\nthree');
});

test('reverses displayed changes when the working copy is on the left', () => {
  const displayedChanges = [{
    originalStartLineNumber: 2,
    originalEndLineNumber: 2,
    modifiedStartLineNumber: 1,
    modifiedEndLineNumber: 0,
  }];
  const content = buildSelectedChangeContent({
    changes: reverseLineChanges(displayedChanges),
    modifiedContent: 'one\ninserted\ntwo',
    originalContent: 'one\ntwo',
    selectedIndexes: new Set([0]),
    lineEnding: 'LF',
  });

  assert.equal(content, 'one\ninserted\ntwo');
});
