import assert from 'node:assert/strict';
import test from 'node:test';
import { appendScriptChanges, matchesScriptRevision } from './agentScriptChanges.js';

test('groups changed files within a turn and retains the first original content', () => {
  const messages = [{ type: 'user' }];
  appendScriptChanges(messages, [{ path: 'one.py', original: 'a', modified: 'b', revision: 1 }]);
  messages.push({ type: 'tool-group' });
  appendScriptChanges(messages, [{ path: 'two.py', original: '', modified: 'new' }]);
  appendScriptChanges(messages, [{ path: 'one.py', original: 'b', modified: 'c', revision: 2 }]);
  assert.equal(messages[1].files.length, 2);
  assert.equal(messages[1].files[0].original, 'a');
  assert.equal(messages[1].files[0].modified, 'c');
  assert.equal(messages[1].files[0].revision, 2);
  messages.push({ type: 'user' });
  appendScriptChanges(messages, [{ path: 'three.py' }]);
  assert.equal(messages.filter(message => message.type === 'file-changes').length, 2);
});

test('rejects stale revisions, closed/reopened sessions, disk changes, and later typing', () => {
  const document = { sessionId: 'session', revision: 2, content: 'new', content_identity: 'disk' };
  const change = { sessionId: 'session', revision: 2, modified: 'new', contentIdentity: 'disk' };
  assert.equal(matchesScriptRevision(document, change), true);
  assert.equal(matchesScriptRevision(null, change), false);
  assert.equal(matchesScriptRevision({ ...document, sessionId: 'reopened' }, change), false);
  assert.equal(matchesScriptRevision({ ...document, revision: 3 }, change), false);
  assert.equal(matchesScriptRevision({ ...document, content: 'typed' }, change), false);
  assert.equal(matchesScriptRevision({ ...document, content_identity: 'external' }, change), false);
});
