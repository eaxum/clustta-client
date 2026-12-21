<template>
  <span>
    <strong v-if="actorName && !isPersonalAssignment(summary)" class="summary-actor">{{ actorName + ' ' }}</strong><template v-for="(part, index) in parts" :key="index">
      <span v-if="part.status" class="summary-status-pill" :style="part.color ? { backgroundColor: part.color, color: '#000' } : undefined">{{ part.status }}</span><template v-else>{{ part.text }}</template>
    </template>
  </span>
</template>

<script setup>
import { computed } from 'vue';
import { activitySummaryParts, isPersonalAssignment } from '@/lib/dashboardActivity';

const props = defineProps({
  summary: { type: String, default: '' },
  actorName: { type: String, default: '' },
});

const parts = computed(() => activitySummaryParts(props.summary));
</script>

<style scoped>
.summary-actor {
  font-weight: 600;
}

.summary-status-pill {
  display: inline-flex;
  align-items: center;
  border-radius: var(--normal-radius);
  padding: .1rem .35rem;
  background-color: var(--surface-4);
  color: var(--text);
  font-size: calc(var(--font-size-interface) - 2px);
  line-height: 1.2;
  font-weight: 700;
  white-space: nowrap;
  vertical-align: baseline;
}
</style>
