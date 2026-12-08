import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./itemNavigation.js', import.meta.url), 'utf8')
  .replace(/^import .*;\r?\n/gm, '')
  .replace(/export async function /g, 'async function ');

function createHarness({ assets = {}, collections = {}, assetsByPath = {} } = {}) {
  const events = [];
  const assetStore = {
    selectedAsset: null,
    selectAsset(asset) {
      this.selectedAsset = asset;
    },
  };
  const collectionStore = {
    navigatedCollection: null,
    selectedCollection: null,
    navigateToCollection(collection) {
      this.navigatedCollection = collection;
    },
    selectCollection(collection) {
      this.selectedCollection = collection;
    },
  };
  const commonStore = {
    activeWorkspace: 'Custom',
    viewSearchQuery: 'shot',
    viewMode: 'list',
    previousViewMode: null,
    defaultViewMode: 'list',
    navigatorMode: false,
    resetFiltersCalls: 0,
    resetFilters() {
      this.resetFiltersCalls += 1;
    },
    applyViewMode(mode) {
      this.viewMode = mode;
    },
  };
  const dndStore = {
    visibleItemRefs: {},
    itemRefs: {},
  };
  const panes = {
    showDetailsPane: false,
    activeModal: null,
    setPaneVisibility(name, value) {
      this.activeModal = value ? name : null;
      events.push({ type: 'pane', name, value });
    },
  };
  const projectStore = {
    activeProject: { uri: 'proj://demo' },
  };
  const stage = {
    activeStage: 'browser',
    selectedItem: null,
    selectedItems: [],
    firstSelectedItemId: '',
    lastSelectedItemId: 'stale-id',
    markedItems: [],
    markedAssets: [],
    markedCollections: [],
    selectItem(item, itemType, solo = false) {
      events.push({ type: 'selectItem', item, itemType, solo });
      if (solo) {
        assetStore.selectedAsset = null;
        collectionStore.selectedCollection = null;
      }
      if (itemType === 'collection') {
        collectionStore.selectCollection(item);
      } else {
        assetStore.selectAsset(item);
      }
      this.selectedItem = item;
    },
    setStageVisibility(name, value) {
      if (value) this.activeStage = name;
      events.push({ type: 'stage', name, value });
    },
  };

  const context = {
    setTimeout,
    nextTick: async () => {
      events.push({ type: 'tick' });
    },
    emitter: {
      emit(name, payload) {
        events.push({ type: 'emit', name, payload });
      },
    },
    AssetService: {
      GetAssetByID: async (_uri, id) => assets[id] || null,
      GetAssetByPath: async (_uri, assetPath, extension) => assetsByPath[`${assetPath}${extension}`] || null,
    },
    CollectionService: {
      GetCollectionByID: async (_uri, id) => collections[id] || null,
    },
    useCollectionStore: () => collectionStore,
    useCommonStore: () => commonStore,
    useDndStore: () => dndStore,
    usePaneStore: () => panes,
    useProjectStore: () => projectStore,
    useStageStore: () => stage,
  };

  runInNewContext(
    `${source}\nthis.api = { scrollBrowserItemIntoView, navigateToBrowserItem, navigateToBrowserItemById, navigateToBrowserAssetByPath };`,
    context,
  );

  return {
    ...context.api,
    events,
    assetStore,
    collectionStore,
    commonStore,
    dndStore,
    panes,
    projectStore,
    stage,
  };
}

test('Changes pane asset navigation selects full asset object, opens assetDetails before nextTick, and avoids duplicate refresh', async () => {
  const parentCollection = { id: 'col-1', name: 'Shots', type: 'collection', parent_id: '' };
  const asset = {
    id: 'asset-1',
    name: 'hero',
    collection_id: 'col-1',
    type: 'asset',
    status_short_name: 'todo',
    file_path: '/Shots/hero.blend',
    file_status: 'normal',
  };
  const scrolled = [];
  const h = createHarness({
    assets: { 'asset-1': asset },
    collections: { 'col-1': parentCollection },
  });
  h.dndStore.visibleItemRefs['asset-1'] = {
    scrollIntoView: (opts) => scrolled.push({ ...opts }),
  };

  const result = await h.navigateToBrowserItemById('asset-1', 'asset', {
    enterCollection: false,
    scroll: true,
  });

  assert.equal(result, asset);
  assert.equal(h.assetStore.selectedAsset, asset);
  assert.equal(h.stage.selectedItem, asset);
  assert.deepEqual(Array.from(h.stage.selectedItems), [asset]);
  assert.deepEqual(Array.from(h.stage.markedItems), ['asset-1']);
  assert.deepEqual(Array.from(h.stage.markedAssets), ['asset-1']);
  assert.deepEqual(Array.from(h.stage.markedCollections), []);
  assert.equal(h.stage.firstSelectedItemId, 'asset-1');
  assert.equal(h.stage.lastSelectedItemId, '');

  assert.equal(h.collectionStore.navigatedCollection, parentCollection);
  assert.equal(h.commonStore.navigatorMode, true);
  assert.equal(h.commonStore.activeWorkspace, 'Project');
  assert.equal(h.commonStore.viewSearchQuery, '');
  assert.equal(h.commonStore.resetFiltersCalls, 1);

  assert.equal(h.panes.showDetailsPane, true);
  assert.equal(h.panes.activeModal, 'assetDetails');

  const viewDetailsIdx = h.events.findIndex((e) => e.type === 'emit' && e.name === 'view-details');
  const tickIdx = h.events.findIndex((e) => e.type === 'tick');
  const hasRefresh = h.events.some((e) => e.type === 'emit' && e.name === 'refresh-browser');
  assert.ok(viewDetailsIdx >= 0 && tickIdx > viewDetailsIdx);
  assert.equal(hasRefresh, false);
  assert.deepEqual(scrolled, [{ behavior: 'smooth', block: 'center' }]);
});

