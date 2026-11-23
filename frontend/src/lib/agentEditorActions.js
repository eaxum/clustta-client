const claimedActionIds = new Set();
const maximumRememberedActions = 500;

export const claimAgentEditorAction = (actionId) => {
  if (!actionId || claimedActionIds.has(actionId)) return false;
  claimedActionIds.add(actionId);
  if (claimedActionIds.size > maximumRememberedActions) {
    const oldestActionId = claimedActionIds.values().next().value;
    claimedActionIds.delete(oldestActionId);
  }
  return true;
};
