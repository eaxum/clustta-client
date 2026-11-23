<template>
  <div class="markdown-code">
    <div class="code-header">
      <span>{{ language }}</span>
      <span aria-live="polite">
        <ActionButton v-if="copied" :icon="icons.getAppIcon('check')" :label="$t('common.copied')"
          :showLabel="true" :allowDeactivate="true"
          v-tooltip="$t('common.copied')" :aria-label="$t('common.copied')" role="button" tabindex="0"
          :buttonFunction="copyCode" @keydown.enter.prevent="copyCode" @keydown.space.prevent="copyCode" />
        <ActionButton v-else :icon="icons.getAppIcon('copy')" :showLabel="false"
          :allowDeactivate="true" v-tooltip="$t('common.copy')"
          :aria-label="$t('common.copy')" role="button" tabindex="0"
          :buttonFunction="copyCode" @keydown.enter.prevent="copyCode" @keydown.space.prevent="copyCode" />
      </span>
    </div>
    <pre><code>{{ code }}</code></pre>
  </div>
</template>

<script setup>
import { onBeforeUnmount, ref, watch } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { ClipboardService } from '@/services';
import { useIconStore } from '@/stores/icons';

const props = defineProps({
  code: { type: String, required: true },
  language: { type: String, default: 'Plain text' },
});
const emit = defineEmits(['copy-error']);
const icons = useIconStore();
const COPY_FEEDBACK_DURATION_MS = 1800;
const copied = ref(false);
let feedbackTimer;
let disposed = false;

const resetFeedback = () => {
  clearTimeout(feedbackTimer);
  copied.value = false;
};

const copyCode = async () => {
  const content = props.code;
  try {
    await ClipboardService.WriteText(content);
    if (disposed || props.code !== content) return;
    resetFeedback();
    copied.value = true;
    feedbackTimer = setTimeout(resetFeedback, COPY_FEEDBACK_DURATION_MS);
  } catch (error) {
    if (!disposed) emit('copy-error', `Could not copy code: ${error}`);
  }
};

watch(() => props.code, resetFeedback);
onBeforeUnmount(() => {
  disposed = true;
  resetFeedback();
});
</script>
