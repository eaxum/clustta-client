<template>
  <section class="file-changes">
    <header class="changes-header">
      <img :src="icons.getAppIcon('file')" class="small-icons" alt="" />
      <span class="changes-title">{{ title || $t('agentChanges.editedFiles', files.length) }}</span>
      <span class="line-count added">+{{ totals.added }}</span>
      <span class="line-count removed">-{{ totals.removed }}</span>
    </header>
    <div v-for="file in entries" :key="file.path" class="changed-file">
      <div class="file-row">
        <button class="file-toggle" :aria-expanded="expandedPath === file.path" @click="toggle(file.path)">
          <img :src="icons.getAppIcon('chevron-right')" class="small-icons chevron"
            :class="{ expanded: expandedPath === file.path }" alt="" />
          <span class="file-name" v-tooltip="file.path">{{ file.relativePath || file.name || file.path }}</span>
          <span class="line-count added">+{{ file.diff.added }}</span>
          <span class="line-count removed">-{{ file.diff.removed }}</span>
        </button>
        <ActionButton v-if="canUndo(file)" :icon="icons.getAppIcon('undo')" :label="$t('agentChanges.undo')"
          :showLabel="true" :isMini="true" :isDisabled="busy" :buttonFunction="() => $emit('undo', file)" />
        <span v-else-if="file.undone" class="file-state">{{ $t('agentChanges.undone') }}</span>
        <span v-else-if="file.created" class="file-state">{{ $t('agentChanges.created') }}</span>
      </div>
      <div v-if="expandedPath === file.path" class="inline-diff app-scrollbar" tabindex="0"
        :aria-label="$t('agentChanges.diffFor', { name: file.name || file.path })">
        <div class="diff-content">
          <div v-if="file.diff.formatOnly" class="diff-note">{{ $t('agentChanges.formatOnly') }}</div>
          <div v-if="file.diff.coarse" class="diff-note">{{ $t('agentChanges.largeDiff') }}</div>
          <div v-for="(line, index) in file.diff.rows" :key="index" class="diff-line" :class="`diff-${line.kind}`">
            <template v-if="line.kind === 'gap'">
              <span class="diff-gap-label">{{ $t('agentChanges.unchangedLines', { count: line.count }) }}</span>
            </template>
            <template v-else>
              <span class="line-number">{{ line.oldLine }}</span>
              <span class="line-number">{{ line.newLine }}</span>
              <span class="line-sign">{{ line.kind === 'added' ? '+' : line.kind === 'removed' ? '-' : ' ' }}</span>
              <code>{{ line.text }}</code>
            </template>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed, ref } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useIconStore } from '@/stores/icons';
import { buildScriptDiff } from '@/lib/agentScriptDiff';

const props = defineProps({
  files: { type: Array, required: true },
  title: { type: String, default: '' },
  busy: { type: Boolean, default: false },
  canUndo: { type: Function, default: () => false },
});
defineEmits(['undo']);
const icons = useIconStore();
const expandedPath = ref('');
const entries = computed(() => props.files.map(file => ({ ...file, diff: buildScriptDiff(file.original, file.modified) })));
const totals = computed(() => entries.value.reduce((total, file) => ({
  added: total.added + file.diff.added,
  removed: total.removed + file.diff.removed,
}), { added: 0, removed: 0 }));
const toggle = (path) => { expandedPath.value = expandedPath.value === path ? '' : path; };
</script>

<style scoped>
.file-changes {
  width: 100%;
  align-self: stretch;
  box-sizing: border-box;
  min-width: 0;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: var(--small-radius);
  background: var(--surface-1);
  color: var(--text);
  font-size: 12px;
}
.changes-header {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  background: var(--surface-2);
}
.changes-header img,
.chevron {
  width: 14px;
  height: 14px;
}
.changes-title {
  flex: 1;
  font-size: 14px;
  font-weight: 600;
}
.changed-file {
  border-top: 1px solid var(--border);
}
.file-row,
.file-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.file-row {
  padding-right: 8px;
}
.file-toggle {
  flex: 1;
  padding: 9px 12px;
  border: 0;
  color: inherit;
  background: transparent;
  text-align: left;
  font: inherit;
  cursor: pointer;
}
.file-toggle:hover {
  background: var(--hover);
}
.file-toggle:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
.file-name {
  flex: 1;
  font-family: var(--font-family-code);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chevron {
  transition: transform 0.15s;
}
.chevron.expanded {
  transform: rotate(90deg);
}
.line-count {
  font-variant-numeric: tabular-nums;
}
.added {
  color: var(--success);
}
.removed {
  color: var(--danger);
}
.file-state {
  color: var(--text-muted);
  font-size: 11px;
}
.inline-diff {
  max-height: 360px;
  overflow: auto;
  border-top: 1px solid var(--border);
  font-family: var(--font-family-code);
  font-size: 11px;
  line-height: 1.65;
  scrollbar-width: thin;
  scrollbar-color: var(--border-strong) transparent;
}
.diff-content {
  width: max-content;
  min-width: 100%;
}
.diff-line {
  display: flex;
  width: 100%;
  box-sizing: border-box;
  padding-right: 12px;
}
.diff-line code {
  font: inherit;
  white-space: pre;
  tab-size: 4;
}
.line-number {
  flex-shrink: 0;
  width: 4ch;
  padding: 0 6px;
  color: var(--text-muted);
  text-align: right;
  user-select: none;
}
.line-sign {
  flex-shrink: 0;
  width: 2ch;
  user-select: none;
}
.diff-added {
  background: color-mix(in srgb, var(--success) 13%, transparent);
}
.diff-removed {
  background: color-mix(in srgb, var(--danger) 13%, transparent);
}
.diff-gap,
.diff-note {
  padding: 5px 12px;
  color: var(--text-muted);
  background: var(--surface-2);
}
</style>
