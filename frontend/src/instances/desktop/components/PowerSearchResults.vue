<template>
  <section class="power-search-results" :aria-busy="loading">
    <!-- <h3 class="search-heading">{{ heading }}</h3> -->
    <div v-if="error" class="search-status" role="alert">
      <span>{{ $t('powerSearch.failed') }}</span>
      <button class="search-link" type="button" @click="$emit('retry')">{{ $t('powerSearch.retry') }}</button>
    </div>
    <div v-if="incomplete" class="search-status" role="status">{{ $t('powerSearch.incomplete') }}</div>
    <div v-if="loading && !results.length" class="search-status" role="status">{{ $t('powerSearch.searching') }}</div>
    <div v-else-if="!results.length && !error" class="search-status">{{ $t('powerSearch.noResults') }}</div>
    <div v-else class="search-list">
      <div
        v-for="item in results"
        :key="`${item.project_uri}:${item.item_type}:${item.id}`"
        class="search-result"
      >
        <button
          type="button"
          class="search-result-main"
          :disabled="opening"
          v-tooltip="item.path || item.name"
          @dblclick="launch(item)"
          @keydown.enter.prevent="launch(item)"
          @keydown.space.prevent="launch(item)"
        >
          <img :src="itemIcon(item)" class="result-icon" :class="{ 'no-filter': item.item_type === 'asset' }" alt="" />
          <span class="result-content">
            <span class="result-name">{{ item.name }}{{ item.extension }}</span>
            <span class="result-location">
              {{ item.studio_name }}<template v-if="item.item_type !== 'project'"> / {{ item.project_name }}{{ item.path }}</template>
            </span>
          </span>
          <span class="result-type">{{ $t(`powerSearch.${item.item_type}`) }}</span>
        </button>
        <div class="search-result-actions">
          <ActionButton
            :icon="iconStore.getAppIcon('file-search')"
            :ariaLabel="$t('components.changeItem.goToItem')"
            v-tooltip="$t('components.changeItem.goToItem')"
            :isDisabled="opening"
            :buttonFunction="() => goToItem(item)"
          />
        </div>
      </div>
    </div>
    <button v-if="hasMore" class="search-link more-results" type="button" :disabled="loading" @click="$emit('load-more')">
      {{ $t('powerSearch.loadMore') }}
    </button>
    <div v-if="truncated" class="search-status">{{ $t('powerSearch.truncated') }}</div>
    <div v-if="loading && results.length" class="search-status" role="status">{{ $t('powerSearch.searching') }}</div>
  </section>
</template>

<script setup>
import { reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useAssetLauncher } from '@/composables/useAssetLauncher';
import { launchPowerSearchResult, openPowerSearchResult } from '@/lib/powerSearchNavigation';

const props = defineProps({
  heading: { type: String, required: true },
  results: { type: Array, required: true },
  loading: { type: Boolean, default: false },
  incomplete: { type: Boolean, default: false },
  hasMore: { type: Boolean, default: false },
  truncated: { type: Boolean, default: false },
  error: { type: String, default: '' },
});
const emit = defineEmits(['load-more', 'retry']);
const { t } = useI18n();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const opening = ref(false);
const { launchAssetForProject } = useAssetLauncher();
const defaultIcon = '/file-icons/default.svg';
const fileIcons = reactive(new Map());
const pendingIcons = new Set();

const extensionKey = (item) => (item.extension || '').replace(/^\./, '').toLowerCase();

watch(() => props.results, async (results) => {
  const extensions = new Set(results.filter(item => item.item_type === 'asset').map(extensionKey));
  await Promise.all([...extensions].map(async (extension) => {
    if (!extension || fileIcons.has(extension) || pendingIcons.has(extension)) return;
    pendingIcons.add(extension);
    try {
      fileIcons.set(extension, await iconStore.getIcon(extension) || defaultIcon);
    } catch (error) {
      console.warn('Unable to resolve search result icon:', error);
      fileIcons.set(extension, defaultIcon);
    } finally {
      pendingIcons.delete(extension);
    }
  }));
}, { immediate: true });


const itemIcon = (item) => {
  if (item.item_type === 'project') return iconStore.getAppIcon('briefcase');
  if (item.item_type === 'collection') return iconStore.getAppIcon('folder');
  return fileIcons.get(extensionKey(item)) || defaultIcon;
};

const runItemAction = async (action) => {
  if (opening.value) return;
  opening.value = true;
  try {
    await action();
  } catch (error) {
    notificationStore.errorNotification(t('powerSearch.openFailed'), error);
    emit('retry');
  } finally {
    opening.value = false;
  }
};
const goToItem = (item) => runItemAction(() => openPowerSearchResult(item));
const launch = (item) => runItemAction(() => launchPowerSearchResult(item, launchAssetForProject));
</script>

<style scoped>
.power-search-results {
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
  min-width: 0;
  padding: 0.65rem;
  box-sizing: border-box;
  color: var(--text);
  width: 100%;
}

.search-heading {
  margin: 0 0 0.35rem;
  font-size: var(--font-size-interface);
  font-weight: 600;
}

.search-list {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}

.search-result {
  width: 100%;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 0.75rem;
  padding: 0.65rem 0.75rem;
  background: var(--surface-1);
  color: var(--text);
  border: 1px solid var(--border);
  border-radius: var(--large-radius);
  font-family: inherit;
  font-size: inherit;
  text-align: left;
  box-sizing: border-box;
}

.search-result:hover,
.search-result:focus-within {
  background: var(--surface-3);
  outline: var(--transparent-line);
}

.search-result-main:disabled {
  opacity: 0.6;
  cursor: default;
}

.search-result-main {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 0.75rem;
  min-width: 0;
  padding: 0;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.search-result-actions {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease;
}

.search-result:hover .search-result-actions,
.search-result:focus-within .search-result-actions {
  opacity: 1;
  pointer-events: auto;
}

.result-icon {
  width: 25px;
  height: 25px;
  object-fit: contain;
  flex-shrink: 0;
}

.result-content {
  display: flex;
  flex-direction: column;
  min-width: 0;
  flex: 1;
  gap: 0.2rem;
}

.result-name,
.result-location {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.result-name {
  font-weight: 500;
}

.result-location,
.result-type,
.search-status {
  color: var(--text-muted);
  font-size: var(--font-size-compact);
}

.result-type {
  flex-shrink: 0;
}

.search-status {
  padding: 0.45rem 0.15rem;
}

.search-link {
  padding: 0.35rem 0.65rem;
  background: var(--surface-2);
  color: var(--text);
  border: 1px solid var(--border);
  border-radius: var(--large-radius);
  font-family: inherit;
  cursor: pointer;
}

.search-link:disabled {
  opacity: 0.5;
  cursor: default;
}

.more-results {
  align-self: center;
}
</style>
