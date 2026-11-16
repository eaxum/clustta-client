<template>
  <div class="modal-container dependency-build-modal" v-stop-propagation v-esc="closeModal">
    <HeaderArea title="Download" :icon="getAppIcon('download')" />
    <div class="general-container build-plan-container">
      <div class="preview-header">
        <div class="build-summary">
          <span class="build-target" v-tooltip="rootAsset.name">{{ rootAsset.name || 'Download preview' }}</span>
          <span>{{ selectedCount }} of {{ plan.entries.length }} selected</span>
          <span v-if="selectedMissingChunkCount">{{ selectedMissingChunkCount }} downloads</span>
          <span v-if="selectedModifiedEntries.length" class="build-warning">
            {{ selectedModifiedEntries.length }} modified files
          </span>
        </div>
        <div class="preview-actions">
          <button type="button" :disabled="isBuilding" @click="selectAll">Select all</button>
          <button type="button" :disabled="isBuilding" @click="clearSelection">Clear</button>
        </div>
      </div>

      <div class="build-controls">
        <label class="direct-toggle">
          <span>Only direct</span>
          <ToggleSwitch :switchValueProp="onlyDirect" @click="toggleOnlyDirect" />
        </label>
        <label class="extension-filter">
          <span>File type</span>
          <DropDownBox class="extension-dropdown" :items="extensionOptions" :selectedItem="selectedExtension"
            :onSelect="selectExtension" :disabled="isBuilding" :fullWidth="false" :fixedWidth="true"
            :useFilter="false" />
        </label>
      </div>

      <div class="build-preview-scroll">
        <div v-if="plan.conflicts.length" class="build-alert build-conflict" role="alert">
          <strong>Dependency conflicts</strong>
          <div v-for="conflict in plan.conflicts" :key="conflict.asset_id || conflict.message">
            {{ conflict.message }}
          </div>
        </div>

        <div v-if="plan.warnings.length" class="build-alert">
          <div v-for="warning in plan.warnings" :key="warning">{{ warning }}</div>
        </div>

        <BuildPlanSection title="Selected asset" :entries="rootEntries" :expanded="expandedSections.root"
          :assetsById="assetsById" :selectedAssetIds="selectedAssetIds" :isBuilding="isBuilding"
          :entryRequirement="entryRequirement" @toggle="toggleSection('root')" @toggle-entry="toggleEntry" />
        <BuildPlanSection title="Direct dependencies" :entries="directEntries" :expanded="expandedSections.direct"
          :assetsById="assetsById" :selectedAssetIds="selectedAssetIds" :isBuilding="isBuilding"
          :entryRequirement="entryRequirement" @toggle="toggleSection('direct')" @toggle-entry="toggleEntry" />
        <BuildPlanSection title="Transitive dependencies" :entries="transitiveEntries"
          :expanded="expandedSections.transitive" :assetsById="assetsById" :selectedAssetIds="selectedAssetIds"
          :isBuilding="isBuilding" :entryRequirement="entryRequirement" @toggle="toggleSection('transitive')"
          @toggle-entry="toggleEntry" />
      </div>

      <div v-if="selectedModifiedEntries.length" class="overwrite-confirmation">
        <CheckBox v-model="allowModified" :disabled="isBuilding" ariaLabel="Overwrite locally modified files" />
        <span>
          Overwrite {{ selectedModifiedEntries.length }} locally modified
          {{ selectedModifiedEntries.length === 1 ? 'file' : 'files' }}
        </span>
      </div>

      <div class="pop-up-actions">
        <GeneralButton label="Cancel" :fullWidth="true" :buttonFunction="closeModal" :colored="false"
          :isActive="!isBuilding" />
        <GeneralButton :label="`Download selected (${selectedCount})`" :fullWidth="true" :isActive="canBuild"
          :loading="isBuilding" @click="executeBuild" />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { AssetService, CheckpointService } from '@/services';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import CheckBox from '@/instances/common/components/CheckBox.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import BuildPlanSection from '@/instances/desktop/components/BuildPlanSection.vue';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { isCancellationError } from '@/lib/errors';

const { t } = useI18n();
const modals = useDesktopModalStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const allowModified = ref(false);
const assetsById = ref(new Map());
const dependencyEdges = ref(new Map());
const isBuilding = ref(false);
const onlyDirect = ref(false);
const selectedAssetIds = ref(new Set());
const extensionIcons = ref(new Map());
const selectedExtension = ref('all');
const expandedSections = reactive({ root: true, direct: true, transitive: true });
const plan = computed(() => modals.dependencyBuildPlan.plan || { entries: [], warnings: [], conflicts: [] });

