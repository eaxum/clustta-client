<template>
  <div class="modal-container large-modal" v-esc="closeModal">
    <HeaderArea :title="'Directory Mapping'" :icon="'file-path'" />

    <div class="general-container">
      <MappingModalSkeleton v-if="isLoading" directory />

      <div v-else class="mapping-content">
        <!-- Preset and Style Row -->
        <div class="config-row">
          <div class="config-item">
            <span class="config-label">Preset</span>
            <DropDownBox :items="presetOptions" :selectedItem="selectedPreset" :onSelect="applyPreset"
              :placeHolder="'Select preset'" :useFilter="false" :fullWidth="true" />
          </div>

          <div class="config-item">
            <span class="config-label">Naming Style</span>
            <DropDownBox :items="styleOptions" :selectedItem="namingStyle" :onSelect="(val) => namingStyle = val"
              :placeHolder="'Select style'" :useFilter="false" :fullWidth="true" />
          </div>
        </div>

        <div class="inclusion-policy">
          <CheckBox
            v-model="includeUnmappedEntities"
            ariaLabel="Include entities without a path template"
          />
          <span class="inclusion-policy-copy">
            <span class="inclusion-policy-label">Include entities without a path template</span>
            <span class="inclusion-policy-description">
              Unmapped entities use their external hierarchy. When disabled, they are excluded from imports.
            </span>
          </span>
        </div>

        <!-- Path Templates -->
        <div class="templates-section">
          <div class="templates-header">
            <h3 class="section-title">Path Templates</h3>
            <ActionButton v-if="mappingCapabilities.taskOutputs" :icon="getAppIcon('sparkles')" :label="'Auto'" :buttonFunction="autoAssignTaskOutputs"
              :showLabel="true" :useBackground="true" :isDisabled="externalTaskTypes.length === 0" />
          </div>

          <!-- Dynamic Templates -->
          <div v-for="template in customTemplates" :key="template.id" class="template-item">
            <div class="template-header">
              <FormInput v-model="template.name" class="template-name-input" placeholder="Template name" />
              <div class="template-entity-select">
                <DropDownBox
                  :items="entityTypeOptions"
                  :selectedItem="template.entity_type || 'all'"
                  :onSelect="(val) => { template.entity_type = val; }"
                  :useFilter="false"
                  :fullWidth="true"
                  :minHeight="32"
                  :ariaLabel="$t('integrations.entityType')"
                />
              </div>
              <ActionButton :icon="getAppIcon('minus-circle')" v-tooltip="'Remove template'" :buttonFunction="() => removeTemplate(template.id)" />
            </div>
            <FormInput v-model="template.template" class="template-input"
              @focusin="activeTemplateField = { id: template.id, input: $event.target }"
              placeholder="<CollectionType>/<Asset>/<AssetType><TemplateExtension>" />
            <div class="template-preview">
              <span class="preview-label">Preview:</span>
              <span class="preview-path">{{ getTemplatePreview(template) }}</span>
            </div>

            <div v-if="mappingCapabilities.taskOutputs" class="task-output-section">
              <button type="button" class="task-output-toggle" :aria-expanded="isTaskOutputExpanded(template.id)"
                @click="toggleTaskOutputs(template.id)">
                <img :src="getAppIcon('chevron-down')" alt="" class="task-output-chevron" />
                <span>Task outputs</span>
                <span class="task-output-divider" aria-hidden="true"></span>
                <span class="task-output-count">{{ configuredTaskOutputCount(template) }}/{{ getTemplateTaskTypes(template).length }}</span>
              </button>

              <div v-if="isTaskOutputExpanded(template.id)" class="task-output-rows">
                <div v-if="externalTaskTypes.length === 0" class="task-output-empty">
                  Connect to the integration to load task types.
                </div>
                <div v-else-if="getTemplateTaskTypes(template).length === 0" class="task-output-empty">
                  No task types match this template's task set.
                </div>
                <div v-for="taskType in getTemplateTaskTypes(template)" :key="`${template.id}-${taskType.id || taskType.name}`" class="task-output-row">
                  <CheckBox
                    :modelValue="isTaskOutputEnabled(template, taskType.name)"
                    :ariaLabel="`${isTaskOutputEnabled(template, taskType.name) ? 'Exclude' : 'Include'} ${taskType.name}`"
                    @update:modelValue="setTaskOutputEnabled(template, taskType.name, $event)"
                  />
                  <span class="task-output-name">{{ taskType.name }}</span>
                  <FormInput
                    class="task-output-input"
                    v-model="template.task_outputs[taskType.name]"
                    :placeholder="getDefaultTaskOutput(template, taskType.name, mappingConfig)"
                    :disabled="!isTaskOutputEnabled(template, taskType.name)"
                  />
                </div>
              </div>
            </div>
          </div>

          <!-- Add Template Button -->
          <ActionButton :icon="getAppIcon('plus-circle')" :label="'Add Template'" :showLabel="true" :useOutline="true"
            :buttonFunction="addTemplate" />
        </div>

        <!-- Placeholders -->
        <div class="placeholders-section">
          <h3 class="section-title">Available Placeholders</h3>
          <p class="section-description">Click to insert at cursor position</p>
          <div class="placeholders-grid">
            <Chip v-for="placeholder in placeholders" :key="placeholder.key" :icon="getAppIcon(placeholder.icon)"
              :label="placeholder.label" :readonly="true" @click="insertPlaceholder(placeholder.key)" />
          </div>
        </div>
      </div>
    </div>

    <!-- Actions (outside scrollable container) -->
    <div class="pop-up-actions">
      <GeneralButton :label="$t('common.cancel')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" />
      <GeneralButton :label="'Save'" :fullWidth="true" :buttonFunction="saveMapping" :isActive="!isLoading && isDirty" :loading="isSaving" />
    </div>
  </div>
