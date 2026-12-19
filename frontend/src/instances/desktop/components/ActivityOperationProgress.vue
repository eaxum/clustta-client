<template>
  <div class="activity-progress-bar" role="progressbar"
    :aria-valuetext="transferTooltip"
    :aria-label="operation.title" :aria-valuenow="operation.total > 0 ? operation.percentage : undefined" aria-valuemin="0" aria-valuemax="100">
    <span v-if="operation.transfer.phase === 'preparing'" class="activity-progress-preparing"></span>
    <span v-if="operation.transfer.savedPercentage > 0" class="activity-progress-saved"
      v-tooltip="$t('activity.savedTooltip', { size: utils.formatBytes(operation.transfer.saved, 2) })" :style="{ width: operation.transfer.savedPercentage + '%' }"></span>
    <span v-if="operation.transfer.downloadedPercentage > 0"
      :class="operation.transfer.phase === 'rebuilding' ? 'activity-progress-rebuilding' : 'activity-progress-downloaded'"
      v-tooltip="operation.transfer.downloading ? $t('activity.downloadedTooltip', { size: utils.formatBytes(operation.transfer.downloaded, 2) }) : $t('activity.rebuildingTooltip', { percent: Math.round(operation.percentage) })" :style="{ width: operation.transfer.downloadedPercentage + '%' }"></span>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { sentenceCase } from '@/lib/activity';
import utils from '@/services/utils';

const props = defineProps({ operation: { type: Object, required: true } });
const { t } = useI18n();
const transferTooltip = computed(() => {
  const item = props.operation;
  const { saved, downloaded, phase } = item.transfer;
  if (phase === 'preparing') return sentenceCase(item.message || t('activity.pending'));
  if (phase === 'rebuilding') return t('activity.rebuildingTooltip', { percent: Math.round(item.percentage) });
  return t('activity.transferTooltip', { saved: utils.formatBytes(saved, 2), downloaded: utils.formatBytes(downloaded, 2) });
});
</script>

<style scoped>
.activity-progress-bar {
  --activity-preparing-start: #64748b;
  --activity-preparing-end: #cbd5e1;
  --activity-rebuilding-start: #8b5cf6;
  --activity-rebuilding-end: #d946ef;
  display: flex;
  width: 100%;
  height: .3rem;
  background: var(--surface-4);
  border-radius: var(--small-radius);
  overflow: hidden;
}
.activity-progress-bar span {
  height: 100%;
  border-radius: var(--small-radius);
}
.activity-progress-saved + .activity-progress-downloaded {
  margin-left: .2rem;
  box-sizing: border-box;
}
.activity-progress-saved {
  background: var(--info);
}
.activity-progress-downloaded {
  background: rgb(67, 210, 67);
}
.activity-progress-preparing {
  width: 100%;
  background: linear-gradient(
    90deg,
    var(--activity-preparing-start),
    var(--activity-preparing-end),
    var(--activity-preparing-start)
  );
  background-size: 200% 100%;
  animation: activity-progress-shimmer 1.5s linear infinite;
}
.activity-progress-rebuilding {
  background: linear-gradient(
    90deg,
    var(--activity-rebuilding-start),
    var(--activity-rebuilding-end)
  );
}
@keyframes activity-progress-shimmer {
  from {
    background-position: 200% 0;
  }
  to {
    background-position: 0 0;
  }
}
@media (prefers-reduced-motion: reduce) {
  .activity-progress-preparing {
    animation: none;
  }
}
:global([data-theme="dark"]) .activity-progress-bar {
  --activity-preparing-start: #94a3b8;
  --activity-preparing-end: #e2e8f0;
  --activity-rebuilding-start: #a78bfa;
  --activity-rebuilding-end: #e879f9;
}
</style>
