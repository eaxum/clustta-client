import { nextTick } from 'vue';
import emitter from '@/lib/mitt';
import { AssetService, CollectionService } from '@/services';
import { useCollectionStore } from '@/stores/collections';
import { useCommonStore } from '@/stores/common';
import { useDndStore } from '@/stores/dnd';
import { usePaneStore } from '@/stores/panes';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';

// Waits briefly for a browser item DOM node to mount and scrolls it into view.
export async function scrollBrowserItemIntoView(itemId, { attempts = 10, intervalMs = 50 } = {}) {
  if (!itemId) return false;
  const dndStore = useDndStore();
  const findElement = () => dndStore.visibleItemRefs?.[itemId] || dndStore.itemRefs?.[itemId] || null;

  await nextTick();
  let element = findElement();
  for (let attempt = 0; !element && attempt < attempts; attempt++) {
    await new Promise((resolve) => setTimeout(resolve, intervalMs));
    await nextTick();
    element = findElement();
  }

  if (!element || typeof element.scrollIntoView !== 'function') return false;
  element.scrollIntoView({ behavior: 'smooth', block: 'center' });
  return true;
}

// Navigates to an asset or collection in the browser, synchronizes stage selection, and opens details.
export async function navigateToBrowserItem(item, options = {}) {
  if (!item?.id) return null;

  const {
    itemType = item?.type === 'collection' ? 'collection' : 'asset',
    projectUri,
    parentCollection = undefined,
    enterCollection = true,
    resetFilters = true,
    viewMode = undefined,
    switchStage = true,
    openDetails = true,
    refreshBrowser = true,
    scroll = false,
    scrollOptions = undefined,
  } = options;

  const collectionStore = useCollectionStore();
  const commonStore = useCommonStore();
  const panes = usePaneStore();
  const projectStore = useProjectStore();
  const stage = useStageStore();

  const resolvedProjectUri = projectUri || projectStore.activeProject?.uri;
  const resolvedType = itemType === 'collection' ? 'collection' : 'asset';
  const isCollection = resolvedType === 'collection';

  let resolvedItem = item;
  if (
    !isCollection
    && resolvedProjectUri
    && (!resolvedItem.status_short_name || (!resolvedItem.is_link && !resolvedItem.file_path))
  ) {
    const hydratedAsset = await AssetService.GetAssetByID(resolvedProjectUri, resolvedItem.id);
    if (hydratedAsset?.id) resolvedItem = hydratedAsset;
  }

  const normalizedItem = resolvedItem.type === resolvedType
    ? resolvedItem
    : { ...resolvedItem, type: resolvedType };

  let targetCollection = null;
  if (isCollection && enterCollection) {
    targetCollection = normalizedItem;
  } else if (parentCollection !== undefined) {
    targetCollection = parentCollection || null;
  } else {
    const parentId = isCollection ? normalizedItem.parent_id : normalizedItem.collection_id;
    if (parentId) {
      if (!resolvedProjectUri) {
        throw new Error('No active project available for item navigation.');
      }
      targetCollection = (await CollectionService.GetCollectionByID(resolvedProjectUri, parentId)) || null;
    }
  }

  if (resetFilters) {
    const pickNonKanban = (mode) => (mode && mode !== 'kanban' ? mode : '');
    const targetViewMode = pickNonKanban(viewMode)
      || pickNonKanban(commonStore.viewMode)
      || pickNonKanban(commonStore.previousViewMode)
      || pickNonKanban(commonStore.defaultViewMode)
      || 'list';
    if (commonStore.viewMode === 'kanban') {
      commonStore.previousViewMode = null;
    }
    commonStore.activeWorkspace = 'Project';
    commonStore.viewSearchQuery = '';
    commonStore.resetFilters();
    commonStore.applyViewMode(targetViewMode);
  }

  const wasBrowserActive = stage.activeStage === 'browser';
  if (switchStage && !wasBrowserActive) {
    stage.setStageVisibility('browser', true);
  }

  const previousNavigatedCollection = collectionStore.navigatedCollection;
  const previousNavigatorMode = commonStore.navigatorMode;
  const nextNavigatorMode = Boolean(targetCollection) && commonStore.viewMode !== 'columns';

  collectionStore.navigateToCollection(targetCollection);
  commonStore.navigatorMode = nextNavigatorMode;

  stage.selectItem(normalizedItem, resolvedType, true);
  stage.selectedItem = normalizedItem;
  stage.selectedItems = [normalizedItem];
  stage.firstSelectedItemId = normalizedItem.id;
  stage.lastSelectedItemId = '';
  stage.markedItems = [normalizedItem.id];
  stage.markedAssets = isCollection ? [] : [normalizedItem.id];
  stage.markedCollections = isCollection ? [normalizedItem.id] : [];

  if (openDetails) {
    const detailPaneName = isCollection ? 'collectionDetails' : 'assetDetails';
    panes.showDetailsPane = true;
    panes.setPaneVisibility(detailPaneName, true);
    emitter.emit('view-details');
  }

  const stageMountedFreshBrowser = switchStage && !wasBrowserActive;
  const watcherTriggeredRefresh = wasBrowserActive && (
    (nextNavigatorMode && previousNavigatedCollection !== targetCollection)
    || previousNavigatorMode !== nextNavigatorMode
  );

  await nextTick();
  if (refreshBrowser && !stageMountedFreshBrowser && !watcherTriggeredRefresh) {
    emitter.emit('refresh-browser', { hardRefresh: true });
  }
  if (scroll) await scrollBrowserItemIntoView(normalizedItem.id, scrollOptions);

  return normalizedItem;
}

// Fetches an asset or collection by ID and navigates to it in the browser.
export async function navigateToBrowserItemById(itemId, itemType = 'asset', options = {}) {
  if (!itemId) return null;
  const resolvedProjectUri = options.projectUri || useProjectStore().activeProject?.uri;
  if (!resolvedProjectUri) return null;

  const isCollection = itemType === 'collection';
  const item = isCollection
    ? await CollectionService.GetCollectionByID(resolvedProjectUri, itemId)
    : await AssetService.GetAssetByID(resolvedProjectUri, itemId);
  if (!item?.id) return null;

  return navigateToBrowserItem(item, {
    ...options,
    itemType: isCollection ? 'collection' : 'asset',
    projectUri: resolvedProjectUri,
  });
}

// Fetches an asset by path and extension and navigates to it in the browser.
export async function navigateToBrowserAssetByPath(assetPath, extension = '', options = {}) {
  if (!assetPath) return null;
  const resolvedProjectUri = options.projectUri || useProjectStore().activeProject?.uri;
  if (!resolvedProjectUri) return null;

  const asset = await AssetService.GetAssetByPath(resolvedProjectUri, assetPath, extension);
  if (!asset?.id) return null;

  return navigateToBrowserItem(asset, {
    ...options,
    itemType: 'asset',
    projectUri: resolvedProjectUri,
  });
}
