const ALL_ENTITY = 'all';
const ASSET_ENTITY = 'asset';
const CUSTOM_PRESET = 'custom';
const EDIT_ENTITY = 'edit';
const EPISODE_ENTITY = 'episode';
const SEQUENCE_ENTITY = 'sequence';
const SHOT_ENTITY = 'shot';
const TASK_ENTITY = 'task';

const ASSET_PLACEHOLDER = '<Asset>';
const EDIT_PLACEHOLDER = '<Edit>';
const EPISODE_PLACEHOLDER = '<Episode>';
const SEQUENCE_PLACEHOLDER = '<Sequence>';
const SHOT_PLACEHOLDER = '<Shot>';

const DEFAULT_MAPPING_CAPABILITIES = {
  directoryMapping: true,
  taskOutputs: true,
  statusMapping: true,
  assetTemplates: true,
};

const FALLBACK_ENTITY_TYPES = [EPISODE_ENTITY, SEQUENCE_ENTITY, SHOT_ENTITY, EDIT_ENTITY];
const STANDARD_ENTITIES = new Set([
  '',
  ALL_ENTITY,
  ASSET_ENTITY,
  EDIT_ENTITY,
  EPISODE_ENTITY,
  SEQUENCE_ENTITY,
  SHOT_ENTITY,
]);

const capitalizeLabel = (value) => {
  const text = String(value || '').trim();
  return text ? text.charAt(0).toUpperCase() + text.slice(1) : '';
};

export const getMappingCapabilities = (mappingConfig) => ({
  ...DEFAULT_MAPPING_CAPABILITIES,
  ...(mappingConfig?.capabilities || {}),
});

export const getMappingPresetOptions = (mappingConfig) => {
  const presets = Array.isArray(mappingConfig?.presets) ? mappingConfig.presets : [];
  const options = presets
    .filter(preset => preset?.id)
    .map(preset => ({
      id: preset.id,
      name: preset.name || preset.id,
      selectionValue: preset.id,
    }));
  if (!options.some(option => option.selectionValue === CUSTOM_PRESET)) {
    options.push({ id: CUSTOM_PRESET, name: 'Custom', selectionValue: CUSTOM_PRESET });
  }
  return options;
};

export const createTemplatesFromPreset = (mappingConfig, presetId = '') => {
  const presets = Array.isArray(mappingConfig?.presets) ? mappingConfig.presets : [];
  if (presets.length === 0) return [];
  const targetId = presetId || mappingConfig?.defaultPreset;
  const preset = presets.find(item => item.id === targetId)
    || presets.find(item => item.id === mappingConfig?.defaultPreset)
    || presets[0];

  return (preset?.templates || []).map(tmpl => ({
    id: tmpl.id,
    name: tmpl.name || tmpl.id,
    icon: tmpl.icon || 'folder',
    entity_type: tmpl.entityType || ALL_ENTITY,
    template: tmpl.template || '',
    task_outputs: {},
    task_output_enabled: {},
  }));
};

export const filterTaskTypesForDirectoryStructure = (directoryStructure, taskTypes, mappingConfig = null) => {
  if (directoryStructure?.include_unmapped_entities === true) return taskTypes;

  const configuredPaths = Object.values(directoryStructure?.paths || {});
  const hasSavedStructure = Boolean(directoryStructure?.preset || directoryStructure?.style);
  let templates = configuredPaths;
  if (templates.length === 0 && !hasSavedStructure) {
    templates = createTemplatesFromPreset(mappingConfig, '');
  }
  const includedEntities = new Set(templates.map(template => {
    return String(template.entity_type || template.entityType || '').trim().toLowerCase();
  }).filter(Boolean));
  if (includedEntities.has(ALL_ENTITY)) return taskTypes;

  return taskTypes.filter(taskType => {
    const entityType = String(taskType?.for_entity || '').trim().toLowerCase();
    return !entityType || entityType === TASK_ENTITY || includedEntities.has(entityType);
  });
};

