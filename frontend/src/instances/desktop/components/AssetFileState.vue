<template>
  <div v-if="transferState" class="file-state">
    <TransferStatusIndicator :state="transferState" />
  </div>
  <div v-else-if="loading" class="file-state">
    <ActionButton :isLoading="true" :icon="getAppIcon('loading')" v-tooltip="$t('common.loading')" />
  </div>
  <div v-else-if="!isUntracked && canPullChunk" class="file-state">
    <ActionButton
      v-if="showLinkAction && asset.is_link"
      :icon="getAppIcon('square-arrow-right-up')"
      v-tooltip="$t('blocks.visitLink')"
      @click="emit('open-link', $event)"
    />
    <ActionButton
      v-else-if="platformStore.isWeb"
      :icon="getAppIcon(isDownloading ? 'loading' : 'arrow-down-ramp')"
      v-tooltip="isDownloading ? $t('blocks.downloading') : $t('common.download')"
      :isLoading="isDownloading"
      @click="emit('download', $event)"
    />
    <ActionButton
      v-else-if="asset.file_status == 'modified'"
      :icon="getAppIcon('plus-stone')"
      :useAlert="true"
      :noFilter="true"
      v-tooltip="modifiedTooltip"
      @click="emit('checkpoint-modified', $event)"
    />
    <ActionButton
      v-else-if="hasRenamePending"
      :icon="getAppIcon('alert')"
      :useDanger="true"
      :noFilter="true"
      v-tooltip="renamePendingTooltip"
      @click="emit('apply-path-update', $event)"
    />
    <ActionButton
      v-else-if="asset.file_status == 'normal'"
      :icon="getAppIcon('circle-check-go')"
      :noFilter="true"
      v-tooltip="$t('blocks.noChanges')"
      @click="emit('normal-click', $event)"
    />
    <ActionButton
      v-else-if="asset.file_status == 'outdated'"
      :icon="getAppIcon('circle-check')"
      :useAlert="true"
      :noFilter="true"
      v-tooltip="$t('blocks.outdatedClickUpdate')"
      @click="emit('revert', $event)"
    />
    <ActionButton
      v-else-if="asset.file_status == 'fetchable'"
      :icon="getAppIcon('fetch')"
      v-tooltip="$t('blocks.fileMissingClickFetch')"
      @click="emit('revert', $event)"
    />
    <ActionButton
      v-else-if="asset.file_status == 'missing'"
      :icon="getAppIcon('alert')"
      :noFilter="true"
      v-tooltip="$t('blocks.assetMissingResync')"
    />
  </div>
  <div v-else-if="isUntracked" class="file-state">
    <ActionButton
      v-if="canCreateFromUntracked"
      :icon="getAppIcon('plus-stone')"
      :useDanger="true"
      :noFilter="true"
      v-tooltip="$t('blocks.fileUntrackedClickAdd')"
      @click="emit('create-from-untracked', $event)"
    />
    <ActionButton
      v-else
      :icon="getAppIcon('dot-big')"
      :useDanger="true"
      :noFilter="true"
      v-tooltip="$t('blocks.fileUntracked')"
    />
  </div>
</template>

<script setup>
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import TransferStatusIndicator from '@/instances/desktop/components/TransferStatusIndicator.vue';
import { useIconStore } from '@/stores/icons';
import { usePlatformStore } from '@/stores/platform';

defineProps({
  asset: { type: Object, required: true },
  transferState: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  isUntracked: { type: Boolean, default: false },
  isDownloading: { type: Boolean, default: false },
  hasRenamePending: { type: Boolean, default: false },
  canPullChunk: { type: Boolean, default: false },
  canCreateFromUntracked: { type: Boolean, default: false },
  showLinkAction: { type: Boolean, default: false },
  modifiedTooltip: { type: String, default: '' },
  renamePendingTooltip: { type: String, default: '' },
});

const emit = defineEmits([
  'open-link',
  'download',
  'checkpoint-modified',
  'apply-path-update',
  'normal-click',
  'revert',
  'create-from-untracked',
]);

const iconStore = useIconStore();
const platformStore = usePlatformStore();
const getAppIcon = (name) => iconStore.getAppIcon(name);
</script>

<style scoped>
.file-state {
  display: flex;
  box-sizing: border-box;
  align-items: center;
  justify-content: flex-end;
  width: min-content;
  min-width: max-content;
  gap: .7rem;
  height: 100%;
}
</style>
