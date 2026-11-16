<template>
  <section v-if="entries.length" class="build-section">
    <button type="button" class="section-header" @click="$emit('toggle')">
      <img :src="getAppIcon('chevron-right')" alt="" :class="{ expanded }" />
      <span>{{ title }}</span>
      <span class="section-count">{{ selectedCount }} of {{ entries.length }}</span>
    </button>
    <div v-if="expanded" class="build-list">
      <AssetItem v-for="entry in entries" :key="`${entry.asset_id}-${entry.checkpoint_id}`"
        :item="assetItem(entry.asset_id)" :showBadge="false">
        <template #persistent>
          <span v-if="entry.requires_overwrite" class="build-status build-warning"
            v-tooltip="'Locally modified - will be overwritten'" aria-label="Locally modified">
            <img class="small-icons" :src="getAppIcon('alert')" alt="" />
          </span>
          <span class="build-version" v-tooltip="entryRequirement(entry)">
            <span>{{ entryRequirement(entry) }}</span>
          </span>
          <CheckBox :modelValue="selectedAssetIds.has(entry.asset_id)" :disabled="isBuilding"
            :ariaLabel="`Download ${assetItem(entry.asset_id).name}`"
            @update:modelValue="$emit('toggle-entry', entry.asset_id)" />
        </template>
      </AssetItem>
    </div>
  </section>
</template>

<script setup>
import { computed } from 'vue';
import AssetItem from '@/instances/desktop/components/AssetItem.vue';
import CheckBox from '@/instances/common/components/CheckBox.vue';
import { useIconStore } from '@/stores/icons';

const props = defineProps({
  title: { type: String, required: true },
  entries: { type: Array, required: true },
  expanded: { type: Boolean, required: true },
  assetsById: { type: Map, required: true },
  selectedAssetIds: { type: Set, required: true },
  isBuilding: { type: Boolean, default: false },
  entryRequirement: { type: Function, required: true },
});

defineEmits(['toggle', 'toggle-entry']);

const iconStore = useIconStore();
const getAppIcon = iconName => iconStore.getAppIcon(iconName);
const assetItem = assetId => props.assetsById.get(assetId) || { name: 'Loading asset...' };
const selectedCount = computed(() => props.entries.filter(entry => props.selectedAssetIds.has(entry.asset_id)).length);
</script>

<style scoped>
.build-section + .build-section {
  margin-top: .75rem;
}

.section-header {
  display: flex;
  align-items: center;
  width: 100%;
  gap: .65rem;
  padding: .7rem .8rem;
  border: 1px solid var(--border);
  border-radius: var(--normal-radius);
  background: var(--surface-2);
  color: var(--text);
  cursor: pointer;
  font-weight: 500;
  text-align: left;
}

.section-header img {
  width: 14px;
  height: 14px;
  transition: transform var(--motion-duration-standard) ease;
}

.section-header img.expanded {
  transform: rotate(90deg);
}

.section-count {
  margin-left: auto;
  color: var(--text-muted);
  font-size: .8rem;
  font-weight: 400;
}

.build-list {
  display: flex;
  flex-direction: column;
  gap: .5rem;
  padding: .5rem 0 0 1.25rem;
}

.build-version,
.build-status {
  display: inline-flex;
  align-items: center;
  gap: .35rem;
  color: var(--text-muted);
}

.build-version {
  max-width: 180px;
  padding: .25rem .5rem;
  border: 1px solid var(--border);
  border-radius: 999px;
  background-color: var(--surface-3);
  color: var(--text);
  font-size: .8rem;
  font-weight: 500;
}

.build-version span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.build-status {
  padding: .25rem;
}

.build-status img {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
}

.build-warning {
  color: var(--warning);
}

@media (max-width: 480px) {
  .build-version {
    max-width: 110px;
  }
}
</style>