const selectedFirst = entries => [...entries].sort((first, second) => {
  return Number(selectedAssetIds.value.has(second.asset_id)) - Number(selectedAssetIds.value.has(first.asset_id));
});
const rootEntries = computed(() => selectedFirst(plan.value.entries.filter(entry => entry.dependency_depth === 0)));
const directEntries = computed(() => selectedFirst(plan.value.entries.filter(entry => entry.dependency_depth === 1)));
const transitiveEntries = computed(() => selectedFirst(plan.value.entries.filter(entry => entry.dependency_depth > 1)));
const selectedEntries = computed(() => plan.value.entries.filter(entry => selectedAssetIds.value.has(entry.asset_id)));
const selectedCount = computed(() => selectedEntries.value.length);
const selectedModifiedEntries = computed(() => selectedEntries.value.filter(entry => entry.requires_overwrite));
const selectedMissingChunkCount = computed(() => selectedEntries.value.filter(entry => entry.missing_chunks).length);
const availableExtensions = computed(() => {
  const extensions = plan.value.entries
    .map(entry => normalizeExtension(assetsById.value.get(entry.asset_id)?.extension))
    .filter(Boolean);
  return [...new Set(extensions)].sort();
});
const extensionOptions = computed(() => [
  { id: 'all', name: 'All file types', selectionValue: 'all' },
  ...availableExtensions.value.map(extension => ({
    id: extension,
    name: extension,
    selectionValue: extension,
    icon: extensionIcons.value.get(extension) || '/file-icons/default.svg',
  })),
]);
const canBuild = computed(() => {
  return !isBuilding.value
    && selectedCount.value > 0
    && plan.value.conflicts.length === 0
    && (selectedModifiedEntries.value.length === 0 || allowModified.value);
});

const rootAsset = computed(() => assetItem(modals.dependencyBuildPlan.rootAssetId));
const getAppIcon = iconName => iconStore.getAppIcon(iconName);
const assetItem = assetId => assetsById.value.get(assetId) || { name: 'Loading asset...' };
const normalizeExtension = extension => {
  if (!extension) return '';
  return extension.startsWith('.') ? extension.toLowerCase() : `.${extension.toLowerCase()}`;
};
const entryRequirement = (entry) => {
  const edge = dependencyEdges.value.get(entry.dependency_edge_id);
  if (entry.resolution_mode === 'tagged') return edge?.tag_name || 'Tagged';
  if (entry.resolution_mode === 'pinned') {
    return edge?.resolved_checkpoint_id === entry.checkpoint_id && edge.resolved_checkpoint_label
      ? `Pinned - ${edge.resolved_checkpoint_label}`
      : 'Pinned';
  }
  return 'Latest';
};
const closeModal = () => {
  if (isBuilding.value) return;
  modals.disableAllModals();
};

const replaceSelection = entries => {
  selectedAssetIds.value = new Set(entries.map(entry => entry.asset_id));
  allowModified.value = false;
};

const selectAll = () => {
  onlyDirect.value = false;
  selectedExtension.value = 'all';
  replaceSelection(plan.value.entries);
};

const clearSelection = () => {
  onlyDirect.value = false;
  selectedExtension.value = 'all';
  replaceSelection([]);
};

const toggleOnlyDirect = () => {
  if (isBuilding.value) return;
  onlyDirect.value = !onlyDirect.value;
  selectedExtension.value = 'all';
  replaceSelection(onlyDirect.value ? [...rootEntries.value, ...directEntries.value] : plan.value.entries);
};

const selectExtension = extension => {
  selectedExtension.value = extension;
  onlyDirect.value = false;
  if (extension === 'all') {
    replaceSelection(plan.value.entries);
    return;
  }
  replaceSelection(plan.value.entries.filter(entry => {
    const asset = assetsById.value.get(entry.asset_id);
    return normalizeExtension(asset?.extension) === extension;
  }));
};

const loadExtensionIcons = async () => {
  const iconEntries = await Promise.all(availableExtensions.value.map(async extension => {
    const icon = await iconStore.getIcon(extension.replace(/^\./, ''));
    return [extension, icon || '/file-icons/default.svg'];
  }));
  extensionIcons.value = new Map(iconEntries);
};

const toggleEntry = assetId => {
  const nextSelection = new Set(selectedAssetIds.value);
  if (nextSelection.has(assetId)) {
    nextSelection.delete(assetId);
  } else {
    nextSelection.add(assetId);
  }
  selectedAssetIds.value = nextSelection;
  allowModified.value = false;
};

