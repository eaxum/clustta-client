<template>
  <div
    v-if="document?.externalChanged || document?.saveError || showOutdated"
    class="external-change-banner"
    :class="{ 'file-missing': document.fileMissing }"
  >
    <span>{{ message }}</span>
    <template v-if="document.fileMissing">
      <ActionButton
        v-if="canFetch"
        label="Fetch"
        :showLabel="true"
        :showIcon="false"
        :buttonFunction="fetchFile"
      />
    </template>
    <template v-else-if="showOutdated">
      <ActionButton
        label="Update"
        :showLabel="true"
        :showIcon="false"
        :buttonFunction="fetchFile"
      />
    </template>
    <template v-else-if="document.externalChanged">
      <ActionButton label="Reload" :showLabel="true" :showIcon="false" :buttonFunction="reload" />
      <ActionButton label="Keep Local" :showLabel="true" :showIcon="false" :buttonFunction="keepLocal" />
    </template>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useCodeEditorStore } from '@/stores/codeEditor';

const codeEditor = useCodeEditorStore();
const document = computed(() => codeEditor.activeDocument);
const showOutdated = computed(() => (
  document.value?.asset?.file_status === 'outdated'
  && !document.value?.externalChanged
  && !document.value?.saveError
));
const canFetch = computed(() => {
  const asset = document.value?.asset;
  return !!asset?.id && asset.type !== 'untracked_asset';
});
const message = computed(() => {
  if (document.value?.fileMissing) return 'This file is not available on disk.';
  if (showOutdated.value) return 'This file is not at the latest checkpoint.';
  return document.value?.saveError || 'This file changed on disk.';
});
const reload = () => codeEditor.reloadDocument();
const fetchFile = () => codeEditor.revertDocument();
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
