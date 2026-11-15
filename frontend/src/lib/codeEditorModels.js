import { normalizeCodePath } from '@/lib/codeEditorPaths';

const models = new Map();

export const getCodeEditorModel = (path) => models.get(normalizeCodePath(path)) || null;

export const setCodeEditorModel = (path, model) => {
  const key = normalizeCodePath(path);
  const previousModel = models.get(key);
  if (previousModel && previousModel !== model) previousModel.dispose();
  models.set(key, model);
  return model;
};

export const disposeCodeEditorModel = (path) => {
  const key = normalizeCodePath(path);
  const model = models.get(key);
  if (!model) return;
  model.dispose();
  models.delete(key);
};

export const disposeAllCodeEditorModels = () => {
  for (const model of models.values()) model.dispose();
  models.clear();
};
