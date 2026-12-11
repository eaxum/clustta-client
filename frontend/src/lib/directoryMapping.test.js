import assert from 'node:assert/strict';
import test from 'node:test';

import {
  buildEntityTypeOptions,
  createTemplatesFromPreset,
  filterTaskTypesForTemplate,
  fillDefaultTaskOutputs,
  filterTaskTypesForDirectoryStructure,
  getDefaultTaskOutput,
  getDirectoryTemplatePreviewValues,
  getMappingCapabilities,
  getMappingPlaceholders,
  getMappingPresetOptions,
  inferDirectoryTemplateEntity,
} from './directoryMapping.js';

const assetTemplate = {
  id: 'asset',
  template: 'Assets/<CollectionType>/<Asset>/<OutputName><TemplateExtension>',
};
const shotTemplate = {
  id: 'shot',
  template: 'Episodes/<Episode>/<Sequence>/<Shot>/<OutputName><TemplateExtension>',
};
const editTemplate = {
  id: 'edit',
  template: 'Edits/<Edit>/<OutputName><TemplateExtension>',
};

test('directory mapping identifies asset, shot, and edit templates', () => {
  assert.equal(inferDirectoryTemplateEntity(assetTemplate.id, assetTemplate.template), 'asset');
  assert.equal(inferDirectoryTemplateEntity(shotTemplate.id, shotTemplate.template), 'shot');
  assert.equal(inferDirectoryTemplateEntity(editTemplate.id, editTemplate.template), 'edit');
});

test('generic task types are available to asset and shot templates', () => {
  const taskTypes = [
    { name: 'Modeling', for_entity: 'task' },
    { name: 'Texture', for_entity: 'task' },
  ];

  assert.deepEqual(filterTaskTypesForTemplate(assetTemplate, taskTypes), taskTypes);
  assert.deepEqual(filterTaskTypesForTemplate(shotTemplate, taskTypes), taskTypes);
});

test('entity-scoped task types only appear on matching templates', () => {
  const assetTask = { name: 'Modeling', for_entity: 'asset' };
  const shotTask = { name: 'Animation', for_entity: 'shot' };
  const genericTask = { name: 'Review', for_entity: 'task' };
  const taskTypes = [assetTask, shotTask, genericTask];

  assert.deepEqual(filterTaskTypesForTemplate(assetTemplate, taskTypes), [assetTask, genericTask]);
  assert.deepEqual(filterTaskTypesForTemplate(shotTemplate, taskTypes), [shotTask, genericTask]);
});

test('directory structure filters task types to configured entity scopes', () => {
  const taskTypes = [
    { name: 'Modeling', for_entity: 'asset' },
    { name: 'Animation', for_entity: 'shot' },
    { name: 'Review', for_entity: 'task' },
  ];
  const directoryStructure = {
    paths: {
      asset: { entity_type: 'asset', template: 'Assets/<Asset>' },
    },
  };

  assert.deepEqual(
    filterTaskTypesForDirectoryStructure(directoryStructure, taskTypes),
    [taskTypes[0], taskTypes[2]]
  );
});

test('directory structure includes every task type when unmatched entities are enabled', () => {
  const taskTypes = [
    { name: 'Modeling', for_entity: 'asset' },
    { name: 'Animation', for_entity: 'shot' },
  ];

  assert.deepEqual(
    filterTaskTypesForDirectoryStructure({ include_unmapped_entities: true }, taskTypes),
    taskTypes
  );
});

test('explicit empty directory structure hides entity-scoped task types', () => {
  const taskTypes = [{ name: 'Modeling', for_entity: 'asset' }];
  const mappingConfig = {
    defaultPreset: 'assets',
    presets: [{
      id: 'assets',
      templates: [{ id: 'asset', entityType: 'asset', template: 'Assets/<Asset>' }],
    }],
  };

  assert.deepEqual(
    filterTaskTypesForDirectoryStructure({ preset: 'custom', style: 'lowercase', paths: {} }, taskTypes, mappingConfig),
    []
  );
});

test('edit-scoped task types only appear on edit templates', () => {
  const editTask = { name: 'Edit', for_entity: 'edit' };
  const shotTask = { name: 'Animation', for_entity: 'shot' };
  const taskTypes = [editTask, shotTask];

  assert.deepEqual(filterTaskTypesForTemplate(editTemplate, taskTypes), [editTask]);
});

test('task output defaults use the matching entity placeholder', () => {
  assert.equal(getDefaultTaskOutput(assetTemplate, 'Modeling'), '<Asset>-modeling');
  assert.equal(getDefaultTaskOutput(shotTemplate, 'Animation'), '<Shot>-animation');
  assert.equal(getDefaultTaskOutput(editTemplate, 'Edit'), '<Edit>-edit');
});

