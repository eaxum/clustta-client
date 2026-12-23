<template>
  <img v-if="preview" class="project-preview no-filter" :src="preview" alt="" />
  <span v-else-if="icon && icon.length < 10" class="project-emoji">{{ decodeEmoji(icon) }}</span>
  <img v-else-if="icon" class="project-thumbnail no-filter" :src="icon" alt="" />
  <img v-else class="project-thumbnail small-icons" :src="iconStore.getAppIcon('briefcase')" alt="" />
</template>

<script setup>
import { decodeEmoji } from '@/services/utils';
import { useIconStore } from '@/stores/icons';

defineProps({ icon: String, preview: String });
const iconStore = useIconStore();
</script>

<style scoped>
.project-emoji {
  font-family: var(--font-family-emoji);
  font-size: var(--project-icon-size, 28px);
  line-height: 1;
  flex-shrink: 0;
}

.project-preview {
  height: var(--project-preview-height, 38px);
  aspect-ratio: 16 / 9;
  object-fit: cover;
  border-radius: var(--small-radius);
  background-color: var(--surface-1);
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
