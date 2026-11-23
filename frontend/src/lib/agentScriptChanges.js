export const matchesScriptRevision = (document, change) => Boolean(
  document && document.sessionId === change.sessionId && document.revision === change.revision
  && document.content === change.modified && document.content_identity === change.contentIdentity,
);

export const appendScriptChanges = (messages, files) => {
  const turnStart = messages.findLastIndex(message => message.type === 'user');
  const existing = messages.slice(turnStart + 1).find(message => message.type === 'file-changes');
  if (!existing) {
    messages.push({ type: 'file-changes', content: '', files });
    return;
  }
  for (const file of files) {
    const previous = existing.files.find(item => item.path === file.path && item.projectPath === file.projectPath);
    if (!previous) existing.files.push(file);
    else Object.assign(previous, file, { original: previous.original, created: previous.created || file.created });
  }
};