test('edit directory preview uses the edit entity name', () => {
  const values = getDirectoryTemplatePreviewValues(editTemplate);

  assert.equal(values.Edit, 'director-cut');
  assert.equal(values.OutputName, 'director-cut-edit');
});

test('directory mapping previews use matching task output examples', () => {
  assert.equal(getDirectoryTemplatePreviewValues(assetTemplate).OutputName, 'hero-modeling');
  assert.equal(getDirectoryTemplatePreviewValues(shotTemplate).OutputName, 'shot010-animation');
});

test('unclassified templates retain the asset default', () => {
  const customTemplate = { id: 'custom', template: '<CollectionType>/<OutputName>' };

  assert.equal(getDefaultTaskOutput(customTemplate, 'Modeling'), '<Asset>-modeling');
  assert.equal(getDirectoryTemplatePreviewValues(customTemplate).OutputName, 'hero-modeling');
});

test('auto task outputs fill blank enabled fields for each entity', () => {
  const assetOutputs = fillDefaultTaskOutputs(assetTemplate, [{ name: 'Modeling' }]);
  const shotOutputs = fillDefaultTaskOutputs(shotTemplate, [{ name: 'Animation' }]);

  assert.deepEqual(assetOutputs, { Modeling: '<Asset>-modeling' });
  assert.deepEqual(shotOutputs, { Animation: '<Shot>-animation' });
});

test('auto task outputs preserve custom values and skip disabled fields', () => {
  const template = {
    ...shotTemplate,
    task_outputs: { Animation: 'custom-animation' },
    task_output_enabled: { Lighting: false },
  };

  const outputs = fillDefaultTaskOutputs(template, [
    { name: 'Animation' },
    { name: 'Lighting' },
    { name: 'Compositing' },
  ]);

  assert.deepEqual(outputs, {
    Animation: 'custom-animation',
    Compositing: '<Shot>-compositing',
  });
});

test('directory mapping infers episode and sequence while keeping shot priority', () => {
  assert.equal(
    inferDirectoryTemplateEntity('template_123', 'Episodes/<Episode>/<OutputName><TemplateExtension>'),
    'episode'
  );
  assert.equal(
    inferDirectoryTemplateEntity('template_456', 'Episodes/<Episode>/<Sequence>/<OutputName><TemplateExtension>'),
    'sequence'
  );
  assert.equal(
    inferDirectoryTemplateEntity('shot', 'Episodes/<Episode>/<Sequence>/<Shot>/<OutputName><TemplateExtension>'),
    'shot'
  );
});

test('explicit entity_type filters task types including episode, scene, and all', () => {
  const assetTask = { name: 'Modeling', for_entity: 'asset' };
  const episodeTask = { name: 'Storyboard', for_entity: 'episode' };
  const sceneTask = { name: 'Scene Layout', for_entity: 'scene' };
  const genericTask = { name: 'Review', for_entity: 'task' };
  const taskTypes = [assetTask, episodeTask, sceneTask, genericTask];

  const episodeTemplate = {
    id: 'template_123',
    entity_type: 'episode',
    template: 'Episodes/<Episode>/<OutputName><TemplateExtension>',
  };
  const sceneTemplate = {
    id: 'template_456',
    entity_type: 'scene',
    template: 'Scenes/<Scene>/<OutputName><TemplateExtension>',
  };
  const allTemplate = {
    id: 'template_789',
    entity_type: 'all',
    template: '<CollectionType>/<OutputName>',
  };

  assert.deepEqual(filterTaskTypesForTemplate(episodeTemplate, taskTypes), [episodeTask, genericTask]);
  assert.deepEqual(filterTaskTypesForTemplate(sceneTemplate, taskTypes), [sceneTask, genericTask]);
  assert.deepEqual(filterTaskTypesForTemplate(allTemplate, taskTypes), taskTypes);
});