</template>

<script setup>
// imports
import { computed, nextTick, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  buildEntityTypeOptions,
  createTemplatesFromPreset,
  filterTaskTypesForTemplate,
  fillDefaultTaskOutputs,
  getDefaultTaskOutput,
  getDirectoryTemplatePreviewValues,
  getMappingCapabilities,
  getMappingPlaceholders,
  getMappingPresetOptions,
  inferDirectoryTemplateEntity,
} from '@/lib/directoryMapping';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import CheckBox from '@/instances/common/components/CheckBox.vue';
import Chip from '@/instances/common/components/Chip.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import FormInput from '@/instances/desktop/components/FormInput.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import MappingModalSkeleton from '@/instances/desktop/components/MappingModalSkeleton.vue';

// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useIntegrationStore } from '@/stores/integrations';
import { useNotificationStore } from '@/stores/notifications';

const { t } = useI18n();
const desktopModals = useDesktopModalStore();
const iconStore = useIconStore();
const integrationStore = useIntegrationStore();
const notificationStore = useNotificationStore();

// refs
let activeTemplateField = null;
const customTemplates = ref([]);
const expandedTaskOutputs = ref({});
const includeUnmappedEntities = ref(false);
const isLoading = ref(true);
const isSaving = ref(false);
const namingStyle = ref('lowercase');
const originalSnapshot = ref('');
const selectedPreset = ref('');

// computed

// Serializes the editable state so it can be compared for changes.
const serializeState = () => {
  return JSON.stringify({
    preset: selectedPreset.value,
    style: namingStyle.value,
    include_unmapped_entities: includeUnmappedEntities.value,
    templates: customTemplates.value.map(t => ({
      id: t.id,
      entity_type: t.entity_type || '',
      name: t.name,
      icon: t.icon,
      template: t.template,
      task_outputs: t.task_outputs || {},
      task_output_enabled: t.task_output_enabled || {},
    })),
  });
};

