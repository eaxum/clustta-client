<template>
  <div
    v-if="documentState.showBanner"
    class="external-change-banner"
    :class="{ 'file-missing': documentState.missing }"
  >
    <span>{{ message }}</span>
    <template v-if="documentState.missing">
      <ActionButton
        v-if="documentState.canFetch"
        :label="$t('codeEditor.fetch')"
        :showLabel="true"
        :showIcon="false"
        :buttonFunction="fetchFile"
      />
    </template>
    <template v-else-if="documentState.showOutdatedBanner">
      <ActionButton
        :label="$t('codeEditor.update')"
        :showLabel="true"
        :showIcon="false"
        :buttonFunction="fetchFile"
      />
    </template>
    <template v-else-if="document.externalChanged">
      <ActionButton :label="$t('codeEditor.reload')" :showLabel="true" :showIcon="false" :buttonFunction="reload" />
      <ActionButton :label="$t('codeEditor.compare')" :showLabel="true" :showIcon="false" :buttonFunction="compare" />
      <ActionButton :label="$t('codeEditor.keepLocal')" :showLabel="true" :showIcon="false" :buttonFunction="keepLocal" />
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useI18n } from 'vue-i18n';

const codeEditor = useCodeEditorStore();
const { t } = useI18n();
const document = computed(() => codeEditor.activeDocument);
const documentState = computed(() => codeEditor.activeDocumentState);
const message = computed(() => {
  if (documentState.value.missing) return t('codeEditor.fileMissingMessage');
  if (documentState.value.showOutdatedBanner) return t('codeEditor.fileOutdatedMessage');
  return document.value?.saveError || t('codeEditor.fileChanged');
});
const reload = () => {
  if (document.value?.dirty && !window.confirm(t('codeEditor.discardUnsavedChanges'))) return;
  codeEditor.reloadDocument();
};
const compare = () => codeEditor.showExternalCompare();
const fetchFile = () => {
  if (document.value?.dirty && !window.confirm(t('codeEditor.discardUnsavedChanges'))) return;
  codeEditor.revertDocument();
};
const keepLocal = () => codeEditor.keepLocalVersion();
</script>

<style scoped>
.external-change-banner {
  display: flex;
  align-items: center;
  gap: .5rem;
  min-height: 34px;
  margin: .2rem .25rem 0;
  padding: 0 .75rem;
  box-sizing: border-box;
  border-radius: var(--small-radius);
  background-color: var(--warning);
  color: var(--text-inverse);
  font-size: var(--font-size-emphasis);
}

.external-change-banner.file-missing {
  background-color: var(--danger);
}
</style>
