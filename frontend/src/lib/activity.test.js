import { activityTransferProgress, progressBarTransfer } from './activity.js';
import { sentenceCase, activityTransferSizes, activitySavedSize } from './activity.js';
import { formatError, isCancellationError } from './errors.js';
import assert from 'node:assert/strict';
import test from 'node:test';
import { buildPendingTransfers, getOperationAssetTransferState, getTransferState, isTransferPending, activityDisplayName, applyActivitySnapshot, filterActivityOperations, sortActivityOperations } from './activity.js';

test('activity summaries show the requested name', () => {
  const assetDownload = { title: 'Downloading checkpoint', assets: [{ name: 'Scene', extension: '.blend' }], extra_message: 'Data saved: 127.22 MB (22.39%)' };
  assert.equal(activityDisplayName(assetDownload), 'Scene.blend');
  assert.equal(activityDisplayName({ title: 'Downloading assets', assets: [{ name: 'Hero', extension: '.blend' }] }), 'Hero.blend');
  assert.equal(activityDisplayName({ title: 'Downloading assets', assets: [] }), 'Downloading assets');
  assert.equal(activityDisplayName({ title: 'Downloading with dependencies', assets: [] }), 'Downloading with dependencies');
  assert.equal(activityDisplayName({ title: 'Downloading collections', assets: [] }), 'Downloading collections');
  assert.equal(activityDisplayName({ title: 'Fetching ajani', assets: [] }), 'Ajani');
});

test('activity search includes requested assets, projects and status without changing order', () => {
  const items = [
    { title: 'Fetching characters', project_name: 'Meji', status: 'running', assets: [{ name: 'Scene', extension: '.blend' }] },
    { title: 'Fetching textures', project_name: 'Other', status: 'completed', assets: [] },
  ];
  assert.deepEqual(filterActivityOperations(items, ' SCENE.BLEND '), [items[0]]);
  assert.deepEqual(filterActivityOperations(items, 'meji'), [items[0]]);
  assert.deepEqual(filterActivityOperations(items, 'completed'), [items[1]]);
  assert.deepEqual(filterActivityOperations(items, 'fetching'), items);
  assert.deepEqual(filterActivityOperations(items, 'missing'), []);
});

test('running operations appear first with newest first in each group', () => {
  const operations = [
    { operation_id: 'old-running', status: 'running' },
    { operation_id: 'old-finished', status: 'completed' },
    { operation_id: 'new-running', status: 'running' },
    { operation_id: 'new-finished', status: 'cancelled' },
  ];
  assert.deepEqual(sortActivityOperations(operations).map((item) => item.operation_id),
    ['new-running', 'old-running', 'new-finished', 'old-finished']);
  assert.equal(operations[0].operation_id, 'old-running');
});

const state = () => ({ operations: [], revision: -1, batchIDs: [], expanded: false });

test('queued actions remain pending, preserve FIFO order, and do not trigger completion effects', () => {
  const activity = state();
  const queued = (id) => ({ operation_id: id, status: 'queued', project_uri: 'project-a', assets: [{ id: 'asset' }] });
  const snapshot = { revision: 1, operations: [{ operation_id: 'a', status: 'running' }, queued('b'), queued('c')] };
  assert.deepEqual(applyActivitySnapshot(activity, snapshot), []);
  assert.deepEqual(sortActivityOperations(snapshot.operations).map((item) => item.operation_id), ['a', 'b', 'c']);
  assert.equal(isTransferPending(buildPendingTransfers([queued('b')]), 'project-a', { id: 'asset', type: 'asset' }), true);
});
const operation = (id, unused = false, status = 'running') => ({ operation_id: id, status });

test('new actions keep the panel collapsed and batches advance', () => {
  const activity = state();
  applyActivitySnapshot(activity, { revision: 1, operations: [operation('a')] });
  assert.equal(activity.expanded, false);
  activity.expanded = false;
  applyActivitySnapshot(activity, { revision: 2, operations: [operation('a')] });
  assert.equal(activity.expanded, false);
  applyActivitySnapshot(activity, { revision: 3, operations: [operation('a'), operation('b', false, 'queued')] });
  assert.equal(activity.expanded, false);
  assert.deepEqual(activity.batchIDs, ['a', 'b']);
  applyActivitySnapshot(activity, { revision: 4, operations: [operation('a', false, 'completed'), operation('b')] });
  assert.equal(activity.batchIDs.indexOf('b') + 1, 2);
  applyActivitySnapshot(activity, { revision: 5, operations: [operation('b', false, 'completed')] });
  applyActivitySnapshot(activity, { revision: 6, operations: [operation('b', false, 'completed'), operation('c')] });
  assert.deepEqual(activity.batchIDs, ['c']);
});