test('task output defaults and previews support episode, sequence, and custom scene entities', () => {
  const episodeTemplate = {
    id: 'template_1',
    entity_type: 'episode',
    template: 'Episodes/<Episode>/<OutputName><TemplateExtension>',
  };
  const sequenceTemplate = {
    id: 'template_2',
    entity_type: 'sequence',
    template: 'Episodes/<Episode>/<Sequence>/<OutputName><TemplateExtension>',
  };
  const sceneTemplate = {
    id: 'template_3',
    entity_type: 'scene',
    template: 'Scenes/<Scene>/<OutputName><TemplateExtension>',
  };

  assert.equal(getDefaultTaskOutput(episodeTemplate, 'Storyboard'), '<Episode>-storyboard');
  assert.equal(getDefaultTaskOutput(sequenceTemplate, 'Layout'), '<Sequence>-layout');
  assert.equal(getDefaultTaskOutput(sceneTemplate, 'Compositing'), '<Scene>-compositing');

  assert.equal(getDirectoryTemplatePreviewValues(episodeTemplate).OutputName, 'ep01-storyboard');
  assert.equal(getDirectoryTemplatePreviewValues(sequenceTemplate).OutputName, 'seq001-layout');

  const scenePreview = getDirectoryTemplatePreviewValues(sceneTemplate);
  assert.equal(scenePreview.Scene, 'scene01');
  assert.equal(scenePreview.OutputName, 'scene01-modeling');
});

test('buildEntityTypeOptions normalizes provider types, falls back when empty, and deduplicates', () => {
  const kitsuOptions = buildEntityTypeOptions([
    { id: 'episode', name: 'Episode' },
    { id: 'sequence', name: 'Sequence' },
    { id: 'shot', name: 'Shot' },
    { id: 'edit', name: 'Edit' },
    { id: 'uuid-char', name: 'Character' },
    { id: 'uuid-dup', name: 'character' },
  ]);

  assert.deepEqual(
    kitsuOptions.map(o => o.selectionValue),
    ['all', 'asset', 'episode', 'sequence', 'shot', 'edit', 'character']
  );

  const stairwayOptions = buildEntityTypeOptions([{ id: 'scene', name: 'Scene' }]);
  assert.deepEqual(
    stairwayOptions.map(o => ({ name: o.name, selectionValue: o.selectionValue })),
    [
      { name: 'All', selectionValue: 'all' },
      { name: 'Asset', selectionValue: 'asset' },
      { name: 'Scene', selectionValue: 'scene' },
    ]
  );

  const offlineOptions = buildEntityTypeOptions([], ['scene']);
  assert.deepEqual(
    offlineOptions.map(o => o.selectionValue),
    ['all', 'asset', 'episode', 'sequence', 'shot', 'edit', 'scene']
  );
});

test('manifest helpers derive capabilities, presets, placeholders, and previews from extension manifest', () => {
  const stairwayMapping = {
    defaultPreset: 'scenes',
    defaultStyle: 'lowercase',
    presets: [
      {
        id: 'scenes',
        name: 'Scenes',
        templates: [
          {
            id: 'scene',
            name: 'Scenes',
            icon: 'clapperboard',
            entityType: 'scene',
            template: 'Scenes/<Scene>/<OutputName><TemplateExtension>',
          },
        ],
      },
    ],
    placeholders: [
      { key: '<Scene>', label: 'Scene', icon: 'clapperboard', entityType: 'scene', sample: 'scene01' },
      { key: '<AssetType>', label: 'AssetType', icon: 'file', sample: 'animation' },
      { key: '<OutputName>', label: 'OutputName', icon: 'file-name', sample: 'scene01-animation' },
      { key: '<TemplateExtension>', label: 'TemplateExtension', icon: 'extension', sample: '.ext' },
    ],
    capabilities: {
      directoryMapping: true,
      taskOutputs: true,
      statusMapping: false,
      assetTemplates: true,
    },
  };

  assert.deepEqual(getMappingCapabilities(stairwayMapping), {
    directoryMapping: true,
    taskOutputs: true,
    statusMapping: false,
    assetTemplates: true,
  });
  assert.deepEqual(
    getMappingPresetOptions(stairwayMapping).map(o => o.selectionValue),
    ['scenes', 'custom']
  );

  const templates = createTemplatesFromPreset(stairwayMapping, 'scenes');
  assert.equal(templates.length, 1);
  assert.equal(templates[0].entity_type, 'scene');
  assert.equal(templates[0].template, 'Scenes/<Scene>/<OutputName><TemplateExtension>');

  const placeholders = getMappingPlaceholders(stairwayMapping);
  assert.equal(placeholders[0].key, '<Scene>');

  const preview = getDirectoryTemplatePreviewValues(templates[0], stairwayMapping);
  assert.equal(preview.Scene, 'scene01');
  assert.equal(preview.OutputName, 'scene01-animation');

  assert.equal(getDefaultTaskOutput(templates[0], 'Rigging', stairwayMapping), '<Scene>-rigging');
  assert.deepEqual(
    buildEntityTypeOptions([], [], stairwayMapping).map(o => o.selectionValue),
    ['all', 'asset', 'scene']
  );
});
