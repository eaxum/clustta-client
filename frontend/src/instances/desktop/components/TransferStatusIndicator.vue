<template>
  <img
    v-if="showTerminal && state?.phase === 'completed'"
    class="small-icons no-filter transfer-terminal-icon"
    :src="iconStore.getAppIcon('circle-check-go')"
    v-tooltip="tooltip"
    alt=""
  />
  <span
    v-else-if="isActive"
    class="transfer-progress-slot"
    :class="{ 'is-compact': compact }"
    v-tooltip="tooltip"
  >
    <RadialProgress
      :progress="state.percentage"
      :indeterminate="state.phase === 'queued' || state.phase === 'preparing'"
      :active="true"
      :size="16"
      :thickness="1.5"
      :color="state.phase === 'rebuilding' ? 'var(--transfer-rebuilding)' : 'var(--online)'"
      :ariaLabel="tooltip"
    />
  </span>
  <img
    v-else-if="showTerminal && state?.phase === 'failed'"
    class="small-icons no-filter transfer-terminal-icon"
    :src="iconStore.getAppIcon('alert')"
    v-tooltip="tooltip"
    alt=""
  />
</template>

<script setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import RadialProgress from '@/instances/common/components/RadialProgress.vue';
import utils from '@/services/utils';
import { useIconStore } from '@/stores/icons';

const props = defineProps({
  state: { type: Object, default: null },
  compact: { type: Boolean, default: false },
  showTerminal: { type: Boolean, default: false },
});

const { t } = useI18n();
const iconStore = useIconStore();

const isActive = computed(() => props.state?.status === 'running' || props.state?.status === 'queued');

const tooltip = computed(() => {
  const state = props.state;
  if (!state) return '';
  if (state.phase === 'queued') return t('activity.queued');
  if (state.phase === 'preparing') return t('activity.pending');
  if (state.phase === 'completed') return t('activity.completed');
  if (state.phase === 'failed') return t('activity.failed');
  const sizeSuffix = state.totalBytes > 0 ? ` of ${utils.formatBytes(state.totalBytes, 2)}` : '';
  if (state.phase === 'rebuilding') {
    return `${t('activity.rebuildingTooltip', { percent: Math.round(state.percentage) })}${sizeSuffix}`;
  }
  return `${t('blocks.downloading')} ${Math.round(state.percentage)}%${sizeSuffix}`;
});
</script>

<style scoped>
.transfer-progress-slot.is-compact {
  width: 22px;
  height: 22px;
  padding: 0;
}

.transfer-terminal-icon {
  flex-shrink: 0;
}
</style>
