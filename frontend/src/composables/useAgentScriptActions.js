import { nextTick } from 'vue';
import { AgentService, FSService } from '@/services';
import { useCodeEditorController } from '@/composables/useCodeEditorController';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useProjectStore } from '@/stores/projects';
import { usePaneStore } from '@/stores/panes';
import { useStageStore } from '@/stores/stages';
import { codePathsMatch } from '@/lib/codeEditorPaths';
import { claimAgentEditorAction } from '@/lib/agentEditorActions';
import { matchesScriptRevision } from '@/lib/agentScriptChanges';

export const useAgentScriptActions = () => {
  const editor = useCodeEditorStore();
  const project = useProjectStore();
  const panes = usePaneStore();
  const stage = useStageStore();
  const controller = useCodeEditorController();

  const relativePath = (path) => {
    const root = project.activeProject?.working_directory?.replace(/\\/g, '/').replace(/\/$/, '');
    const normalized = path.replace(/\\/g, '/');
    return root && normalized.toLowerCase().startsWith(`${root.toLowerCase()}/`)
      ? normalized.slice(root.length + 1) : normalized.split('/').pop();
  };

  const assertProject = (projectPath) => {
    if (projectPath !== project.activeProject?.uri) throw new Error('The active project changed. Please try again.');
  };

  const showEditor = async () => {
    stage.setStageVisibility('codeEditor', true);
    panes.showDetailsPane = true;
    panes.setPaneVisibility('console', true);
    await nextTick();
  };

  const readCurrent = async (projectPath, path, identity) => {
    const disk = await FSService.ReadCodeFile(projectPath, path);
    assertProject(projectPath);
    if (!disk.classification.editable) throw new Error('The script is read-only.');
    if (disk.content_identity !== identity) throw new Error('The script changed on disk. Review it before trying again.');
    return disk;
  };

  const applyEdit = async (action) => {
    const args = action.args;
    const activeEdit = action.tool === 'apply_active_script_edit';
    await readCurrent(action.project_path, args.path, args.expected_identity);
    let document = editor.documentForPath(args.path);
    if (activeEdit) {
      if (!codePathsMatch(editor.activePath, args.path)) throw new Error('The active script changed.');
    } else {
      if (document?.dirty) throw new Error('The script already has unsaved changes.');
      await showEditor();
      assertProject(action.project_path);
      document = await editor.openDocument(args.path, null, false);
    }
    assertProject(action.project_path);
    if (!document) throw new Error('The script is no longer open.');
    const revision = activeEdit ? args.expected_revision : document.revision;
    const session = activeEdit ? args.expected_session : document.sessionId;
    await showEditor();
    await controller.waitUntilReady();
    assertProject(action.project_path);
    if (!codePathsMatch(editor.activePath, args.path)) throw new Error('The active script changed.');
    if (document.content_identity !== args.expected_identity) throw new Error('The script changed. Please review it again.');
    const result = controller.applyAgentContent(args.content, revision, session, args.original_content);
    if (!result.success) throw new Error(result.error);
    const change = {
      path: document.path, name: document.name, relativePath: relativePath(document.path),
      original: args.original_content, modified: args.content,
      projectPath: action.project_path, sessionId: session, revision: document.revision,
      contentIdentity: document.content_identity,
    };
    try {
      await editor.saveDocument(document.path);
      change.contentIdentity = document.content_identity;
      // Later typing or reconciliation invalidates Undo even if the text happens to match.
      if (document.revision === change.revision + 1) change.revision = document.revision;
      return { ...result, revision: document.revision, saved: true, dirty: document.dirty, changes: [change] };
    } catch (error) {
      return {
        ...result, revision: document.revision, saved: false, dirty: document.dirty, changes: [change],
        warning: `The edit was applied to the editor but could not be saved to disk: ${error}`,
      };
    }
  };

  const handleEditorAction = async (event) => {
    const action = event?.data;
    if (!action?.id || !claimAgentEditorAction(action.id)) return;
    let result;
    try {
      assertProject(action.project_path);
      if (action.tool === 'create_project_script') {
        const { directory = '', name, content } = action.args;
        const created = await FSService.CreateCodeFile(action.project_path, directory, name, content);
        result = { success: true, path: created.path, saved: true, changes: [{
          path: created.path, name: created.name, relativePath: relativePath(created.path),
          original: '', modified: created.content,
          projectPath: action.project_path, created: true,
        }] };
        // Creation has already succeeded even if the user switches projects before it opens.
        if (project.activeProject?.uri === action.project_path) {
          await showEditor();
          assertProject(action.project_path);
          await editor.openDocument(created.path, null, false);
          await showEditor();
        }
      } else if (['apply_active_script_edit', 'update_project_script'].includes(action.tool)) {
        result = await applyEdit(action);
      } else {
        throw new Error(`Unsupported editor action: ${action.tool}`);
      }
    } catch (error) {
      if (result?.saved) result.warning = `File created, but could not open the editor: ${error}`;
      else result = { success: false, error: String(error) };
    }
    await AgentService.ResolveEditorAction(action.id, result.success, result.error || '', result);
  };

  const canUndo = (change) => {
    const document = editor.documentForPath(change.path);
    return !change.created && !change.undone && change.projectPath === project.activeProject?.uri
      && matchesScriptRevision(document, change);
  };

  const undo = async (change) => {
    if (!canUndo(change)) throw new Error('This script changed after the Agent edit. Use the editor history to review it.');
    await readCurrent(change.projectPath, change.path, change.contentIdentity);
    await showEditor();
    editor.activateDocument(change.path);
    await nextTick();
    await controller.waitUntilReady();
    if (!canUndo(change)) throw new Error('The script changed before Undo could be applied.');
    const result = controller.applyAgentContent(change.original, change.revision, change.sessionId, change.modified);
    if (!result.success) throw new Error(result.error);
    change.undone = true;
    try {
      await editor.saveDocument(change.path);
    } catch (error) {
      throw new Error(`Undo restored the editor buffer but could not save it to disk: ${error}`);
    }
  };

  return { handleEditorAction, canUndo, undo };
};
