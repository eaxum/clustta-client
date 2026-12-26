import { formatError } from './errors.js';

export const isActivityPending = (item) => item.status === 'running' || item.status === 'queued';

export function sentenceCase(value = '') {
  return value.replace(/^(\s*)(\S)/u, (_, space, initial) => space + initial.toLocaleUpperCase());
}

export function activityTransferSizes(operation) {
  const message = operation.download_message || operation.message || '';
  return message.match(/^Receiving (.+)$/)?.[1].replace(/\s*\/\s*/, ' / ') || '';
}

export function activitySavedSize(operation) {
  return operation.extra_message?.match(/^Data saved: (.+) \([\d.]+%\)$/)?.[1] || '';
}

const byteUnits = ['B', 'KB', 'MB', 'GB', 'TB'];
const bytesPerUnit = 1024;

function parseByteSize(value = '') {
  const match = value.trim().match(/^([\d.]+)\s*(B|KB|MB|GB|TB)$/i);
  if (!match) return 0;
  return Number(match[1]) * bytesPerUnit ** byteUnits.indexOf(match[2].toUpperCase());
}

export function activityTransferProgress(operation) {
  const received = parseByteSize(activityTransferSizes(operation).split('/')[0]);
  const saved = Math.min(received, parseByteSize(activitySavedSize(operation)));
  const percentage = Math.min(100, Math.max(0, Number(operation.percentage) || 0));
  const downloading = !!operation.download_message && operation.message === operation.download_message;
  const phase = downloading ? 'downloading' : operation.download_message ? 'rebuilding' : 'preparing';
  const savedPercentage = downloading && received > 0 ? percentage * saved / received : 0;
  return {
    downloading,
    phase,
    saved,
    downloaded: Math.max(0, received - saved),
    savedPercentage,
    downloadedPercentage: percentage - savedPercentage,
  };
}

export function progressBarTransfer(progress) {
  const message = progress?.message || '';
  const downloading = /^Receiving /.test(message);
  const received = downloading ? parseByteSize(activityTransferSizes({ message }).split('/')[0]) : 0;
  const saved = downloading ? Math.min(received, parseByteSize(activitySavedSize(progress || {}))) : 0;
  const percentage = Math.min(100, Math.max(0, Number(progress?.percentage) || 0));
  const savedPercentage = downloading && received > 0 ? percentage * saved / received : 0;
  return {
    downloading,
    saved,
    downloaded: Math.max(0, received - saved),
    savedPercentage,
    downloadedPercentage: Math.max(0, percentage - savedPercentage),
  };
}

const PRESERVED_ACTIVITY_TITLES = new Set([
  'Downloading with dependencies',
  'Download with dependencies',
  'Downloading collections',
  'Fetching collections',
]);

export function activityDisplayName(operation) {
  if (['Downloading assets', 'Fetching assets', 'Downloading checkpoint'].includes(operation.title)) {
    return sentenceCase(operation.assets.map((asset) => `${asset.name}${asset.extension || ''}`).join(', ') || operation.title);
  }
  if (PRESERVED_ACTIVITY_TITLES.has(operation.title)) {
    return sentenceCase(operation.title);
  }
  return sentenceCase(operation.title.replace(/^(Fetching|Downloading) /, ''));
}

export function filterActivityOperations(operations, searchQuery) {
  const query = searchQuery.trim().toLowerCase();
  if (!query) return operations;
  return operations.filter((item) => [item.title, item.project_name, item.status, ...item.assets.map((asset) => `${asset.name}${asset.extension || ''}`)]
    .some((value) => value.toLowerCase().includes(query)));
}

export function sortActivityOperations(operations) {
  const latestFirst = [...operations].reverse();
  return [
    ...latestFirst.filter((item) => item.status === 'running'),
    ...operations.filter((item) => item.status === 'queued'),
    ...latestFirst.filter((item) => !isActivityPending(item)),
  ];
}

