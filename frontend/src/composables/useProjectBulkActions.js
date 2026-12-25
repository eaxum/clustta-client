import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useStudioStore } from '@/stores/studio';
import { useTrayStates } from '@/stores/TrayStates';

/**
 * Shared state and actions for multi-project selection toolbars and context menus.
 */
export const useProjectBulkActions = (options = {}) => {
  const { onAction = () => {} } = options;

  const { t } = useI18n();
  const modals = useDesktopModalStore();
  const projectStore = useProjectStore();
  const stage = useStageStore();
  const studioStore = useStudioStore();
  const trayStates = useTrayStates();

  const selectedCount = computed(() => projectStore.markedProjectIds.length);
  const hasMultiSelection = computed(() => projectStore.markedProjectIds.length > 1);

  const canBulkPin = computed(() =>
    projectStore.selectedProjects.some((project) => project.is_downloaded && !projectStore.pinnedProjects.includes(project.id))
  );

  const canBulkUnpin = computed(() =>
    projectStore.selectedProjects.some((project) => projectStore.pinnedProjects.includes(project.id))
  );

  const canBulkArchive = computed(() =>
    studioStore.canManageProject && projectStore.selectedProjects.some((project) => !project.is_closed)
  );

  const canBulkUnarchive = computed(() =>
    studioStore.canManageProject && projectStore.selectedProjects.some((project) => project.is_closed)
  );

  const canBulkRemove = computed(() =>
    projectStore.selectedProjects.length > 0 &&
    projectStore.selectedProjects.every((project) => project.has_remote && project.is_downloaded)
  );

  const clearProjectSelection = () => {
    onAction();
    projectStore.clearProjectSelection();
  };

  const bulkPin = async () => {
    onAction();
    stage.operationActive = true;
    try {
      await projectStore.bulkPinProjects();
    } finally {
      stage.operationActive = false;
    }
  };

  const bulkUnpin = async () => {
    onAction();
    stage.operationActive = true;
    try {
      await projectStore.bulkUnpinProjects();
    } finally {
      stage.operationActive = false;
    }
  };

  const bulkArchive = () => {
    onAction();
    const count = projectStore.selectedProjects.filter((project) => !project.is_closed).length;
    trayStates.popUpModalTitle = `${t('menus.archiveProjects')} (${count})`;
    trayStates.popUpModalMessage = t('confirmations.archiveProject');
    trayStates.popUpModalIcon = 'archive';
    trayStates.popUpModalFunction = async () => {
      stage.operationActive = true;
      try {
        await projectStore.bulkToggleClosedProjects(true);
        projectStore.clearProjectSelection();
      } finally {
        stage.operationActive = false;
        modals.setModalVisibility('popUpModal', false);
      }
    };
    modals.setModalVisibility('popUpModal', true);
  };

  const bulkUnarchive = async () => {
    onAction();
    stage.operationActive = true;
    try {
      await projectStore.bulkToggleClosedProjects(false);
      projectStore.clearProjectSelection();
    } finally {
      stage.operationActive = false;
    }
  };

  const bulkRemove = () => {
    onAction();
    const count = projectStore.selectedProjects.length;
    trayStates.dangerousActionTitle = `${t('menus.removeProjects')} (${count})`;
    trayStates.dangerousActionMessage = `${t('confirmations.deleteProjectLocal')} ${t('confirmations.deleteProjectTeamSuffix')}`;
    trayStates.dangerousActionIcon = 'minus-circle';
    trayStates.dangerousActionConfirmText = '';
    trayStates.dangerousActionShowInput = false;
    trayStates.dangerousActionShowToggle = true;
    trayStates.dangerousActionToggleLabel = t('modals.confirmDangerousAction.deleteWorkingFiles');
    trayStates.dangerousActionToggleOffHint = t('modals.confirmDangerousAction.deleteWorkingFilesOff');
    trayStates.dangerousActionToggleOnHint = t('modals.confirmDangerousAction.deleteWorkingFilesOn');
    trayStates.dangerousActionFunction = async ({ deleteWorkingFiles } = {}) => {
      stage.operationActive = true;
      try {
        await projectStore.bulkRemoveProjects({ deleteWorkingFiles });
        projectStore.clearProjectSelection();
      } finally {
        stage.operationActive = false;
      }
    };
    modals.setModalVisibility('confirmDangerousActionModal', true);
  };

  return {
    selectedCount,
    hasMultiSelection,
    canBulkPin,
    canBulkUnpin,
    canBulkArchive,
    canBulkUnarchive,
    canBulkRemove,
    clearProjectSelection,
    bulkPin,
    bulkUnpin,
    bulkArchive,
    bulkUnarchive,
    bulkRemove,
  };
};