export const getMappingPlaceholders = (mappingConfig) => {
  const placeholders = Array.isArray(mappingConfig?.placeholders) ? mappingConfig.placeholders : [];
  return placeholders
    .filter(item => item?.key)
    .map(item => ({
      key: item.key,
      label: item.label || item.key.slice(1, -1),
      icon: item.icon || 'tag',
      entityType: item.entityType || '',
      sample: item.sample || '',
    }));
};

export const inferDirectoryTemplateEntity = (id, template = '') => {
  const value = `${id || ''} ${template || ''}`.toLowerCase();
  if (value.includes(EDIT_PLACEHOLDER.toLowerCase()) || value.includes(EDIT_ENTITY)) return EDIT_ENTITY;
  if (value.includes(SHOT_PLACEHOLDER.toLowerCase()) || value.includes(SHOT_ENTITY)) return SHOT_ENTITY;
  if (value.includes(SEQUENCE_PLACEHOLDER.toLowerCase()) || value.includes(SEQUENCE_ENTITY)) return SEQUENCE_ENTITY;
  if (value.includes(EPISODE_PLACEHOLDER.toLowerCase()) || value.includes(EPISODE_ENTITY)) return EPISODE_ENTITY;
  if (value.includes(ASSET_PLACEHOLDER.toLowerCase()) || value.includes(ASSET_ENTITY)) return ASSET_ENTITY;
  return '';
};

export const resolveTemplateEntity = (template) => {
  const explicit = String(template?.entity_type || '').trim().toLowerCase();
  if (explicit) return explicit;
  return inferDirectoryTemplateEntity(template?.id, template?.template);
};

export const filterTaskTypesForTemplate = (template, taskTypes) => {
  const entity = resolveTemplateEntity(template);
  if (!entity || entity === ALL_ENTITY) return taskTypes;

  const hasEntityScopedTypes = taskTypes.some(taskType => {
    const scope = String(taskType.for_entity || '').toLowerCase();
    return scope && scope !== TASK_ENTITY;
  });
  if (!hasEntityScopedTypes) return taskTypes;

  return taskTypes.filter(taskType => {
    const scope = String(taskType.for_entity || '').toLowerCase();
    return !scope || scope === TASK_ENTITY || scope === entity;
  });
};

export const getDefaultTaskOutput = (template, taskType, mappingConfig = null) => {
  const entity = resolveTemplateEntity(template);
  const manifestMatch = getMappingPlaceholders(mappingConfig).find(
    placeholder => String(placeholder.entityType || '').trim().toLowerCase() === entity
  );
  const subjectPlaceholders = {
    [ASSET_ENTITY]: ASSET_PLACEHOLDER,
    [EDIT_ENTITY]: EDIT_PLACEHOLDER,
    [EPISODE_ENTITY]: EPISODE_PLACEHOLDER,
    [SEQUENCE_ENTITY]: SEQUENCE_PLACEHOLDER,
    [SHOT_ENTITY]: SHOT_PLACEHOLDER,
  };
  let subjectPlaceholder = manifestMatch?.key || subjectPlaceholders[entity];
  if (!subjectPlaceholder) {
    subjectPlaceholder = entity && entity !== ALL_ENTITY
      ? `<${capitalizeLabel(entity)}>`
      : ASSET_PLACEHOLDER;
  }
  return `${subjectPlaceholder}-${String(taskType || '').toLowerCase()}`;
};

export const fillDefaultTaskOutputs = (template, taskTypes, mappingConfig = null) => {
  const taskOutputs = { ...(template.task_outputs || {}) };

  for (const taskType of taskTypes) {
    const taskTypeName = taskType.name;
    const isEnabled = template.task_output_enabled?.[taskTypeName] !== false;
    const hasOutput = String(taskOutputs[taskTypeName] || '').trim() !== '';
    if (!taskTypeName || !isEnabled || hasOutput) continue;

    taskOutputs[taskTypeName] = getDefaultTaskOutput(template, taskTypeName, mappingConfig);
  }

  return taskOutputs;
};

