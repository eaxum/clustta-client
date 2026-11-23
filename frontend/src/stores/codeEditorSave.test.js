import assert from 'node:assert/strict';
import test from 'node:test';
import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';

const source = readFileSync(new URL('./codeEditor.js', import.meta.url), 'utf8');
const saveMethod = source.slice(source.indexOf('    async saveDocument('), source.indexOf('    async handleExternalChange('));

const harness = () => {
  const document = { path: 'check.py', content: 'agent edit', content_identity: 'before', revision: 1, dirty: true };
  const project = { activeProject: { uri: 'project' } };
  const calls = [];
  let finishWrite;
  const context = {
    useProjectStore: () => project,
    FSService: { WriteCodeFile: (...args) => {
      calls.push(['write', ...args]);
      return new Promise(resolve => { finishWrite = resolve; });
    } },
  };
  const editor = runInNewContext(`({ ${saveMethod} })`, context);
  Object.assign(editor, {
    activePath: document.path,
    documentForPath: () => document,
    applyDiskDocument: (target, saved) => Object.assign(target, saved, { revision: target.revision + 1, dirty: false }),
    refreshAssetState: async (_, projectPath) => calls.push(['refresh', projectPath]),
    finishDiskOperation: async (target, projectPath) => {
      target.diskOperationActive = false;
      calls.push(['finish', projectPath]);
    },
    reconcileExternalDocument: async () => calls.push(['reconcile']),
  });
  return { document, project, calls, editor, context, finish: () => finishWrite({ content: 'agent edit', content_identity: 'after' }) };
};

test('saves the buffer and refreshes tracked asset state for the captured project', async () => {
  const h = harness();
  const saving = h.editor.saveDocument();
  h.project.activeProject.uri = 'other';
  h.finish();
  await saving;
  assert.deepEqual(h.calls, [
    ['write', 'project', 'check.py', 'agent edit', 'before'],
    ['refresh', 'project'], ['finish', 'project'],
  ]);
  assert.equal(h.document.dirty, false);
  assert.equal(h.document.revision, 2);
});

test('typing during a save remains in the buffer and stays dirty', async () => {
  const h = harness();
  const saving = h.editor.saveDocument();
  h.document.content = 'new typing';
  h.document.revision++;
  h.finish();
  await saving;
  assert.equal(h.document.content, 'new typing');
  assert.equal(h.document.savedContent, 'agent edit');
  assert.equal(h.document.content_identity, 'after');
  assert.equal(h.document.dirty, true);
});

test('failed writes keep the buffer dirty and expose the error', async () => {
  const h = harness();
  h.context.FSService.WriteCodeFile = async () => { throw new Error('disk conflict'); };
  await assert.rejects(h.editor.saveDocument(), /disk conflict/);
  assert.equal(h.document.content, 'agent edit');
  assert.equal(h.document.dirty, true);
  assert.equal(h.document.diskOperationActive, false);
  assert.equal(h.document.saveError, 'disk conflict');
});
