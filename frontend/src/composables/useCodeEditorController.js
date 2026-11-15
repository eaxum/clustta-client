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

  return {
    registerController,
    runCommand,
    runFind,
    unregisterController,
  };
};