export const getDirectoryTemplatePreviewValues = (template, mappingConfig = null) => {
  const entity = resolveTemplateEntity(template);
  const manifestPlaceholders = getMappingPlaceholders(mappingConfig);

  if (manifestPlaceholders.length > 0) {
    const values = { TemplateExtension: '.ext' };
    for (const placeholder of manifestPlaceholders) {
      if (placeholder.key.startsWith('<') && placeholder.key.endsWith('>')) {
        values[placeholder.key.slice(1, -1)] = placeholder.sample;
      }
    }
    const entityPlaceholder = manifestPlaceholders.find(
      item => String(item.entityType || '').trim().toLowerCase() === entity
    ) || manifestPlaceholders.find(
      item => String(item.entityType || '').trim().toLowerCase() === ASSET_ENTITY
    );
    const subject = entityPlaceholder?.sample || values.Asset || 'item';
    const taskType = values.AssetType || 'task';
    values.OutputName = `${subject}-${taskType}`;
    return values;
  }

  const taskType = {
    [EDIT_ENTITY]: 'edit',
    [EPISODE_ENTITY]: 'storyboard',
    [SEQUENCE_ENTITY]: 'layout',
    [SHOT_ENTITY]: 'animation',
  }[entity] || 'modeling';
  const subject = {
    [EDIT_ENTITY]: 'director-cut',
    [EPISODE_ENTITY]: 'ep01',
    [SEQUENCE_ENTITY]: 'seq001',
    [SHOT_ENTITY]: 'shot010',
  }[entity] || (STANDARD_ENTITIES.has(entity) ? 'hero' : `${entity}01`);

  const values = {
    Episode: 'ep01',
    Sequence: 'seq001',
    Shot: 'shot010',
    Edit: 'director-cut',
    CollectionType: 'character',
    Category: 'heroes',
    Asset: 'hero',
    AssetType: taskType,
    OutputName: `${subject}-${taskType}`,
    TemplateExtension: '.ext',
  };

  if (!STANDARD_ENTITIES.has(entity)) {
    values[capitalizeLabel(entity)] = subject;
  }

  return values;
};

export const buildEntityTypeOptions = (collectionTypes = [], existingEntityTypes = [], mappingConfig = null) => {
  const options = [
    { id: ALL_ENTITY, name: 'All', selectionValue: ALL_ENTITY },
    { id: ASSET_ENTITY, name: 'Asset', selectionValue: ASSET_ENTITY },
  ];
  const seen = new Set([ALL_ENTITY, ASSET_ENTITY]);

  const addOption = (label, rawId = '') => {
    const trimmedLabel = String(label || '').trim();
    if (!trimmedLabel) return;
    const selectionValue = trimmedLabel.toLowerCase();
    if (seen.has(selectionValue)) return;
    seen.add(selectionValue);
    options.push({
      id: String(rawId || selectionValue),
      name: capitalizeLabel(trimmedLabel),
      selectionValue,
    });
  };

  const normalizedCollectionTypes = Array.isArray(collectionTypes) ? collectionTypes : [];
  for (const item of normalizedCollectionTypes) {
    if (typeof item === 'string') {
      addOption(item);
      continue;
    }
    const label = item?.name || item?.Name || item?.id || item?.ID || '';
    addOption(label, item?.id || item?.ID || '');
  }

  if (normalizedCollectionTypes.length === 0) {
    if (mappingConfig) {
      const placeholderEntities = (mappingConfig.placeholders || []).map(item => item.entityType);
      const presetEntities = (mappingConfig.presets || []).flatMap(
        preset => (preset.templates || []).map(tmpl => tmpl.entityType)
      );
      for (const entityType of [...placeholderEntities, ...presetEntities]) {
        if (String(entityType || '').trim().toLowerCase() !== ALL_ENTITY) {
          addOption(entityType, entityType);
        }
      }
    } else {
      for (const fallbackType of FALLBACK_ENTITY_TYPES) {
        addOption(fallbackType, fallbackType);
      }
    }
  }

  for (const existingType of existingEntityTypes || []) {
    addOption(existingType, existingType);
  }

  return options;
};