test('collection navigation respects enterCollection false (Changes) vs true (default)', async () => {
  const rootParent = { id: 'col-parent', name: 'Episode01', type: 'collection', parent_id: '' };
  const targetCollection = { id: 'col-child', name: 'Shot010', type: 'collection', parent_id: 'col-parent' };

  const hChanges = createHarness({
    collections: { 'col-parent': rootParent, 'col-child': targetCollection },
  });
  await hChanges.navigateToBrowserItemById('col-child', 'collection', {
    enterCollection: false,
  });
  assert.equal(hChanges.collectionStore.navigatedCollection, rootParent);
  assert.equal(hChanges.collectionStore.selectedCollection, targetCollection);
  assert.equal(hChanges.stage.selectedItem, targetCollection);
  assert.deepEqual(Array.from(hChanges.stage.markedCollections), ['col-child']);
  assert.deepEqual(Array.from(hChanges.stage.markedAssets), []);
  assert.equal(hChanges.panes.activeModal, 'collectionDetails');

  const hDefault = createHarness({
    collections: { 'col-parent': rootParent, 'col-child': targetCollection },
  });
  await hDefault.navigateToBrowserItemById('col-child', 'collection');
  assert.equal(hDefault.collectionStore.navigatedCollection, targetCollection);
  assert.equal(hDefault.collectionStore.selectedCollection, targetCollection);
  assert.equal(hDefault.stage.selectedItem, targetCollection);
  assert.deepEqual(Array.from(hDefault.stage.markedCollections), ['col-child']);
  assert.deepEqual(Array.from(hDefault.stage.markedAssets), []);
  assert.equal(hDefault.panes.activeModal, 'collectionDetails');
});

test('handles root-level assets and preserves grid/columns or exits kanban viewMode', async () => {
  const rootAsset = { id: 'asset-root', name: 'readme', collection_id: '', type: 'asset' };
  const col = { id: 'col-1', name: 'Props', type: 'collection', parent_id: '' };
  const nestedAsset = { id: 'asset-nested', name: 'chair', collection_id: 'col-1', type: 'asset' };

  // Root-level asset keeps navigatedCollection null and navigatorMode false.
  const hRoot = createHarness({ assets: { 'asset-root': rootAsset } });
  hRoot.commonStore.navigatorMode = true;
  await hRoot.navigateToBrowserItem(rootAsset);
  assert.equal(hRoot.collectionStore.navigatedCollection, null);
  assert.equal(hRoot.commonStore.navigatorMode, false);

  // Root-level asset already at root emits hardRefresh after nextTick because watchers do not fire.
  const hAtRoot = createHarness({ assets: { 'asset-root': rootAsset } });
  await hAtRoot.navigateToBrowserItem(rootAsset);
  assert.equal(hAtRoot.collectionStore.navigatedCollection, null);
  assert.equal(hAtRoot.commonStore.navigatorMode, false);
  const rootTickIdx = hAtRoot.events.findIndex((e) => e.type === 'tick');
  const rootRefreshIdx = hAtRoot.events.findIndex((e) => e.type === 'emit' && e.name === 'refresh-browser');
  assert.ok(rootTickIdx >= 0 && rootRefreshIdx > rootTickIdx);
  assert.deepEqual({ ...hAtRoot.events[rootRefreshIdx].payload }, { hardRefresh: true });

  // Preserves grid viewMode and enables navigatorMode for nested asset.
  const hGrid = createHarness({ collections: { 'col-1': col } });
  hGrid.commonStore.viewMode = 'grid';
  await hGrid.navigateToBrowserItem(nestedAsset);
  assert.equal(hGrid.commonStore.viewMode, 'grid');
  assert.equal(hGrid.commonStore.navigatorMode, true);

  // Preserves columns viewMode, keeps navigatorMode false, and emits hardRefresh after nextTick.
  const hColumns = createHarness({ collections: { 'col-1': col } });
  hColumns.commonStore.viewMode = 'columns';
  await hColumns.navigateToBrowserItem(nestedAsset);
  assert.equal(hColumns.commonStore.viewMode, 'columns');
  assert.equal(hColumns.commonStore.navigatorMode, false);
  const colTickIdx = hColumns.events.findIndex((e) => e.type === 'tick');
  const colRefreshIdx = hColumns.events.findIndex((e) => e.type === 'emit' && e.name === 'refresh-browser');
  assert.ok(colTickIdx >= 0 && colRefreshIdx > colTickIdx);
  assert.deepEqual({ ...hColumns.events[colRefreshIdx].payload }, { hardRefresh: true });

  // Exits kanban to previousViewMode (or list when absent) and clears previousViewMode.
  const hKanbanPrev = createHarness({ collections: { 'col-1': col } });
  hKanbanPrev.commonStore.viewMode = 'kanban';
  hKanbanPrev.commonStore.previousViewMode = 'grid';
  await hKanbanPrev.navigateToBrowserItem(nestedAsset);
  assert.equal(hKanbanPrev.commonStore.viewMode, 'grid');
  assert.equal(hKanbanPrev.commonStore.previousViewMode, null);

  const hKanbanDefault = createHarness({ collections: { 'col-1': col } });
  hKanbanDefault.commonStore.viewMode = 'kanban';
  hKanbanDefault.commonStore.previousViewMode = null;
  hKanbanDefault.commonStore.defaultViewMode = 'list';
  await hKanbanDefault.navigateToBrowserItem(nestedAsset);
  assert.equal(hKanbanDefault.commonStore.viewMode, 'list');
  assert.equal(hKanbanDefault.commonStore.previousViewMode, null);
});