test('completion effects run once and an older snapshot cannot resurrect finished work', () => {
  const activity = state();
  applyActivitySnapshot(activity, { revision: 1, operations: [operation('a', true), operation('b')] });
  const completed = { revision: 2, operations: [operation('a', true, 'completed'), operation('b')] };
  assert.deepEqual(applyActivitySnapshot(activity, completed).map((item) => item.operation_id), ['a']);
  assert.deepEqual(applyActivitySnapshot(activity, completed), []);
  applyActivitySnapshot(activity, { revision: 1, operations: [operation('a', true)] });
  assert.equal(activity.operations[0].status, 'completed');
});

test('restoring a session does not expand Activity', () => {
  const activity = state();
  assert.deepEqual(applyActivitySnapshot(activity, { revision: 4, operations: [operation('a', true, 'completed')] }, true), []);
  activity.expanded = true;
  applyActivitySnapshot(activity, { revision: 5, operations: [operation('a', true, 'completed'), operation('b', true)] });
});

const asset = { id: 'asset', collection_id: 'aremu', collection_path: '/Assets/characters/aremu/' };
const pendingOperation = (overrides = {}) => ({ status: 'running', project_uri: 'project-a', assets: [asset], ...overrides });

test('pending identifies assets and collapsed ancestors without loaded children', () => {
  const pending = buildPendingTransfers([pendingOperation()]);
  assert.equal(isTransferPending(pending, 'project-a', { id: 'asset', type: 'asset' }), true);
  assert.equal(isTransferPending(pending, 'project-b', { id: 'asset', type: 'asset' }), false);
  assert.equal(isTransferPending(pending, 'project-a', { id: 'characters', type: 'collection', collection_path: '\\Assets\\characters\\' }), true);
  assert.equal(isTransferPending(pending, 'project-a', { id: 'other', type: 'collection', collection_path: '/Assets/characters/aremu-other/' }), false);
});

test('restored and terminal work clears pending unless another action still needs the asset', () => {
  const item = { id: 'asset', type: 'asset' };
  for (const status of ['completed', 'cancelled', 'failed']) {
    assert.equal(isTransferPending(buildPendingTransfers([pendingOperation({ status })]), 'project-a', item), false);
  }
  const restored = pendingOperation({ restored_asset_ids: ['asset'] });
  assert.equal(isTransferPending(buildPendingTransfers([restored]), 'project-a', item), false);
  assert.equal(isTransferPending(buildPendingTransfers([restored, pendingOperation()]), 'project-a', item), true);
});

test('requested collections stay pending during preparation before assets are resolved', () => {
  const pending = buildPendingTransfers([pendingOperation({ assets: [], collections: [{ id: 'aremu', collection_path: '/Assets/characters/aremu/' }] })]);
  assert.equal(isTransferPending(pending, 'project-a', { id: 'aremu', type: 'collection' }), true);
  assert.equal(isTransferPending(pending, 'project-a', { id: 'characters', type: 'collection', collection_path: '/Assets/characters/' }), true);
});

test('errors preserve actionable details and remove signed download URLs', () => {
 assert.match(formatError(new Error('Get "https://server/chunk?signature=secret": connectex: A socket operation was attempted to an unreachable network.')), /Check your connection/);
 assert.equal(formatError('{"error":{"message":"Access denied to local file"}}'), 'Access denied to local file');
 assert.equal(formatError('Get "https://server/chunk?signature=secret": checksum mismatch'), 'Get "[server]": checksum mismatch');
 assert.match(formatError('context deadline exceeded'), /timed out/);
 assert.equal(formatError({}), 'Something went wrong. Please try again.');
});

test('wrapped cancellation errors remain distinguishable from failures', () => {
  assert.equal(isCancellationError('Download failed: error processing stream: context canceled'), true);
  assert.equal(isCancellationError(new Error('operation cancelled')), true);
  assert.equal(isCancellationError('connection reset'), false);
});

test('activity labels preserve names and compact byte summaries preserve values', () => {
  assert.equal(sentenceCase('aremu'), 'Aremu');
  assert.equal(sentenceCase('HDR textures'), 'HDR textures');
  assert.equal(sentenceCase(''), '');
  const item = { download_message: 'Receiving 568.53 MB/724.24 MB', extra_message: 'Data saved: 421.98 MB (74.22%)' };
  assert.equal(activityTransferSizes(item), '568.53 MB / 724.24 MB');
  assert.equal(activitySavedSize(item), '421.98 MB');
  assert.equal(activityTransferSizes({ message: 'Preparing' }), '');
  assert.equal(activitySavedSize({}), '');
});

