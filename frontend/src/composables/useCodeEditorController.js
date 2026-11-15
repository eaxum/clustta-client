import { shallowRef } from 'vue';

const controller = shallowRef(null);

export const useCodeEditorController = () => {
  const registerController = (nextController) => {
    controller.value = nextController;
  };

  const unregisterController = (currentController) => {
    if (controller.value === currentController) controller.value = null;
  };

  const runCommand = (command) => controller.value?.runCommand(command);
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
    openFind,
    runCommand,
    runFind,
    runReplace,
    unregisterController,
  };
};
