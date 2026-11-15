<template>
  <section class="code-editor-host" :class="{ 'code-editor-host-expanded' :!panes.showDetailsPane}">
    <CodeEditorToolbar />
    <ExternalFileChangeBanner />
    <CodeEditorFindBar v-if="codeEditor.findVisible" />
    <div v-if="codeEditor.loading" class="editor-loading">{{ $t('codeEditor.loading') }}</div>
    <div v-else-if="codeEditor.activeDocument?.compareVisible" class="diff-host">
      <ActionButton class="close-diff" :label="$t('codeEditor.closeCompare')" :showLabel="true" :buttonFunction="codeEditor.hideExternalCompare" />
      <CodeDiffEditor />
    </div>
    <PageState
      v-else-if="codeEditor.activeDocument?.fileMissing"
      class="missing-file-state"
      illustration="/page-states/resources.png"
    />
    <MonacoEditor v-else-if="codeEditor.activeDocument" />
    <div v-else class="editor-empty">{{ $t('codeEditor.openPrompt') }}</div>
  </section>
</template>

<script setup>
import { defineAsyncComponent, h } from 'vue';
import PageState from '@/instances/common/components/PageState.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import CodeEditorToolbar from '@/instances/desktop/codeEditor/CodeEditorToolbar.vue';
import CodeEditorFindBar from '@/instances/desktop/codeEditor/CodeEditorFindBar.vue';
import ExternalFileChangeBanner from '@/instances/desktop/codeEditor/ExternalFileChangeBanner.vue';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { usePaneStore } from '@/stores/panes';
import i18n from '@/i18n';

const codeEditor = useCodeEditorStore();
const panes = usePaneStore();

const MonacoEditor = defineAsyncComponent({
  loader: () => import('@/instances/desktop/codeEditor/MonacoEditor.vue'),
  loadingComponent: () => h('div', { class: 'editor-loading' }, i18n.global.t('codeEditor.loading')),
  delay: 0,
});
const CodeDiffEditor = defineAsyncComponent(() => import('@/instances/desktop/codeEditor/CodeDiffEditor.vue'));
</script>

<style scoped>
.code-editor-host {
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  overflow: hidden;
  background-color: var(--surface-1);
  border-radius: var(--normal-radius);
  box-sizing: border-box;
}

.code-editor-host-expanded {
  border-top-right-radius: var(--very-large-radius);
}

.editor-empty {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  color: var(--text-soft);
}

.code-editor-host :deep(.editor-loading) {
  display: flex;
  flex: 1;
  align-items: center;
  justify-content: center;
  color: var(--text-soft);
  font-size: var(--font-size-emphasis);
}

.missing-file-state {
  flex: 1;
  min-height: 0;
}

.diff-host {
  position: relative;
  display: flex;
  flex: 1;
  min-height: 0;
}

.close-diff {
  position: absolute;
  top: .5rem;
  right: 1.25rem;
  z-index: 2;
}
</style>
