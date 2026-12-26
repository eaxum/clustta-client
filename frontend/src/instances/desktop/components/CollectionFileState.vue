<template>
  <TransferStatusIndicator v-if="transferState" :state="transferState" />
  <ActionButton v-else-if="loading" :isLoading="true" :icon="getAppIcon('loading')" v-tooltip="$t('blocks.loadingState')" />
  <template v-else-if="!isUntracked">
    <template v-if="isGrid">
      <ActionButton
        v-if="flags.has_modified && canCheckpoint"
        :icon="getAppIcon('dot-big')"
        :useAlert="true"
        :noFilter="true"
        v-tooltip="$t('blocks.untrackedModifiedClickCheckpoint')"
        @click="emit('checkpoint-all', $event)"
      />
      <ActionButton
        v-else-if="flags.has_modified"
        :icon="getAppIcon('dot-big')"
        :useAlert="true"
        :noFilter="true"
        v-tooltip="$t('blocks.modifiedItems')"
      />
      <ActionButton
        v-else-if="hasVisibleUntracked && canCheckpointUntracked"
        :icon="getAppIcon('dot-big')"
        :useDanger="true"
        :noFilter="true"
        v-tooltip="$t('blocks.untrackedClickCheckpoint')"
        @click="emit('checkpoint-all', $event)"
      />
      <ActionButton
        v-else-if="hasVisibleUntracked"
        :icon="getAppIcon('dot-big')"
        :useDanger="true"
        :noFilter="true"
        v-tooltip="$t('blocks.untrackedItems')"
      />
      <ActionButton
        v-else-if="flags.has_rename_pending && canPullChunk && !isExpanded"
        :icon="getAppIcon('alert')"
        :useDanger="true"
        :noFilter="true"
        v-tooltip="renamePendingTooltip"
        @click="emit('apply-path-update', $event)"
      />
      <ActionButton
        v-else-if="flags.has_outdated"
        :icon="getAppIcon('dot-big')"
        :useAlert="true"
        :noFilter="true"
        v-tooltip="$t('blocks.outdatedClickToUpdate')"
        @click="emit('update-assets', $event)"
      />
    </template>
    <template v-else-if="!isExpanded">
      <ActionButton
        v-if="flags.has_modified && canCheckpoint"
        :icon="getAppIcon('plus-stone')"
        :useAlert="true"
        :noFilter="true"
        v-tooltip="$t('blocks.untrackedModifiedClickCheckpoint')"
        @click="emit('checkpoint-all', $event)"
      />
      <ActionButton
        v-else-if="flags.has_modified"
        :icon="getAppIcon('dot-big')"
        :useAlert="true"
        :noFilter="true"
        v-tooltip="$t('blocks.modifiedItems')"
      />
      <ActionButton
        v-else-if="hasVisibleUntracked && canCheckpointUntracked"
        :icon="getAppIcon('plus-stone')"
        :useDanger="true"
        :noFilter="true"
        v-tooltip="$t('blocks.untrackedClickCheckpoint')"
        @click="emit('checkpoint-all', $event)"
      />
      <ActionButton
        v-else-if="hasVisibleUntracked"
        :icon="getAppIcon('dot-big')"
        :useDanger="true"
        :noFilter="true"
        v-tooltip="$t('blocks.untrackedItems')"
      />
      <ActionButton
        v-else-if="flags.has_rename_pending && canPullChunk"
        :icon="getAppIcon('alert')"
        :useDanger="true"
        :noFilter="true"
        v-tooltip="renamePendingTooltip"
        @click="emit('apply-path-update', $event)"
      />
      <ActionButton
        v-else-if="flags.has_outdated"
        :icon="getAppIcon('circle-check')"
        :useAlert="true"
        :noFilter="true"
        v-tooltip="$t('blocks.outdatedClickToUpdate')"
        @click="emit('update-assets', $event)"
      />
      <ActionButton
        v-else-if="flags.has_fetchable"
        :icon="getAppIcon('fetch')"
        v-tooltip="$t('blocks.itemsMissingClickFetch')"
        @click="emit('fetch', $event)"
      />
    </template>
  </template>
  <template v-else-if="showUntracked && collection.type === 'untracked_collection' && hasChildren">
    <ActionButton
      v-if="canCheckpointUntracked"
      :icon="getAppIcon('plus-stone')"
      :useDanger="true"
      :noFilter="true"
      v-tooltip="$t('blocks.addCheckpoints')"
      @click="emit('checkpoint-all', $event)"
    />
    <ActionButton
      v-else
      :icon="getAppIcon('dot-big')"
      :useDanger="true"
      :noFilter="true"
      v-tooltip="$t('blocks.untrackedCollection')"
    />
  </template>
  <template v-else-if="showUntracked && collection.type === 'untracked_collection' && !hasChildren">
    <ActionButton
      :icon="getAppIcon('dot-big')"
      :useDanger="true"
      :noFilter="true"
      v-tooltip="$t('blocks.untrackedCollection')"
    />
  </template>
</template>

<script setup>
import { computed } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import TransferStatusIndicator from '@/instances/desktop/components/TransferStatusIndicator.vue';
import { useIconStore } from '@/stores/icons';

const props = defineProps({
  collection: { type: Object, required: true },
  flags: { type: Object, required: true },
  transferState: { type: Object, default: null },
  loading: { type: Boolean, default: false },
  isUntracked: { type: Boolean, default: false },
  isExpanded: { type: Boolean, default: false },
  isGrid: { type: Boolean, default: false },
  hasChildren: { type: Boolean, default: false },
  showUntracked: { type: Boolean, default: false },
  canCheckpoint: { type: Boolean, default: false },
  canCheckpointUntracked: { type: Boolean, default: false },
  canPullChunk: { type: Boolean, default: false },
  renamePendingTooltip: { type: String, default: '' },
});

const emit = defineEmits(['checkpoint-all', 'apply-path-update', 'update-assets', 'fetch']);

const iconStore = useIconStore();
const getAppIcon = (name) => iconStore.getAppIcon(name);
const hasVisibleUntracked = computed(() => props.showUntracked && props.flags.has_untracked);
</script>
