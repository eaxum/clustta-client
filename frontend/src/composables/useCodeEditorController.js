import { shallowRef, watch } from 'vue';

const controller = shallowRef(null);
const EDITOR_READY_TIMEOUT_MS = 10000;

export const useCodeEditorController = () => {
  const registerController = (nextController) => {
    controller.value = nextController;
  };

  const unregisterController = (currentController) => {
    if (controller.value === currentController) controller.value = null;
  };

  const runCommand = (command) => controller.value?.runCommand(command);
  const waitUntilReady = () => {
    if (controller.value) return Promise.resolve();
    return new Promise((resolve, reject) => {
      const stop = watch(controller, (value) => {
        if (!value) return;
        clearTimeout(timer);
        stop();
        resolve();
      });
      const timer = setTimeout(() => {
        stop();
        reject(new Error('The Code Editor did not become ready. Please try again.'));
      }, EDITOR_READY_TIMEOUT_MS);
    });
  };
  const applyAgentContent = (content, expectedRevision, expectedSession, originalContent) => (
    controller.value?.applyAgentContent(content, expectedRevision, expectedSession, originalContent)
      || { success: false, error: 'The active Code Editor is not available.' }
  );
  const getSnapshot = () => controller.value?.getSnapshot() || null;
  const runFind = (action, query = '') => controller.value?.runFind(action, query);
  const openFind = () => {
    if (!controller.value) return false;
    controller.value.openFind();
    return true;
  };
  const runReplace = (action, query = '', replacement = '') => (
    controller.value?.runReplace(action, query, replacement)
  );

  return {
    registerController,
    waitUntilReady,
    applyAgentContent,
    getSnapshot,
    openFind,
    runCommand,
    runFind,
    runReplace,
    unregisterController,
  };
};
