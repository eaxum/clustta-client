<template>
  <div v-if="hasMissingTypes" class="missing-types-alert">
    <div class="alert-icon">
      <img class="small-icons" :src="getAppIcon('alert')" alt="" />
    </div>

    <div class="alert-content">
      <div class="alert-title">{{ $t('integrations.missingTypesTitle') }}</div>
      <div class="alert-description">{{ $t('integrations.missingTypesDescription', { name: integrationName }) }}</div>
      <div v-if="expanded" class="missing-type-pills">
        <div v-for="typeItem in missingTypes" :key="typeItem.external_id" class="missing-type-pill">
          <img :src="getTypeIcon(typeItem.suggested_icon)" alt="" class="small-icons type-icon"
            @error="useFallbackTypeIcon($event, typeItem.type_category)" />
          <span class="type-name">{{ typeItem.external_name }}</span>
          <span class="type-category">
            {{ typeItem.type_category === 'collection' ? $t('integrations.collectionType') : $t('integrations.assetType') }}
          </span>
        </div>
      </div>
    </div>

    <ActionButton :icon="getAppIcon(expanded ? 'chevron-up' : 'chevron-down')"
      :ariaLabel="$t(expanded ? 'integrations.hideNewTypes' : 'integrations.showNewTypes')"
      v-tooltip="$t(expanded ? 'integrations.hideNewTypes' : 'integrations.showNewTypes')"
      :buttonFunction="toggleExpanded" />
  </div>
</template>

<script setup>
// imports
import { computed, ref } from 'vue';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';

// stores
import { useIconStore } from '@/stores/icons';

const iconStore = useIconStore();

// props
const props = defineProps({
  integrationName: { type: String, default: 'external system' },
  missingTypes: { type: Array, default: () => [] },
});

// refs
const expanded = ref(false);

// computed
// Whether there are any missing types.
const hasMissingTypes = computed(() => {
  return props.missingTypes.length > 0;
});

// methods
// Returns the app icon path.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Returns the type icon path.
const getTypeIcon = (iconName) => {
  const normalizedIconName = (iconName || 'other').trim().toLowerCase();
  return `/types-icons/${encodeURIComponent(normalizedIconName)}.svg`;
};

const toggleExpanded = () => {
  expanded.value = !expanded.value;
};

const useFallbackTypeIcon = (event, typeCategory) => {
  event.target.onerror = null;
  event.target.src = getAppIcon(typeCategory === 'collection' ? 'folder' : 'file');
};
</script>

<style scoped>
.missing-types-alert {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 12px 16px;
  background: color-mix(in srgb, var(--warning) 10%, transparent);
  border: 1px solid color-mix(in srgb, var(--warning) 45%, transparent);
  border-radius: var(--normal-radius);
}

.alert-icon {
  flex-shrink: 0;
}

.alert-icon img {
  width: 20px;
  height: 20px;
}

.alert-content {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.alert-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.alert-description {
  font-size: 12px;
  color: var(--text-muted);
}

.missing-type-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 6px;
}

.missing-type-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 8px;
  background: var(--surface-3);
  border: var(--transparent-line);
  border-radius: var(--large-radius);
  color: var(--text);
}

.type-icon {
  width: 16px;
  height: 16px;
}

.type-name {
  font-size: 12px;
  font-weight: 500;
  color: var(--text);
}

.type-category {
  font-size: 10px;
  color: var(--text-muted);
}
</style>