// Returns whether the editable state differs from the originally loaded state.
const isDirty = computed(() => {
  return serializeState() !== originalSnapshot.value;
});

const styleOptions = computed(() => ['lowercase', 'uppercase', 'capitalize', 'kebab-case']);

const mappingConfig = computed(() => {
  return integrationStore.getIntegration(integrationStore.linkedIntegrationId)?.mapping || null;
});

const mappingCapabilities = computed(() => {
  return getMappingCapabilities(mappingConfig.value);
});

const placeholders = computed(() => getMappingPlaceholders(mappingConfig.value));

const presetOptions = computed(() => getMappingPresetOptions(mappingConfig.value));

const entityTypeOptions = computed(() => {
  return buildEntityTypeOptions(
    integrationStore.externalCollectionTypes || [],
    customTemplates.value.map(template => template.entity_type),
    mappingConfig.value
  );
});

const externalTaskTypes = computed(() => {
  return (integrationStore.externalAssetTypes || [])
    .map(type => ({
      id: type?.id || type?.ID || '',
      name: type?.name || type?.Name || type,
      for_entity: type?.for_entity || type?.ForEntity || '',
    }))
    .filter(type => type.name);
});

// methods
// Adds a new blank template.
const addTemplate = () => {
  const id = `template_${Date.now()}`;
  customTemplates.value.push({
    id,
    name: 'New Template',
    icon: 'folder',
    entity_type: 'all',
    template: mappingConfig.value?.presets?.[0]?.templates?.[0]?.template || '<OutputName><TemplateExtension>',
    task_outputs: {},
    task_output_enabled: {},
  });
};

// Applies a preset template configuration.
const applyPreset = (preset) => {
  selectedPreset.value = preset;
  if (preset !== 'custom') {
    customTemplates.value = createTemplatesFromPreset(mappingConfig.value, preset);
  }
};

// Closes the modal.
const closeModal = () => {
  const returnTo = integrationStore.consumeDirectoryMappingReturnTo();
  desktopModals.setModalVisibility('directoryMappingModal', false);
  if (returnTo) {
    desktopModals.setModalVisibility(returnTo, true);
  }
};

// Returns the app icon path.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Returns preview for a template.
const getTemplatePreview = (template) => {
  return resolvePath(template.template, getDirectoryTemplatePreviewValues(template, mappingConfig.value));
};

const configuredTaskOutputCount = (template) => {
  return getTemplateTaskTypes(template)
    .filter(taskType => isTaskOutputEnabled(template, taskType.name))
    .length;
};

const autoAssignTaskOutputs = () => {
  for (const template of customTemplates.value) {
    const taskTypes = getTemplateTaskTypes(template);
    template.task_outputs = fillDefaultTaskOutputs(template, taskTypes, mappingConfig.value);
  }
};

const isTaskOutputEnabled = (template, taskType) => {
  return template.task_output_enabled?.[taskType] !== false;
};

const setTaskOutputEnabled = (template, taskType, enabled) => {
  template.task_output_enabled = {
    ...(template.task_output_enabled || {}),
    [taskType]: enabled,
  };
};

const isTaskOutputExpanded = (templateId) => {
  return !!expandedTaskOutputs.value[templateId];
};

const toggleTaskOutputs = (templateId) => {
  expandedTaskOutputs.value = {
    ...expandedTaskOutputs.value,
    [templateId]: !expandedTaskOutputs.value[templateId],
  };
};

const getTemplateTaskTypes = (template) => {
  return filterTaskTypesForTemplate(template, externalTaskTypes.value);
};

// Inserts a placeholder at cursor position in the active input.
const insertPlaceholder = async (placeholder) => {
  if (!activeTemplateField?.input.isConnected) return;

  const { id, input } = activeTemplateField;
  const template = customTemplates.value.find(t => t.id === id);
  if (!template) return;

  const { selectionStart, selectionEnd } = input;
  const value = template.template;
  template.template = value.slice(0, selectionStart) + placeholder + value.slice(selectionEnd);

  await nextTick();
  if (!input.isConnected) return;
  const cursor = selectionStart + placeholder.length;
  input.focus();
  input.setSelectionRange(cursor, cursor);
};