const toggleSection = section => {
  expandedSections[section] = !expandedSections[section];
};

const executeBuild = async () => {
  if (!canBuild.value) return;
  isBuilding.value = true;
  try {
    const buildRequest = CheckpointService.ExecuteDependencyBuildPlan(
      projectStore.activeProject.uri,
      projectStore.getActiveProjectUrl,
      modals.dependencyBuildPlan.rootAssetId,
      plan.value.fingerprint,
      [...selectedAssetIds.value],
      allowModified.value,
    );
    modals.disableAllModals();
    await buildRequest;
  } catch (error) {
    if (isCancellationError(error)) {
      notificationStore.addNotification('Download cancelled', '', 'warning');
      return;
    }
    notificationStore.errorNotification(t('notifications.errorRevertingAssets'), error);
  } finally {
    isBuilding.value = false;
  }
};

onMounted(async () => {
  replaceSelection(plan.value.entries);
  try {
    const assets = await AssetService.GetAssets(projectStore.activeProject.uri);
    assetsById.value = new Map(assets.map(asset => [asset.id, asset]));
    await loadExtensionIcons();
    const ownerIds = [...new Set(plan.value.entries.map(entry => entry.requested_by_asset_id).filter(Boolean))];
    const edgeGroups = await Promise.all(ownerIds.map(assetId => (
      AssetService.GetAssetDependencyEdges(projectStore.activeProject.uri, assetId)
    )));
    dependencyEdges.value = new Map(edgeGroups.flat().map(edge => [edge.id, edge]));
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorLoadingProjectData'), error);
  }
});
</script>

<style scoped>
.dependency-build-modal {
  width: 840px;
  min-width: min(840px, 90vw);
  max-width: 90vw;
  max-height: 90vh;
  display: flex;
  flex-direction: column;
}

.build-plan-container {
  width: 100%;
  min-width: 0;
  max-width: none;
  min-height: 0;
  align-items: stretch;
  gap: 1rem;
  overflow: hidden;
  color: var(--text);
}

.preview-header {
  display: flex;
  align-items: center;
  gap: 1rem;
  padding-bottom: .75rem;
  border-bottom: 1px solid var(--border);
}

.build-summary {
  display: flex;
  align-items: center;
  flex: 1;
  flex-wrap: wrap;
  gap: .5rem 1rem;
  color: var(--text-muted);
  font-size: .8rem;
}

.build-target {
  flex: 1 1 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 1rem;
  font-weight: 500;
  color: var(--text);
}

.preview-actions {
  display: flex;
  align-items: center;
  gap: 1rem;
}

.preview-actions button {
  padding: 0;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  cursor: pointer;
}

.preview-actions button:hover:not(:disabled) {
  color: var(--text);
}

.preview-actions button:disabled {
  cursor: not-allowed;
  opacity: .5;
}

.build-controls {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}

.direct-toggle,
.extension-filter {
  display: flex;
  align-items: center;
  gap: .75rem;
  color: var(--text-muted);
  font-size: .85rem;
}

.extension-dropdown {
  width: 200px;
}

.build-preview-scroll {
  min-width: 50vw;
  min-height: 0;
  max-height: min(420px, 50vh);
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-gutter: stable;
  scrollbar-width: thin;
  scrollbar-color: var(--surface-4) transparent;
}

.build-preview-scroll::-webkit-scrollbar {
  width: 4px;
}

.build-preview-scroll::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.build-alert {
  padding: .75rem;
  margin-bottom: .75rem;
  border: 1px solid color-mix(in srgb, var(--warning) 45%, transparent);
  border-radius: var(--normal-radius);
  background: color-mix(in srgb, var(--warning) 10%, transparent);
  color: var(--warning);
  font-size: .85rem;
  overflow-wrap: anywhere;
}

.build-warning {
  color: var(--warning);
}

.build-conflict {
  color: var(--danger);
  border-color: var(--danger);
  background: color-mix(in srgb, var(--danger) 10%, transparent);
}

.overwrite-confirmation {
  display: flex;
  align-items: center;
  gap: .5rem;
  font-size: .85rem;
  color: var(--warning);
}

.overwrite-confirmation :deep(.checkbox-container) {
  flex-shrink: 0;
}

.pop-up-actions {
  flex-shrink: 0;
  margin-top: auto;
}

@media (max-width: 600px) {
  .preview-header,
  .build-controls {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
