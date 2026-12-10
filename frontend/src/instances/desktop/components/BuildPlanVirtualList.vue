<template>
  <div class="build-plan-virtual-list" :style="{ height: `${listHeight}px` }" @scroll="handleScroll">
    <div class="build-plan-spacer" :style="{ height: `${totalHeight}px` }">
      <div class="build-plan-window" :style="{ transform: `translateY(${startOffset}px)` }">
        <div v-for="row in visibleRows" :key="row.key" class="build-plan-row">
          <button v-if="row.kind === 'section'" type="button" class="plan-header section-header"
            @click="$emit('toggle-section', row.section)">
            <img :src="getAppIcon('chevron-right')" alt="" :class="{ expanded: row.expanded }" />
            <span class="header-name">{{ row.title }}</span>
            <span class="header-count">{{ selectedCount(row.entries) }} of {{ row.entries.length }}</span>
          </button>

          <button v-else-if="row.kind === 'collection'" type="button" class="plan-header collection-header"
            @click="toggleCollection(row.id)">
            <img :src="getAppIcon('chevron-right')" alt=""
              :class="{ expanded: expandedCollections.has(row.id) }" />
            <span class="header-name">{{ row.name }}</span>
            <span class="header-count">{{ selectedCount(row.entries) }} of {{ row.entries.length }}</span>
          </button>

          <div v-else class="asset-row" :class="{ 'collection-asset-row': row.inCollection }">
            <AssetItem :item="assetItem(row.entry)" :showBadge="false">
              <template #persistent>
                <span v-if="row.entry.requires_overwrite" class="build-status build-warning"
                  v-tooltip="'Locally modified - will be overwritten'" aria-label="Locally modified">
                  <img class="small-icons" :src="getAppIcon('alert')" alt="" />
                </span>
                <span class="build-version" v-tooltip="entryRequirement(row.entry)">
                  <span>{{ entryRequirement(row.entry) }}</span>
                </span>
                <CheckBox :modelValue="selectedAssetIds.has(row.entry.asset_id)" :disabled="isBuilding"
                  :ariaLabel="`Download ${row.entry.asset_name}`"
                  @update:modelValue="$emit('toggle-entry', row.entry.asset_id)" />
              </template>
            </AssetItem>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref, watch } from 'vue';
import AssetItem from '@/instances/desktop/components/AssetItem.vue';
import CheckBox from '@/instances/common/components/CheckBox.vue';
import { useIconStore } from '@/stores/icons';

const ROW_HEIGHT = 50;
const MAX_LIST_HEIGHT = 420;
const RENDER_BUFFER = 8;
const SECTION_DEFINITIONS = [
  { id: 'root', title: 'Selected asset', matches: entry => entry.dependency_depth === 0 },
  { id: 'direct', title: 'Direct dependencies', matches: entry => entry.dependency_depth === 1 },
  { id: 'transitive', title: 'Transitive dependencies', matches: entry => entry.dependency_depth > 1 },
];

const props = defineProps({
  entries: { type: Array, required: true },
  expandedSections: { type: Object, required: true },
  selectedAssetIds: { type: Set, required: true },
  isBuilding: { type: Boolean, default: false },
  entryRequirement: { type: Function, required: true },
  extensionIcons: { type: Map, required: true },
});

defineEmits(['toggle-section', 'toggle-entry']);

const iconStore = useIconStore();
const expandedCollections = ref(new Set());
const scrollTop = ref(0);

const groupedEntries = entries => {
  const standalone = [];
  const collections = new Map();
  for (const entry of entries) {
    if (!entry.dependency_collection_id) {
      standalone.push(entry);
      continue;
    }
    const existing = collections.get(entry.dependency_collection_id) || {
      id: entry.dependency_collection_id,
      name: entry.dependency_collection_name || 'Collection dependency',
      entries: [],
    };
    existing.entries.push(entry);
    collections.set(existing.id, existing);
  }
  return { standalone, collections: [...collections.values()] };
};

const rows = computed(() => {
  const result = [];
  for (const section of SECTION_DEFINITIONS) {
    const entries = props.entries.filter(section.matches);
    if (!entries.length) continue;
    const expanded = props.expandedSections[section.id];
    result.push({
      key: `section-${section.id}`,
      kind: 'section',
      section: section.id,
      title: section.title,
      entries,
      expanded,
    });
    if (!expanded) continue;

    const grouped = groupedEntries(entries);
    for (const entry of grouped.standalone) {
      result.push({
        key: `asset-${section.id}-${entry.asset_id}-${entry.checkpoint_id}`,
        kind: 'asset',
        entry,
        inCollection: false,
      });
    }
    for (const collection of grouped.collections) {
      result.push({
        key: `collection-${section.id}-${collection.id}`,
        kind: 'collection',
        ...collection,
      });
      if (!expandedCollections.value.has(collection.id)) continue;
      for (const entry of collection.entries) {
        result.push({
          key: `collection-asset-${section.id}-${collection.id}-${entry.asset_id}-${entry.checkpoint_id}`,
          kind: 'asset',
          entry,
          inCollection: true,
        });
      }
    }
  }
  return result;
});

