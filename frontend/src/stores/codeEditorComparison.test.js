import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./codeEditor.js', import.meta.url), 'utf8');
const comparisonMethods = source.slice(
  source.indexOf('    async loadCheckpointComparisonSide('),
  source.indexOf('    async setCheckpointComparison('),
);

const harness = ({ modified = true } = {}) => {
  const calls = [];
  const document = {
    path: 'Scripts/check.py',
    content: 'unsaved buffer',
    content_identity: 'buffer-id',
    asset: { id: 'asset-id', type: 'asset' },
  };
  const checkpoints = [{ id: 'checkpoint-id', is_downloaded: true }];
  const context = {
    CODE_COMPARISON_LATEST: 'latest',
    CODE_WORKING_COMPARISON_ID: 'working',
    CheckpointService: {
      GetCheckpoints: async (...args) => {
        calls.push(['checkpoints', ...args]);
        return checkpoints;
      },
      ReadCodeCheckpoint: async (...args) => {
        calls.push(['checkpoint', ...args]);
        return { content: 'checkpoint content', content_identity: 'checkpoint-content-id' };
      },
    },
    FSService: {
      ReadCodeFile: async (...args) => {
        calls.push(['file', ...args]);
        return { content: 'disk content', content_identity: 'disk-content-id' };
      },
    },
    SyncService: { DownloadCheckpoint: async () => {} },
    t: (key) => key,
    useProjectStore: () => ({
      activeProject: { uri: 'project' },
      getActiveProjectUrl: 'project-url',
    }),
  };
  const editor = runInNewContext(`({ ${comparisonMethods} })`, context);
  Object.assign(editor, {
    activeDocument: document,
    loadDocumentAsset: async () => document.asset,
    documentState: () => ({ modified }),
    clearVisibleComparisons: () => calls.push(['clear']),
  });
  return { calls, document, editor };
};

test('Diff compares the disk file with the latest checkpoint', async () => {
  const { calls, document, editor } = harness();
  await editor.openCheckpointComparison('latest');

  assert.equal(editor.comparison.mode, 'latest');
  assert.equal(editor.comparison.original.content, 'disk content');
  assert.equal(editor.comparison.original.contentIdentity, 'disk-content-id');
  assert.equal(editor.comparison.modified.content, 'checkpoint content');
  assert.equal(document.compareVisible, true);
  assert.deepEqual(calls, [
    ['checkpoints', 'project', 'asset-id'],
    ['file', 'project', 'Scripts/check.py'],
    ['checkpoint', 'project', 'asset-id', 'checkpoint-id'],
    ['clear'],
  ]);
});

test('Diff remains closed when the current file is not modified', async () => {
  const { calls, editor } = harness({ modified: false });
  await editor.openCheckpointComparison('latest');

  assert.equal(editor.comparison, undefined);
  assert.deepEqual(calls, []);
});

test('Diff Against opens for an unmodified file', async () => {
  const { editor } = harness({ modified: false });
  await editor.openCheckpointComparison('against');

  assert.equal(editor.comparison.mode, 'against');
});
