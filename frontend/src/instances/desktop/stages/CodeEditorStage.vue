<template>
  <div class="code-editor-stage">
    <CodeExplorer v-if="codeEditor.explorerVisible" />
    <CodeEditorHost />
    <DetailsPane v-if="panes.showDetailsPane" />
  </div>
</template>

<script setup>
import { onBeforeUnmount, onMounted } from 'vue';
import CodeEditorHost from '@/instances/desktop/codeEditor/CodeEditorHost.vue';
import CodeExplorer from '@/instances/desktop/codeEditor/CodeExplorer.vue';
import DetailsPane from '@/instances/desktop/components/DetailsPane.vue';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { usePaneStore } from '@/stores/panes';
import { useProjectStore } from '@/stores/projects';
import { useFsWatch } from '@/composables/useFsWatch';
import { useCodeEditorController } from '@/composables/useCodeEditorController';

const codeEditor = useCodeEditorStore();
const panes = usePaneStore();
const projectStore = useProjectStore();
const editorController = useCodeEditorController();

const handleShortcut = (event) => {
  if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
  const key = event.key.toLowerCase();
  if (!['b', 'f', 'p', 's'].includes(key)) return;
  event.preventDefault();
  event.stopPropagation();

  if (key === 'b') codeEditor.toggleExplorer();
  if (key === 'f' && !editorController.openFind()) codeEditor.showFind();
  if (key === 'p') codeEditor.toggleDetailsPane();
  if (key === 's' && event.shiftKey) codeEditor.saveAll();
  else if (key === 's') codeEditor.saveDocument();
};

useFsWatch(
  () => projectStore.activeProject?.working_directory,
  (changedPath) => codeEditor.handleExternalChange(changedPath),
  { debounce: 150 },
);

onMounted(() => {
  window.addEventListener('keydown', handleShortcut, true);
  codeEditor.validateOpenDocuments();
});
onBeforeUnmount(() => window.removeEventListener('keydown', handleShortcut, true));
</script>

<style scoped>
.code-editor-stage {
  display: flex;
  width: 100%;
  height: 100%;
  overflow: hidden;
  border-radius: var(--large-radius);
  box-sizing: border-box;
  gap: 5px;
}
</style>