const listHeight = computed(() => Math.min(rows.value.length * ROW_HEIGHT, MAX_LIST_HEIGHT));
const totalHeight = computed(() => rows.value.length * ROW_HEIGHT);
const firstVisibleIndex = computed(() => Math.max(0, Math.floor(scrollTop.value / ROW_HEIGHT) - RENDER_BUFFER));
const visibleCount = computed(() => Math.ceil(listHeight.value / ROW_HEIGHT) + RENDER_BUFFER * 2);
const visibleRows = computed(() => rows.value.slice(firstVisibleIndex.value, firstVisibleIndex.value + visibleCount.value));
const startOffset = computed(() => firstVisibleIndex.value * ROW_HEIGHT);

const getAppIcon = iconName => iconStore.getAppIcon(iconName);
const normalizeExtension = extension => extension?.toLowerCase().replace(/^\./, '') || '';
const assetItem = entry => ({
  id: entry.asset_id,
  name: entry.asset_name || entry.asset_id,
  extension: entry.asset_extension || '',
  icon: props.extensionIcons.get(normalizeExtension(entry.asset_extension)) || '',
});
const selectedCount = entries => entries.filter(entry => props.selectedAssetIds.has(entry.asset_id)).length;
const toggleCollection = collectionId => {
  const next = new Set(expandedCollections.value);
  if (next.has(collectionId)) next.delete(collectionId);
  else next.add(collectionId);
  expandedCollections.value = next;
};
const handleScroll = event => {
  scrollTop.value = event.target.scrollTop;
};

watch(totalHeight, height => {
  const maximumScrollTop = Math.max(0, height - listHeight.value);
  scrollTop.value = Math.min(scrollTop.value, maximumScrollTop);
});
</script>

<style>
.build-plan-virtual-list {
  position: relative;
  width: 100%;
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-gutter: stable;
  scrollbar-width: thin;
  scrollbar-color: var(--surface-4) transparent;
}

.build-plan-virtual-list::-webkit-scrollbar {
  width: 4px;
}

.build-plan-virtual-list::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.build-plan-virtual-list .build-plan-spacer {
  position: relative;
}

.build-plan-virtual-list .build-plan-window {
  position: absolute;
  top: 0;
  right: 0;
  left: 0;
}

.build-plan-virtual-list .build-plan-row {
  height: 50px;
  padding-bottom: 6px;
  box-sizing: border-box;
}

.build-plan-virtual-list .plan-header {
  appearance: none;
  display: flex;
  align-items: center;
  width: 100%;
  height: 44px;
  min-width: 0;
  gap: .65rem;
  padding: 0 .8rem;
  border: 1px solid var(--border);
  border-radius: var(--normal-radius);
  color: var(--text);
  cursor: pointer;
  font: inherit;
  font-weight: 500;
  text-align: left;
}

.build-plan-virtual-list .section-header {
  background-color: var(--surface-2);
}

.build-plan-virtual-list .collection-header {
  margin-left: 1.25rem;
  width: calc(100% - 1.25rem);
  background-color: var(--surface-3);
  font-size: .85rem;
}

.build-plan-virtual-list .plan-header:hover {
  background-color: var(--surface-4);
}

.build-plan-virtual-list .plan-header img {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  transition: transform var(--motion-duration-standard) ease;
}

.build-plan-virtual-list .plan-header img.expanded {
  transform: rotate(90deg);
}

.build-plan-virtual-list .header-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.build-plan-virtual-list .header-count {
  margin-left: auto;
  flex-shrink: 0;
  color: var(--text-muted);
  font-size: .8rem;
  font-weight: 400;
}

.build-plan-virtual-list .asset-row {
  height: 44px;
  padding-left: 1.25rem;
  box-sizing: border-box;
}

.build-plan-virtual-list .collection-asset-row {
  padding-left: 2.5rem;
}

.build-plan-virtual-list .build-version,
.build-plan-virtual-list .build-status {
  display: inline-flex;
  align-items: center;
  gap: .35rem;
  color: var(--text-muted);
}

.build-plan-virtual-list .build-version {
  max-width: 180px;
  padding: .25rem .5rem;
  border: 1px solid var(--border);
  border-radius: var(--pill-radius);
  background-color: var(--surface-3);
  color: var(--text);
  font-size: .8rem;
  font-weight: 500;
}

.build-plan-virtual-list .build-version span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.build-plan-virtual-list .build-status {
  padding: .25rem;
}

.build-plan-virtual-list .build-status img {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
}

.build-plan-virtual-list .build-warning {
  color: var(--warning);
}

@media (max-width: 480px) {
  .build-plan-virtual-list .build-version {
    max-width: 110px;
  }
}
</style>