test('switches stage to browser and supports openDetails: false without emitting view-details', async () => {
  const col = { id: 'col-1', name: 'Scripts', type: 'collection', parent_id: '' };
  const asset = { id: 'asset-2', name: 'build', collection_id: 'col-1', type: 'asset' };
  const h = createHarness({
    assets: { 'asset-2': asset },
    collections: { 'col-1': col },
  });
  h.stage.activeStage = 'codeEditor';

  await h.navigateToBrowserItemById('asset-2', 'asset', { openDetails: false });

  assert.equal(h.stage.activeStage, 'browser');
  assert.equal(h.assetStore.selectedAsset, asset);
  assert.equal(h.stage.selectedItem, asset);
  assert.deepEqual(Array.from(h.stage.selectedItems), [asset]);
  assert.equal(h.panes.showDetailsPane, false);
  assert.equal(h.events.some((e) => e.type === 'pane'), false);
  assert.equal(h.events.some((e) => e.type === 'emit' && e.name === 'view-details'), false);
});

test('TimelineItem path lookup resolves asset via GetAssetByPath and opens assetDetails', async () => {
  const col = { id: 'col-1', name: 'Chars', type: 'collection', parent_id: '' };
  const asset = { id: 'asset-3', name: 'rig', collection_id: 'col-1', type: 'asset' };
  const scrolled = [];
  const h = createHarness({
    collections: { 'col-1': col },
    assetsByPath: { '/Chars/rig.blend': asset },
  });
  h.dndStore.visibleItemRefs['asset-3'] = {
    scrollIntoView: (opts) => scrolled.push({ ...opts }),
  };

  const result = await h.navigateToBrowserAssetByPath('/Chars/rig', '.blend', { scroll: true });

  assert.equal(result, asset);
  assert.equal(h.assetStore.selectedAsset, asset);
  assert.equal(h.stage.selectedItem, asset);
  assert.deepEqual(Array.from(h.stage.selectedItems), [asset]);
  assert.equal(h.panes.showDetailsPane, true);
  assert.equal(h.panes.activeModal, 'assetDetails');
  assert.deepEqual(scrolled, [{ behavior: 'smooth', block: 'center' }]);
});

test('hydrates partial asset missing status_short_name or file_path via GetAssetByID', async () => {
  const col = { id: 'col-1', name: 'Props', type: 'collection', parent_id: '' };
  const partialAsset = { id: 'asset-4', name: 'well', collection_id: 'col-1', type: 'asset' };
  const fullAsset = {
    id: 'asset-4',
    name: 'well',
    collection_id: 'col-1',
    type: 'asset',
    status_short_name: 'wip',
    file_path: '/Assets/props/exterior/well/well.blend',
    file_status: 'modified',
  };
  const h = createHarness({
    assets: { 'asset-4': fullAsset },
    collections: { 'col-1': col },
  });

  const result = await h.navigateToBrowserItem(partialAsset, { itemType: 'asset' });

  assert.equal(result, fullAsset);
  assert.equal(h.assetStore.selectedAsset, fullAsset);
  assert.equal(h.stage.selectedItem, fullAsset);
  assert.equal(h.stage.selectedItem.file_path, '/Assets/props/exterior/well/well.blend');
  assert.equal(h.stage.selectedItem.file_status, 'modified');
  assert.equal(h.stage.selectedItem.status_short_name, 'wip');
});
