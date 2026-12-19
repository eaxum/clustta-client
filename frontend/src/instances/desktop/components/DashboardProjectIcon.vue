<template>
  <span v-if="icon && icon.length < 10" class="project-emoji">{{ decodeEmoji(icon) }}</span>
  <img v-else-if="icon" class="project-thumbnail no-filter" :src="icon" alt="" />
  <img v-else class="project-thumbnail small-icons" :src="iconStore.getAppIcon('briefcase')" alt="" />
</template>

<script setup>
import { decodeEmoji } from '@/services/utils';
import { useIconStore } from '@/stores/icons';

defineProps({ icon: String });
const iconStore = useIconStore();
</script>

<style scoped>
.project-emoji {
  font-family: var(--font-family-emoji);
  font-size: var(--project-icon-size, 28px);
  line-height: 1;
  flex-shrink: 0;
}

.project-thumbnail {
  width: var(--project-icon-size, 28px);
  height: var(--project-icon-size, 28px);
  object-fit: cover;
  border-radius: var(--tiny-radius);
  flex-shrink: 0;
}
</style>