export function applyActivitySnapshot(state, snapshot, restore = false) {
  if (!snapshot || snapshot.revision <= state.revision) return [];
  const previous = new Map(state.operations.map((item) => [item.operation_id, item]));
  state.revision = snapshot.revision;
  const hadPending = state.operations.some(isActivityPending);
  state.operations = snapshot.operations.map((item) => ({ ...item, error: item.error ? formatError(item.error) : '' }));
  const pending = state.operations.filter(isActivityPending);
  if (restore || !hadPending) state.batchIDs = pending.map((item) => item.operation_id);
  for (const item of pending) {
    if (!state.batchIDs.includes(item.operation_id)) state.batchIDs.push(item.operation_id);
  }
  const finished = [];
  for (const item of state.operations) {
    const before = previous.get(item.operation_id);
    if (!restore && !isActivityPending(item) && before?.status !== item.status) finished.push(item);
  }
  return finished;
}

const normalizePath = (path = '') => path.replace(/\\/g, '/').split('/').filter(Boolean).join('/');

function ancestorPaths(collectionPath) {
  const parts = normalizePath(collectionPath).split('/').filter(Boolean);
  const result = [];
  while (parts.length) {
    result.push(parts.join('/'));
    parts.pop();
  }
  return result;
}

function mergeTransferState(map, key, next) {
  const existing = map.get(key);
  if (existing?.status === 'running' && next.status === 'queued') return;
  map.set(key, next);
}

function clampPercent(value) {
  return Math.min(100, Math.max(0, Number(value) || 0));
}

function addWeightedCollectionSample(totals, key, downloadPct, rebuildPct, weight, knownBytes, isRebuilding, isDownloading) {
  const entry = totals.get(key) || {
    downloadWeighted: 0,
    rebuildWeighted: 0,
    weight: 0,
    knownBytes: 0,
    hasRebuilding: false,
    hasDownloading: false,
  };
  entry.downloadWeighted += downloadPct * weight;
  entry.rebuildWeighted += rebuildPct * weight;
  entry.weight += weight;
  entry.knownBytes += knownBytes;
  if (isRebuilding) entry.hasRebuilding = true;
  if (isDownloading) entry.hasDownloading = true;
  totals.set(key, entry);
}

function resolveCollectionState(entry) {
  if (!entry || entry.weight <= 0) {
    return { status: 'running', phase: 'preparing', percentage: 0, totalBytes: 0 };
  }
  const totalBytes = entry.knownBytes || 0;
  if (entry.hasRebuilding && !entry.hasDownloading) {
    return { status: 'running', phase: 'rebuilding', percentage: Math.round(entry.rebuildWeighted / entry.weight), totalBytes };
  }
  if (entry.downloadWeighted > 0) {
    // Keep non-zero byte progress in the downloading phase so large batches do not fall back to amber.
    return { status: 'running', phase: 'downloading', percentage: Math.max(1, Math.round(entry.downloadWeighted / entry.weight)), totalBytes };
  }
  return { status: 'running', phase: 'preparing', percentage: 0, totalBytes };
}

export function getOperationAssetTransferState(operation, asset, restoredSet = new Set(operation?.restored_asset_ids || [])) {
  if (!operation || !asset) return null;
  const totalBytes = asset.file_size > 0 ? asset.file_size : 0;
  if (operation.status === 'completed' || restoredSet.has(asset.id)) {
    return { status: 'completed', phase: 'completed', percentage: 100, totalBytes };
  }
  if (!isActivityPending(operation)) {
    return { status: operation.status, phase: operation.status, percentage: 0, totalBytes };
  }
  if (operation.status === 'queued') {
    return { status: 'queued', phase: 'queued', percentage: 0, totalBytes };
  }
  if (operation.rebuilding_asset_id === asset.id) {
    return {
      status: 'running',
      phase: 'rebuilding',
      percentage: clampPercent(operation.rebuilding_percentage),
      totalBytes,
    };
  }
  const downloadPct = clampPercent(operation.asset_progress?.[asset.id]);
  return {
    status: 'running',
    phase: downloadPct > 0 ? 'downloading' : 'preparing',
    percentage: downloadPct,
    totalBytes,
  };
}

