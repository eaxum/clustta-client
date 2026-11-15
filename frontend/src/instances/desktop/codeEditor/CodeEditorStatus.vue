<template>
  <div v-if="document" class="code-editor-status">
    <span>{{ document.classification.language_id }}</span>
    <span>{{ document.classification.encoding }}</span>
    <span>{{ document.classification.line_ending }}</span>
    <span>{{ indentation }}</span>
    <span>{{ $t('codeEditor.lineColumn', { line: codeEditor.cursorLine, column: codeEditor.cursorColumn }) }}</span>
    <span>{{ document.dirty ? $t('codeEditor.modified') : $t('codeEditor.saved') }}</span>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useSettingsStore } from '@/stores/settings';
import { useI18n } from 'vue-i18n';

const codeEditor = useCodeEditorStore();
const settings = useSettingsStore();
const { t } = useI18n();
const document = computed(() => codeEditor.activeDocument);
const indentation = computed(() => {
  const preferences = settings.codeEditorPreferences;
  return preferences.insertSpaces
    ? t('codeEditor.spaces', { size: preferences.tabSize })
    : t('codeEditor.tabSize', { size: preferences.tabSize });
});
</script>

<style scoped>
.code-editor-status {
  display: flex;
  gap: 1rem;
  min-width: max-content;
  color: var(--text-soft);
}
</style>
