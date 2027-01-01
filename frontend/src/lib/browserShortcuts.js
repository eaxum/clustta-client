export const BROWSER_SHORTCUT_KEYS = Object.freeze({
  i: 'viewDetails',
  d: 'viewDependencies',
  s: 'toggleStar',
  w: 'toggleWatch',
  c: 'viewCheckpoints',
  g: 'openDependencyGraph',
  a: 'openAssignMenu',
});

const EDITABLE_TAGS = new Set(['INPUT', 'TEXTAREA', 'SELECT']);
const TRACKED_ASSET_TYPES = new Set(['asset', 'resource']);

// Returns whether the element accepts text or form input.
export const isEditableElement = (element) => {
  if (!element) return false;
  const tagName = String(element.tagName || '').toUpperCase();
  if (EDITABLE_TAGS.has(tagName)) return true;
  if (element.isContentEditable) return true;
  if (typeof element.matches === 'function' && element.matches('[contenteditable="true"]')) return true;
  if (typeof element.closest === 'function' && element.closest('[contenteditable="true"]')) return true;
  return false;
};

// Returns whether a keydown event should be ignored by single-key browser shortcuts.
export const shouldIgnoreShortcutEvent = (event, context = {}) => {
  if (!event || event.repeat || event.isComposing) return true;
  if (event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return true;
  if (context.activeStage !== 'browser') return true;
  if (context.operationActive || !context.assetsLoaded) return true;
  if (context.hasActiveModal || context.hasActiveMenu || context.kanbanView) return true;
  if (isEditableElement(event.target) || isEditableElement(context.activeElement)) return true;
  return false;
};

// Resolves a key string to a browser shortcut action name, or null if unmapped.
export const resolveBrowserShortcutAction = (key) => {
  const normalized = String(key || '').toLowerCase();
  return BROWSER_SHORTCUT_KEYS[normalized] || null;
};

// Resolves selected browser items across list, grid, and column views.
export const resolveSelectedBrowserItems = (stage = {}) => {
  const markedIds = Array.isArray(stage.markedItems) ? stage.markedItems : [];
  const selectedList = Array.isArray(stage.selectedItems) ? stage.selectedItems : [];
  const itemsById = new Map();

  for (const item of selectedList) {
    if (item?.id) itemsById.set(item.id, item);
  }

  const items = [];
  for (const id of markedIds) {
    const matched = itemsById.get(id) || (stage.selectedItem?.id === id ? stage.selectedItem : null);
    if (matched) items.push(matched);
  }

  const singleItem = markedIds.length === 1 ? (items[0] || null) : null;
  const singleType = singleItem?.type || singleItem?.item_type || '';
  const singleAsset = TRACKED_ASSET_TYPES.has(singleType) ? singleItem : null;
  const singleCollection = singleType === 'collection' ? singleItem : null;
  const assetsOnly = items.length > 0 && items.length === markedIds.length && items.every((item) => {
    const itemType = item?.type || item?.item_type || '';
    return TRACKED_ASSET_TYPES.has(itemType);
  });

  return {
    items,
    singleItem,
    singleAsset,
    singleCollection,
    assetsOnly,
  };
};

// Builds the dashboardStore.toggleStar payload for a tracked asset or collection.
export const buildStarPayload = (item, project, studio) => {
  if (!item?.id) return null;
  const itemType = item.type || item.item_type || '';
  const isCollection = itemType === 'collection';

  return {
    id: item.id,
    item_type: isCollection ? 'collection' : 'asset',
    studio_id: studio?.id || (studio?.name === 'Personal' ? 'personal' : ''),
    studio_name: studio?.name || 'Personal',
    project_id: project?.id || '',
    project_name: project?.name || '',
    name: isCollection
      ? (item.name || 'Collection')
      : (item.name ? `${item.name}${item.extension || ''}` : 'Untitled'),
    local_path: isCollection
      ? (item.file_path || '')
      : (item.pointer || item.file_path || ''),
    remote_uri: project?.uri || '',
  };
};