export function buildPendingTransfers(operations) {
  const projects = {};
  for (const operation of operations) {
    if (!isActivityPending(operation)) continue;
    const pending = projects[operation.project_uri] ||= {
      assets: new Map(),
      collections: new Map(),
      paths: new Map(),
    };
    const isRunning = operation.status === 'running';
    const restored = new Set(operation.restored_asset_ids || []);
    const assets = operation.assets || [];

    const collectionTotals = new Map();
    const pathTotals = new Map();
    const pendingCollectionIds = new Set();
    const pendingPaths = new Set();

    for (const asset of assets) {
      const isRestored = restored.has(asset.id);
      const assetState = getOperationAssetTransferState(operation, asset, restored);
      const isRebuilding = assetState.phase === 'rebuilding';
      const downloadPct = isRestored || isRebuilding
        ? 100
        : isRunning
          ? assetState.percentage
          : 0;
      const rebuildPct = isRestored
        ? 100
        : isRebuilding
          ? assetState.percentage
          : 0;
      const isDownloadingChild = isRunning && !isRestored && !isRebuilding && downloadPct < 100;
      const knownBytes = assetState.totalBytes;
      const weight = knownBytes > 0 ? knownBytes : 1;
      const paths = ancestorPaths(asset.collection_path);

      if (!isRestored) {
        mergeTransferState(pending.assets, asset.id, assetState);
        if (asset.collection_id) pendingCollectionIds.add(asset.collection_id);
        for (const path of paths) pendingPaths.add(path);
      }

      if (isRunning) {
        if (asset.collection_id) {
          addWeightedCollectionSample(collectionTotals, asset.collection_id, downloadPct, rebuildPct, weight, knownBytes, isRebuilding, isDownloadingChild);
        }
        for (const path of paths) {
          addWeightedCollectionSample(pathTotals, path, downloadPct, rebuildPct, weight, knownBytes, isRebuilding, isDownloadingChild);
        }
      }
    }

    if (isRunning && assets.length > 0) {
      for (const collectionId of pendingCollectionIds) {
        mergeTransferState(pending.collections, collectionId, resolveCollectionState(collectionTotals.get(collectionId)));
      }
      for (const path of pendingPaths) {
        mergeTransferState(pending.paths, path, resolveCollectionState(pathTotals.get(path)));
      }
    } else if (!isRunning) {
      for (const collectionId of pendingCollectionIds) {
        mergeTransferState(pending.collections, collectionId, { status: 'queued', phase: 'queued', percentage: 0, totalBytes: 0 });
      }
      for (const path of pendingPaths) {
        mergeTransferState(pending.paths, path, { status: 'queued', phase: 'queued', percentage: 0, totalBytes: 0 });
      }
    }

    const preparationCollections = operation.collections || [];
    if (assets.length === 0 || !isRunning) {
      const nextState = isRunning
        ? { status: 'running', phase: 'preparing', percentage: 0, totalBytes: 0 }
        : { status: 'queued', phase: 'queued', percentage: 0, totalBytes: 0 };
      for (const collection of preparationCollections) {
        if (collection.id) mergeTransferState(pending.collections, collection.id, nextState);
        for (const path of ancestorPaths(collection.collection_path)) {
          mergeTransferState(pending.paths, path, nextState);
        }
      }
    }
  }
  return projects;
}

export function getTransferState(projects, projectUri, item) {
  const pending = projects[projectUri];
  if (!pending || !item) return null;
  if (item.type === 'asset') return pending.assets.get(item.id) || null;
  if (item.type !== 'collection') return null;
  return pending.collections.get(item.id) || pending.paths.get(normalizePath(item.collection_path)) || null;
}

export function isTransferPending(projects, projectUri, item) {
  return Boolean(getTransferState(projects, projectUri, item));
}