test('transfer segments partition progress without counting saved data as downloaded', () => {
  const operation = { percentage: 60, message: 'Receiving 300 MB/500 MB', download_message: 'Receiving 300 MB/500 MB', extra_message: 'Data saved: 100 MB (33.33%)' };
  const progress = activityTransferProgress(operation);
  assert.equal(progress.phase, 'downloading');
  assert.equal(progress.savedPercentage, 20);
  const rebuilding = activityTransferProgress({ ...operation, message: 'Rebuilding asset' });
  assert.equal(rebuilding.phase, 'rebuilding');
  assert.equal(rebuilding.savedPercentage, 0);
  assert.equal(rebuilding.downloadedPercentage, 60);
  assert.equal(progress.downloadedPercentage, 40);
  assert.equal(progress.downloaded, 200 * 1024 ** 2);
  assert.equal(activityTransferProgress({ ...operation, extra_message: 'Data saved: 300 MB (100.00%)' }).downloadedPercentage, 0);
  assert.equal(activityTransferProgress({ ...operation, extra_message: '' }).downloadedPercentage, 60);
  assert.deepEqual(activityTransferProgress({}), { downloading: false, phase: 'preparing', saved: 0, downloaded: 0, savedPercentage: 0, downloadedPercentage: 0 });
});

test('progressBarTransfer separates cached and newly downloaded progress segments', () => {
  const partial = progressBarTransfer({
    percentage: 60,
    message: 'Receiving 300 MB/500 MB',
    extra_message: 'Data saved: 100 MB (33.33%)',
  });
  assert.equal(partial.downloading, true);
  assert.equal(partial.saved, 100 * 1024 ** 2);
  assert.equal(partial.downloaded, 200 * 1024 ** 2);
  assert.equal(partial.savedPercentage, 20);
  assert.equal(partial.downloadedPercentage, 40);

  const allCached = progressBarTransfer({
    percentage: 60,
    message: 'Receiving 300 MB/500 MB',
    extra_message: 'Data saved: 300 MB (100.00%)',
  });
  assert.equal(allCached.savedPercentage, 60);
  assert.equal(allCached.downloadedPercentage, 0);

  const noCached = progressBarTransfer({
    percentage: 60,
    message: 'Receiving 300 MB/500 MB',
    extra_message: '',
  });
  assert.equal(noCached.savedPercentage, 0);
  assert.equal(noCached.downloadedPercentage, 60);

  const rebuilding = progressBarTransfer({
    percentage: 60,
    message: 'Scene.blend',
    extra_message: 'Data saved: 100 MB (33.33%)',
  });
  assert.equal(rebuilding.downloading, false);
  assert.equal(rebuilding.savedPercentage, 0);
  assert.equal(rebuilding.downloadedPercentage, 60);

  assert.deepEqual(progressBarTransfer({}), {
    downloading: false,
    saved: 0,
    downloaded: 0,
    savedPercentage: 0,
    downloadedPercentage: 0,
  });
});

test('getTransferState reports queued, running, and precedence across operations', () => {
  const queuedOp = {
    status: 'queued',
    project_uri: 'project-a',
    assets: [{ id: 'a1', collection_id: 'c1', collection_path: '/Assets/c1' }],
    asset_progress: { a1: 50 },
  };
  const runningOp = {
    status: 'running',
    project_uri: 'project-a',
    assets: [{ id: 'a1', collection_id: 'c1', collection_path: '/Assets/c1' }],
    asset_progress: { a1: 64 },
  };

  assert.deepEqual(
    getTransferState(buildPendingTransfers([queuedOp]), 'project-a', { id: 'a1', type: 'asset' }),
    { status: 'queued', phase: 'queued', percentage: 0, totalBytes: 0 },
  );
  assert.deepEqual(
    getTransferState(buildPendingTransfers([runningOp, queuedOp]), 'project-a', { id: 'a1', type: 'asset' }),
    { status: 'running', phase: 'downloading', percentage: 64, totalBytes: 0 },
  );
  assert.deepEqual(
    getTransferState(buildPendingTransfers([queuedOp, runningOp]), 'project-a', { id: 'a1', type: 'asset' }),
    { status: 'running', phase: 'downloading', percentage: 64, totalBytes: 0 },
  );
});

