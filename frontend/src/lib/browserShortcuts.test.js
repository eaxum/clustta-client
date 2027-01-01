import test from 'node:test';
import assert from 'node:assert/strict';
import {
  buildStarPayload,
  isEditableElement,
  resolveBrowserShortcutAction,
  resolveSelectedBrowserItems,
  shouldIgnoreShortcutEvent,
} from './browserShortcuts.js';

const baseContext = () => ({
  activeStage: 'browser',
  operationActive: false,
  assetsLoaded: true,
  hasActiveModal: false,
  hasActiveMenu: false,
  kanbanView: false,
  activeElement: null,
});

const baseEvent = (overrides = {}) => ({
  key: 'i',
  repeat: false,
  isComposing: false,
  ctrlKey: false,
  metaKey: false,
  altKey: false,
  shiftKey: false,
  target: null,
  ...overrides,
});

test('isEditableElement detects form and contenteditable elements', () => {
  assert.equal(isEditableElement({ tagName: 'INPUT' }), true);
  assert.equal(isEditableElement({ tagName: 'textarea' }), true);
  assert.equal(isEditableElement({ tagName: 'SELECT' }), true);
  assert.equal(isEditableElement({ tagName: 'DIV', isContentEditable: true }), true);
  assert.equal(
    isEditableElement({
      tagName: 'SPAN',
      closest: (selector) => (selector === '[contenteditable="true"]' ? {} : null),
    }),
    true,
  );
  assert.equal(isEditableElement({ tagName: 'DIV', isContentEditable: false }), false);
  assert.equal(isEditableElement(null), false);
});

test('shouldIgnoreShortcutEvent blocks modifiers, repeat, composing, and inactive states', () => {
  assert.equal(shouldIgnoreShortcutEvent(baseEvent(), baseContext()), false);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent({ repeat: true }), baseContext()), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent({ isComposing: true }), baseContext()), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent({ ctrlKey: true }), baseContext()), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent({ metaKey: true }), baseContext()), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent({ altKey: true }), baseContext()), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent({ shiftKey: true }), baseContext()), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent({ target: { tagName: 'INPUT' } }), baseContext()), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent(), { ...baseContext(), activeElement: { tagName: 'TEXTAREA' } }), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent(), { ...baseContext(), activeStage: 'codeEditor' }), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent(), { ...baseContext(), operationActive: true }), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent(), { ...baseContext(), assetsLoaded: false }), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent(), { ...baseContext(), hasActiveModal: true }), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent(), { ...baseContext(), hasActiveMenu: true }), true);
  assert.equal(shouldIgnoreShortcutEvent(baseEvent(), { ...baseContext(), kanbanView: true }), true);
});

test('resolveBrowserShortcutAction normalizes case and ignores unmapped keys', () => {
  assert.equal(resolveBrowserShortcutAction('i'), 'viewDetails');
  assert.equal(resolveBrowserShortcutAction('I'), 'viewDetails');
  assert.equal(resolveBrowserShortcutAction('D'), 'viewDependencies');
  assert.equal(resolveBrowserShortcutAction('s'), 'toggleStar');
  assert.equal(resolveBrowserShortcutAction('w'), 'toggleWatch');
  assert.equal(resolveBrowserShortcutAction('C'), 'viewCheckpoints');
  assert.equal(resolveBrowserShortcutAction('g'), 'openDependencyGraph');
  assert.equal(resolveBrowserShortcutAction('A'), 'openAssignMenu');
  assert.equal(resolveBrowserShortcutAction('x'), null);
  assert.equal(resolveBrowserShortcutAction(''), null);
});

test('resolveSelectedBrowserItems handles empty, single, multi, mixed, and fallback selections', () => {
  const asset1 = { id: 'a1', type: 'asset', name: 'Hero' };
  const asset2 = { id: 'a2', type: 'resource', name: 'Ref' };
  const collection1 = { id: 'c1', type: 'collection', name: 'Chars' };

  const empty = resolveSelectedBrowserItems({ markedItems: [], selectedItems: [] });
  assert.deepEqual(empty.items, []);
  assert.equal(empty.singleItem, null);
  assert.equal(empty.assetsOnly, false);

  const singleAsset = resolveSelectedBrowserItems({ markedItems: ['a1'], selectedItems: [asset1] });
  assert.equal(singleAsset.singleAsset, asset1);
  assert.equal(singleAsset.singleCollection, null);
  assert.equal(singleAsset.assetsOnly, true);

  const singleCollection = resolveSelectedBrowserItems({ markedItems: ['c1'], selectedItems: [collection1] });
  assert.equal(singleCollection.singleCollection, collection1);
  assert.equal(singleCollection.singleAsset, null);
  assert.equal(singleCollection.assetsOnly, false);

  const multiAsset = resolveSelectedBrowserItems({ markedItems: ['a1', 'a2'], selectedItems: [asset1, asset2] });
  assert.equal(multiAsset.singleItem, null);
  assert.equal(multiAsset.items.length, 2);
  assert.equal(multiAsset.assetsOnly, true);

  const mixed = resolveSelectedBrowserItems({ markedItems: ['a1', 'c1'], selectedItems: [asset1, collection1] });
  assert.equal(mixed.singleItem, null);
  assert.equal(mixed.assetsOnly, false);

  const fallback = resolveSelectedBrowserItems({ markedItems: ['a1'], selectedItems: [], selectedItem: asset1 });
  assert.equal(fallback.singleAsset, asset1);
  assert.equal(fallback.assetsOnly, true);
});

test('buildStarPayload formats asset, web link, and collection payloads', () => {
  const project = { id: 'proj-1', name: 'Film', uri: 'file:///film' };
  const studio = { id: 'studio-1', name: 'Main Studio' };

  const assetPayload = buildStarPayload(
    { id: 'a1', type: 'asset', name: 'Hero', extension: '.blend', file_path: '/film/hero.blend' },
    project,
    studio,
  );
  assert.equal(assetPayload.item_type, 'asset');
  assert.equal(assetPayload.name, 'Hero.blend');
  assert.equal(assetPayload.local_path, '/film/hero.blend');
  assert.equal(assetPayload.studio_id, 'studio-1');

  const linkPayload = buildStarPayload(
    { id: 'a2', type: 'asset', name: 'Docs', pointer: 'https://example.com', file_path: '' },
    project,
    { name: 'Personal' },
  );
  assert.equal(linkPayload.local_path, 'https://example.com');
  assert.equal(linkPayload.studio_id, 'personal');

  const collectionPayload = buildStarPayload(
    { id: 'c1', type: 'collection', name: 'Characters', file_path: '/film/characters' },
    project,
    studio,
  );
  assert.equal(collectionPayload.item_type, 'collection');
  assert.equal(collectionPayload.name, 'Characters');
  assert.equal(collectionPayload.local_path, '/film/characters');

  assert.equal(buildStarPayload(null, project, studio), null);
});
