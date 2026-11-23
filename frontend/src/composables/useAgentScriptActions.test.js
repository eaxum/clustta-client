import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { matchesScriptRevision } from '../lib/agentScriptChanges.js';

const source = readFileSync(new URL('./useAgentScriptActions.js', import.meta.url), 'utf8')
  .replace(/^import .*;\r?\n/gm, '').replace('export const useAgentScriptActions', 'const useAgentScriptActions');

const harness = () => {
  const document = {
    path: 'check.py', name: 'check.py', content: 'original', content_identity: 'disk',
    revision: 0, sessionId: 'session', dirty: false,
  };
  const project = { activeProject: { uri: 'project' } };
  const resolutions = [];
  const calls = [];
  const editor = {
    activePath: document.path,
    documentForPath: () => document,
    openDocument: async () => { calls.push('open'); return document; },
    activateDocument: path => { editor.activePath = path; },
    saveDocument: async () => {
      calls.push('save');
      document.content_identity = `disk-${document.revision}`;
      document.revision++;
      document.dirty = false;
    },
  };
  const controller = {
    waitUntilReady: async () => { calls.push('ready'); },
    applyAgentContent: (content, revision, session, original) => {
      calls.push('apply');
      if (revision !== document.revision || session !== document.sessionId || original !== document.content) {
        return { success: false, error: 'stale buffer' };
      }
      document.content = content;
      document.revision++;
      document.dirty = true;
      return { success: true };
    },
  };
  const fs = {
    ReadCodeFile: async () => ({ classification: { editable: true }, content_identity: document.content_identity }),
    CreateCodeFile: async () => ({ path: 'new.py', name: 'new.py', content: 'new' }),
  };
  const context = {
    useCodeEditorStore: () => editor,
    useProjectStore: () => project,
    usePaneStore: () => ({ setPaneVisibility() {} }),
    useStageStore: () => ({ setStageVisibility() {} }),
    useCodeEditorController: () => controller,
    AgentService: { ResolveEditorAction: async (...args) => resolutions.push(args) },
    FSService: fs,
    codePathsMatch: (left, right) => left === right,
    claimAgentEditorAction: () => true,
    matchesScriptRevision,
    nextTick: async () => {},
  };
  runInNewContext(`${source}\nthis.actions = useAgentScriptActions();`, context);
  const action = { data: {
    id: 'action', project_path: 'project', tool: 'apply_active_script_edit',
    args: {path: 'check.py', content: 'updated', original_content: 'original', expected_identity: 'disk', expected_revision: 0, expected_session: 'session'},
  } };
  return { ...context, document, project, editor, controller, fs, action, calls, resolutions };
};

test('applies to the authoritative buffer and saves before reporting success', async () => {
  const h = harness();
  await h.actions.handleEditorAction(h.action);
  assert.deepEqual(h.calls, ['ready', 'apply', 'save']);
  assert.equal(h.document.content, 'updated');
  assert.equal(h.resolutions[0][1], true);
  assert.equal(h.resolutions[0][3].changes[0].revision, 2);
  assert.equal(h.resolutions[0][3].revision, 2);
  assert.equal(h.resolutions[0][3].saved, true);
  assert.equal(h.document.dirty, false);
});

test('reports save failure without hiding the successful buffer edit', async () => {
  const h = harness();
  h.editor.saveDocument = async () => { throw new Error('disk conflict'); };
  await h.actions.handleEditorAction(h.action);
  const result = h.resolutions[0][3];
  assert.equal(result.success, true);
  assert.equal(result.saved, false);
  assert.equal(h.document.content, 'updated');
  assert.equal(h.document.dirty, true);
  assert.match(result.warning, /disk conflict/);
});

test('rejects an external disk edit before touching the buffer', async () => {
  const h = harness();
  h.fs.ReadCodeFile = async () => ({ classification: { editable: true }, content_identity: 'external' });
  await h.actions.handleEditorAction(h.action);
  assert.equal(h.calls.includes('apply'), false);
  assert.equal(h.resolutions[0][1], false);
});

test('rejects typing or a reopened session while waiting for the editor', async () => {
  for (const mutate of [document => { document.revision++; }, document => { document.sessionId = 'reopened'; }]) {
    const h = harness();
    h.controller.waitUntilReady = async () => mutate(h.document);
    await h.actions.handleEditorAction(h.action);
    assert.equal(h.document.content, 'original');
    assert.equal(h.resolutions[0][1], false);
  }
});

test('rejects a project switch during the disk read', async () => {
  const h = harness();
  h.fs.ReadCodeFile = async () => {
    h.project.activeProject.uri = 'other';
    return { classification: { editable: true }, content_identity: 'disk' };
  };
  await h.actions.handleEditorAction(h.action);
  assert.equal(h.calls.includes('apply'), false);
  assert.equal(h.resolutions[0][1], false);
});

test('preserves successful file creation if opening the editor fails', async () => {
  const h = harness();
  h.action.data.tool = 'create_project_script';
  h.editor.openDocument = async () => { throw new Error('editor unavailable'); };
  await h.actions.handleEditorAction(h.action);
  assert.equal(h.resolutions[0][1], true);
  assert.equal(h.resolutions[0][3].saved, true);
  assert.match(h.resolutions[0][3].warning, /editor unavailable/);
});

test('Undo restores only the unchanged applied revision', async () => {
  const h = harness();
  await h.actions.handleEditorAction(h.action);
  const change = h.resolutions[0][3].changes[0];
  assert.equal(h.actions.canUndo(change), true);
  await h.actions.undo(change);
  assert.equal(h.document.content, 'original');
  assert.equal(h.calls.filter(call => call === 'save').length, 2);
  assert.equal(h.document.dirty, false);
  assert.equal(change.undone, true);
  assert.equal(h.actions.canUndo(change), false);
});

test('Undo exposes a failed disk save and preserves the restored buffer', async () => {
  const h = harness();
  await h.actions.handleEditorAction(h.action);
  const change = h.resolutions[0][3].changes[0];
  h.editor.saveDocument = async () => { throw new Error('write denied'); };
  await assert.rejects(h.actions.undo(change), /restored the editor buffer.*write denied/);
  assert.equal(h.document.content, 'original');
  assert.equal(h.document.dirty, true);
  assert.equal(change.undone, true);
});
