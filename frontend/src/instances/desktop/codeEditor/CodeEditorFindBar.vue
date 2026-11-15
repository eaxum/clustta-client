<template>
  <div class="code-editor-find" @keydown.capture="handleKeydown">
    <div class="find-row">
      <ActionButton
        :icon="getAppIcon(codeEditor.replaceVisible ? 'chevron-down' : 'chevron-right')"
        :buttonFunction="toggleReplace"
        v-tooltip="$t('codeEditor.toggleReplace')"
      />
      <SearchBar
        ref="searchBar"
        v-model="codeEditor.findQuery"
        :placeholder="$t('codeEditor.find')"
        @input="search"
        @clear="search"
      />
      <span class="find-count">{{ findCountLabel }}</span>
      <ActionButton :icon="getAppIcon('chevron-up')" :buttonFunction="findPrevious" v-tooltip="$t('codeEditor.previousMatch')" />
      <ActionButton :icon="getAppIcon('chevron-down')" :buttonFunction="findNext" v-tooltip="$t('codeEditor.nextMatch')" />
      <ActionButton :icon="getAppIcon('close')" :buttonFunction="close" v-tooltip="$t('codeEditor.close')" />
    </div>
    <div v-if="codeEditor.replaceVisible" class="find-row replace-row">
      <span class="replace-spacer"></span>
      <input
        v-model="codeEditor.replaceQuery"
        class="replace-input"
        :placeholder="$t('codeEditor.replace')"
      />
      <ActionButton :icon="getAppIcon('edit')" :buttonFunction="replace" v-tooltip="$t('codeEditor.replace')" />
      <ActionButton :icon="getAppIcon('refresh')" :buttonFunction="replaceAll" v-tooltip="$t('codeEditor.replaceAll')" />
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import SearchBar from '@/instances/desktop/components/SearchBar.vue';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useIconStore } from '@/stores/icons';
import { useCodeEditorController } from '@/composables/useCodeEditorController';
import { useI18n } from 'vue-i18n';

const codeEditor = useCodeEditorStore();
const iconStore = useIconStore();
const editorController = useCodeEditorController();
const { t } = useI18n();
const searchBar = ref(null);

const findCountLabel = computed(() => {
  if (!codeEditor.findQuery) return '';
  if (!codeEditor.findMatchCount) return t('codeEditor.noResults');
  return `${codeEditor.findMatchIndex} of ${codeEditor.findMatchCount}`;
});

const getAppIcon = (name) => iconStore.getAppIcon(name);
const search = () => editorController.runFind('search', codeEditor.findQuery);
const findNext = () => editorController.runFind('next', codeEditor.findQuery);
const findPrevious = () => editorController.runFind('previous', codeEditor.findQuery);
const replace = () => editorController.runReplace('replace', codeEditor.findQuery, codeEditor.replaceQuery);
const replaceAll = () => editorController.runReplace('replace-all', codeEditor.findQuery, codeEditor.replaceQuery);
const toggleReplace = () => {
  codeEditor.replaceVisible = !codeEditor.replaceVisible;
};
const close = () => {
  codeEditor.hideFind();
  editorController.runFind('close');
};
const handleKeydown = (event) => {
  if (event.key === 'Escape') {
    event.preventDefault();
    close();
    return;
  }
  if (event.key !== 'Enter') return;
  event.preventDefault();
  if (event.shiftKey) findPrevious();
  else findNext();
};

onMounted(async () => {
  await nextTick();
  searchBar.value?.focus();
  if (codeEditor.findQuery) search();
});

watch(() => codeEditor.findFocusRequest, async () => {
  await nextTick();
  searchBar.value?.focus();
});
</script>

<style scoped>
.code-editor-find {
  position: absolute;
  top: 46px;
  right: .75rem;
  z-index: 8;
  display: flex;
  flex-direction: column;
  width: min(440px, calc(100% - 1.5rem));
  align-items: center;
  gap: .2rem;
  padding: .35rem;
  box-sizing: border-box;
  border: var(--transparent-line);
  border-radius: var(--large-radius);
  background-color: var(--surface-2);
  color: var(--text);
  box-shadow: 0 10px 28px rgba(0, 0, 0, .3);
}

.find-row {
  display: flex;
  width: 100%;
  align-items: center;
  gap: .2rem;
}

.replace-spacer {
  width: 32px;
  flex: 0 0 32px;
}

.replace-input {
  min-width: 0;
  height: 32px;
  flex: 1;
  padding: 0 .75rem;
  border: var(--transparent-line);
  border-radius: var(--large-radius);
  outline: none;
  background: var(--surface-1);
  color: var(--text);
}

.replace-input::placeholder {
  color: var(--text-muted);
}

.code-editor-find :deep(.searchbar-container) {
  min-height: 32px;
  height: 32px;
}

.code-editor-find :deep(.searchbar-input) {
  color: var(--text);
  caret-color: var(--text);
  -webkit-text-fill-color: var(--text);
}

.code-editor-find :deep(.searchbar-input::placeholder) {
  color: var(--text-muted);
  opacity: 1;
  -webkit-text-fill-color: var(--text-muted);
}

.find-count {
  min-width: 64px;
  color: var(--text-muted);
  font-size: 11px;
  text-align: center;
  white-space: nowrap;
}
</style>