// Removes a custom template.
const removeTemplate = (id) => {
  customTemplates.value = customTemplates.value.filter(t => t.id !== id);
};

// Resolves a path template with sample values.
const resolvePath = (template, values) => {
  let result = template;
  for (const [key, value] of Object.entries(values)) {
    const placeholder = `<${key}>`;
    let resolvedValue = value;

    // Apply naming style
    switch (namingStyle.value) {
      case 'lowercase':
        resolvedValue = value.toLowerCase();
        break;
      case 'uppercase':
        resolvedValue = value.toUpperCase();
        break;
      case 'capitalize':
        resolvedValue = value.charAt(0).toUpperCase() + value.slice(1).toLowerCase();
        break;
      case 'kebab-case':
        resolvedValue = value.toLowerCase().replace(/\s+/g, '-');
        break;
    }

    result = result.replace(new RegExp(placeholder, 'g'), resolvedValue);
  }
  return result;
};

// Saves the directory mapping configuration.
const saveMapping = async () => {
  if (isLoading.value) return;
  isSaving.value = true;
  try {
    // Build paths object from custom templates
    const paths = {};
    customTemplates.value.forEach(t => {
      paths[t.id] = {
        entity_type: t.entity_type || '',
        name: t.name,
        icon: t.icon,
        template: t.template,
        task_outputs: t.task_outputs || {},
        task_output_enabled: t.task_output_enabled || {},
      };
    });

    await integrationStore.saveDirectoryStructure({
      preset: selectedPreset.value,
      style: namingStyle.value,
      include_unmapped_entities: includeUnmappedEntities.value,
      paths,
    });
    originalSnapshot.value = serializeState();
    notificationStore.addNotification('Directory mapping saved','', 'success');
    closeModal();
  } catch (error) {
    notificationStore.addNotification(error.message || 'Failed to save', '', 'error');
  } finally {
    isSaving.value = false;
  }
};

// lifecycle hooks
onMounted(async () => {
  try {
    await Promise.all([
      integrationStore.loadTypeMappings(),
      integrationStore.availableIntegrations.length
        ? Promise.resolve()
        : integrationStore.loadAvailableIntegrations(),
    ]);
    try {
      await integrationStore.getExternalTypes();
    } catch (error) {
      console.warn('Failed to load external task types:', error);
    }
    const structure = integrationStore.typeMappings?.directory_structure;
    selectedPreset.value = structure?.preset || mappingConfig.value?.defaultPreset || 'custom';
    namingStyle.value = structure?.style || mappingConfig.value?.defaultStyle || 'lowercase';
    includeUnmappedEntities.value = structure?.include_unmapped_entities === true;

    if (structure?.paths && Object.keys(structure.paths).length > 0) {
      customTemplates.value = Object.entries(structure.paths).map(([id, data]) => ({
        id,
        name: data.name || id,
        icon: data.icon || 'folder',
        entity_type: data.entity_type || inferDirectoryTemplateEntity(id, data.template || '') || 'all',
        template: data.template || '',
        task_outputs: data.task_outputs || {},
        task_output_enabled: data.task_output_enabled || {},
      }));
    } else {
      customTemplates.value = createTemplatesFromPreset(mappingConfig.value, selectedPreset.value);
    }
    originalSnapshot.value = serializeState();
  } catch (error) {
    console.error('Failed to load directory structure:', error);
  } finally {
    isLoading.value = false;
  }
});
</script>

<style scoped>
@import "@/assets/desktop.css";

.modal-container {
  max-height: 85vh;
  max-width: 800px;
}