test('getTransferState aggregates collection progress with byte weighting and restored children', () => {
  const weightedOp = {
    status: 'running',
    project_uri: 'project-a',
    assets: [
      { id: 'big', collection_id: 'c1', collection_path: '/Assets/c1', file_size: 300 },
      { id: 'small', collection_id: 'c1', collection_path: '/Assets/c1', file_size: 100 },
    ],
    restored_asset_ids: ['small'],
    asset_progress: { big: 40, small: 100 },
  };
  const pending = buildPendingTransfers([weightedOp]);
  // (300 * 40 + 100 * 100) / 400 = 22000 / 400 = 55
  assert.deepEqual(
    getTransferState(pending, 'project-a', { id: 'c1', type: 'collection', collection_path: '/Assets/c1' }),
    { status: 'running', phase: 'downloading', percentage: 55, totalBytes: 400 },
  );
  assert.equal(getTransferState(pending, 'project-a', { id: 'small', type: 'asset' }), null);

  const unweightedOp = {
    status: 'running',
    project_uri: 'project-a',
    assets: [
      { id: 'a1', collection_id: 'c2', collection_path: '/Assets/c2' },
      { id: 'a2', collection_id: 'c2', collection_path: '/Assets/c2' },
    ],
    asset_progress: { a1: 20, a2: 80 },
  };
  assert.deepEqual(
    getTransferState(buildPendingTransfers([unweightedOp]), 'project-a', { id: 'c2', type: 'collection', collection_path: '/Assets/c2' }),
    { status: 'running', phase: 'downloading', percentage: 50, totalBytes: 0 },
  );

  const preparingOp = {
    status: 'running',
    project_uri: 'project-a',
    assets: [],
    collections: [{ id: 'c3', collection_path: '/Assets/c3' }],
  };
  assert.deepEqual(
    getTransferState(buildPendingTransfers([preparingOp]), 'project-a', { id: 'c3', type: 'collection', collection_path: '/Assets/c3' }),
    { status: 'running', phase: 'preparing', percentage: 0, totalBytes: 0 },
  );
});

test('getTransferState distinguishes rebuilding phase and clamps tiny download progress', () => {
  const rebuildingOp = {
    status: 'running',
    project_uri: 'project-a',
    assets: [
      { id: 'done', collection_id: 'c1', collection_path: '/Assets/c1', file_size: 100 },
      { id: 'active', collection_id: 'c1', collection_path: '/Assets/c1', file_size: 300 },
    ],
    restored_asset_ids: ['done'],
    asset_progress: { done: 100, active: 100 },
    rebuilding_asset_id: 'active',
    rebuilding_percentage: 40,
  };
  const rebuildingPending = buildPendingTransfers([rebuildingOp]);
  assert.deepEqual(
    getTransferState(rebuildingPending, 'project-a', { id: 'active', type: 'asset' }),
    { status: 'running', phase: 'rebuilding', percentage: 40, totalBytes: 300 },
  );
  // (100 * 100 + 300 * 40) / 400 = 22000 / 400 = 55
  assert.deepEqual(
    getTransferState(rebuildingPending, 'project-a', { id: 'c1', type: 'collection', collection_path: '/Assets/c1' }),
    { status: 'running', phase: 'rebuilding', percentage: 55, totalBytes: 400 },
  );

  const tinyProgressOp = {
    status: 'running',
    project_uri: 'project-a',
    assets: [
      { id: 'huge', collection_id: 'c2', collection_path: '/Assets/c2', file_size: 10000 },
      { id: 'tiny', collection_id: 'c2', collection_path: '/Assets/c2', file_size: 10 },
    ],
    asset_progress: { huge: 0, tiny: 100 },
  };
  assert.deepEqual(
    getTransferState(buildPendingTransfers([tinyProgressOp]), 'project-a', { id: 'c2', type: 'collection', collection_path: '/Assets/c2' }),
    { status: 'running', phase: 'downloading', percentage: 1, totalBytes: 10010 },
  );
});

test('getOperationAssetTransferState returns completed for restored or finished operations', () => {
  const assetA = { id: 'a1', file_size: 2048 };
  const assetB = { id: 'a2', file_size: 512 };
  const runningOp = {
    status: 'running',
    restored_asset_ids: ['a1'],
    asset_progress: { a2: 30 },
  };
  assert.deepEqual(
    getOperationAssetTransferState(runningOp, assetA),
    { status: 'completed', phase: 'completed', percentage: 100, totalBytes: 2048 },
  );
  assert.deepEqual(
    getOperationAssetTransferState(runningOp, assetB),
    { status: 'running', phase: 'downloading', percentage: 30, totalBytes: 512 },
  );
  assert.deepEqual(
    getOperationAssetTransferState({ status: 'completed', restored_asset_ids: [] }, assetB),
    { status: 'completed', phase: 'completed', percentage: 100, totalBytes: 512 },
  );
});
