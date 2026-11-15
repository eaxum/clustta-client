<template>
  <div class="code-editor-find" @keydown.capture="handleKeydown">
    <SearchBar
      ref="searchBar"
      v-model="codeEditor.findQuery"
      placeholder="Find"
      @input="search"
      @clear="search"
    />
    <span class="find-count">{{ findCountLabel }}</span>
    <ActionButton
      :icon="getAppIcon('chevron-up')"
      :buttonFunction="findPrevious"
      v-tooltip="'Previous match'"
    />
    <ActionButton
      :icon="getAppIcon('chevron-down')"
      :buttonFunction="findNext"
      v-tooltip="'Next match'"
    />
    <ActionButton
      :icon="getAppIcon('close')"
      :buttonFunction="close"
      v-tooltip="'Close'"
    />
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref, watch } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import SearchBar from '@/instances/desktop/components/SearchBar.vue';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useIconStore } from '@/stores/icons';

const codeEditor = useCodeEditorStore();
const iconStore = useIconStore();
const searchBar = ref(null);

const findCountLabel = computed(() => {
  if (!codeEditor.findQuery) return '';
  if (!codeEditor.findMatchCount) return 'No results';
  return `${codeEditor.findMatchIndex} of ${codeEditor.findMatchCount}`;
});

const getAppIcon = (name) => iconStore.getAppIcon(name);
const dispatchFind = (action) => window.dispatchEvent(new CustomEvent('code-editor-find', {
  detail: { action, query: codeEditor.findQuery },
}));
const search = () => dispatchFind('search');
const findNext = () => dispatchFind('next');
const findPrevious = () => dispatchFind('previous');
const close = () => {
  codeEditor.hideFind();
  dispatchFind('close');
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