.general-container {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  padding: 1rem;
  overflow-y: auto;
  width: 800px;
  max-width: 800px;
}

.general-container::-webkit-scrollbar {
  width: 4px;
}

.general-container::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-inverse);
}

.general-container::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
}

.mapping-content {
  display: flex;
  flex-direction: column;
  gap: 1.5rem;
}

.config-row {
  display: flex;
  gap: 1rem;
}

.config-item {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.config-label {
  font-size: 0.875rem;
  color: var(--text);
}

.inclusion-policy {
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  padding: 0.75rem;
  border-radius: var(--large-radius);
  background-color: var(--surface-2);
}

.inclusion-policy-copy {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}

.inclusion-policy-label {
  color: var(--text);
  font-size: 0.875rem;
  font-weight: 500;
}

.inclusion-policy-description {
  color: var(--text-muted);
  font-size: 0.75rem;
}

.templates-section,
.placeholders-section {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.templates-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.section-title {
  font-size: 1rem;
  font-weight: 600;
  color: var(--text);
  margin: 0;
}

.section-description {
  font-size: 0.75rem;
  color: var(--text);
  margin: 0;
}

.template-item {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  padding: 0.75rem;
  background-color: var(--surface-3);
  border-radius: var(--large-radius);
  outline: var(--transparent-line);
  outline-offset: -1px ;
}

.template-header {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.template-entity-select {
  width: 150px;
  flex-shrink: 0;
}

.template-icon {
  width: 16px;
  height: 16px;
}

.template-name-input {
  flex: 1;
}

.template-name-input,
.template-input,
.task-output-input {
  min-width: 0;
  margin-bottom: 0;
}

.template-name-input :deep(.form-input),
.template-input :deep(.form-input),
.task-output-input :deep(.form-input) {
  height: 32px;
  padding-block: 0;
}

.template-label {
  font-size: 0.875rem;
  font-weight: 500;
  color: var(--text);
}

.template-input :deep(.form-input),
.task-output-input :deep(.form-input) {
  font-family: var(--font-family-monospace);
}

.template-preview {
  display: flex;
  gap: 0.5rem;
  font-size: 0.75rem;
}

.preview-label {
  color: var(--text);
}

.preview-path {
  color: var(--text);
  font-family: var(--font-family-monospace);
}

.task-output-section {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.task-output-toggle {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  width: 100%;
  padding: 0.25rem 0.5rem;
  border: 0;
  background: transparent;
  color: var(--text);
  cursor: pointer;
  font-size: 13px;
  font-weight: 500;
  text-align: left;
}

.task-output-chevron {
  width: 10px;
  height: 10px;
  opacity: .65;
  filter: invert(calc(1 - var(--icon-invert)));
  transform: rotate(-90deg);
  transition: transform .15s ease;
}

.task-output-toggle[aria-expanded="true"] .task-output-chevron {
  transform: rotate(0);
}

.task-output-divider {
  flex: 1;
  height: 1px;
  background-color: var(--border);
}

.task-output-count {
  color: var(--text-muted);
  font-size: 0.75rem;
}

.task-output-rows {
  display: grid;
  grid-template-columns: 1fr;
  gap: 0.35rem;
  padding: 0.5rem;
  background-color: var(--bg);
  outline: var(--transparent-line);
  outline-offset: -1px;
  border-radius: var(--normal-radius);
}

.task-output-row {
  display: grid;
  grid-template-columns: 24px minmax(120px, 1fr) minmax(220px, 2fr);
  align-items: center;
  gap: 0.5rem;
}

.task-output-name,
.task-output-empty {
  color: var(--text);
  font-size: 0.75rem;
}

.placeholders-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 0.5rem;
}

.placeholders-grid .chip {
  cursor: pointer;
}

.pop-up-actions {
  display: flex;
  gap: 0.5rem;
  padding: 0.5rem 1rem 1rem 1rem;
  width: 800px;
  box-sizing: border-box;
}
</style>
