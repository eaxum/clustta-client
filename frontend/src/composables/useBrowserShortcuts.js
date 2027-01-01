import { onBeforeUnmount, onMounted } from 'vue';
import { useI18n } from 'vue-i18n';
import emitter from '@/lib/mitt';
import {
  buildStarPayload,
  resolveBrowserShortcutAction,
  resolveSelectedBrowserItems,
  shouldIgnoreShortcutEvent,
} from '@/lib/browserShortcuts';
import { canActOnAsset, canActOnAssets } from '@/lib/permissions';
import { isValidWeblink } from '@/lib/pointer';
import { DashboardService } from '@/services';
import { useAssetStore } from '@/stores/assets';
import { useDashboardStore } from '@/stores/dashboard';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useDndStore } from '@/stores/dnd';
import { useMenu } from '@/stores/menu';
import { useNotificationStore } from '@/stores/notifications';
import { usePaneStore } from '@/stores/panes';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useUserStore } from '@/stores/users';

// Registers single-key browser shortcuts for panes, item actions, and menus.
export const useBrowserShortcuts = ({ isWideScreen, kanbanView }) => {
  const { t } = useI18n();
  const assetStore = useAssetStore();
  const dashboardStore = useDashboardStore();
  const dndStore = useDndStore();
  const menu = useMenu();
  const modals = useDesktopModalStore();
  const notificationStore = useNotificationStore();
  const panes = usePaneStore();
  const projectStore = useProjectStore();
  const stage = useStageStore();
  const userStore = useUserStore();

  let watchToggleInFlight = false;

  const isRemoteProject = () => {
    const studio = projectStore.selectedStudio;
    if (studio?.name && studio.name !== 'Personal') return true;
    return Boolean(projectStore.activeProject?.has_remote);
  };

  const openDetailsTab = (event, eventName) => {
    if (!isWideScreen.value) return;
    event.preventDefault();
    panes.showDetailsPane = true;
    if (eventName) emitter.emit(eventName);
  };

  const toggleStar = async (event, target) => {
    const payload = buildStarPayload(target, projectStore.activeProject, projectStore.selectedStudio);
    if (!payload) return;
    event.preventDefault();
    try {
      const starred = await dashboardStore.toggleStar(payload);
      const title = starred ? t('menus.star') : t('menus.unstar');
      notificationStore.addNotification(title, payload.name, 'success', false);
    } catch (error) {
      notificationStore.errorNotification(t('common.error'), error);
    }
  };

  const toggleWatch = async (event, asset) => {
    const projectId = projectStore.activeProject?.id || '';
    if (!asset?.id || !isRemoteProject() || !projectId || watchToggleInFlight) return;
    event.preventDefault();
    watchToggleInFlight = true;
    try {
      const sub = await DashboardService.GetAssetSubscription(projectId, asset.id);
      const assigned = asset.assignee_id && asset.assignee_id === userStore.user?.id;
      const isWatched = Boolean(sub?.subscribed || (assigned && !sub?.muted));
      const nextSubscribed = !isWatched;
      const muted = !nextSubscribed && Boolean(assigned);
      await DashboardService.SetAssetSubscription(projectId, asset.id, nextSubscribed, muted);
      emitter.emit('activity-subscription-changed', {
        project_id: projectId,
        asset_id: asset.id,
        subscribed: nextSubscribed,
      });
      const title = nextSubscribed ? t('menus.watch') : t('menus.unwatch');
      notificationStore.addNotification(title, asset.name || '', 'success', false);
    } catch (error) {
      notificationStore.errorNotification(t('common.error'), error);
    } finally {
      watchToggleInFlight = false;
    }
  };

  const openAssignMenu = (event, items) => {
    const canManage = canActOnAssets('assign_asset', items) || canActOnAssets('unassign_asset', items);
    if (!canManage) return;
    // Prevent the keystroke from leaking into AssignMenu's auto-focused search input.
    event.preventDefault();
    if (items.length === 1) assetStore.selectAsset(items[0]);
    menu.showMenuAtElement(dndStore.itemRefs[items[0].id], 'assignMenu', {
      anchor: true,
      position: 'bottom',
    });
  };

  const handleKeyDown = (event) => {
    const shouldIgnore = shouldIgnoreShortcutEvent(event, {
      activeStage: stage.activeStage,
      operationActive: stage.operationActive,
      assetsLoaded: assetStore.assetsLoaded,
      hasActiveModal: Boolean(modals.activeModal),
      hasActiveMenu: Boolean(menu.activeMenu || menu.contextMenuVisible),
      kanbanView: Boolean(kanbanView.value),
      activeElement: document.activeElement,
    });
    if (shouldIgnore) return;

    const action = resolveBrowserShortcutAction(event.key);
    if (!action) return;

    const selection = resolveSelectedBrowserItems(stage);
    const { items, singleAsset, singleCollection, assetsOnly } = selection;

    if (action === 'viewDetails') {
      openDetailsTab(event, items.length <= 1 ? 'view-details' : '');
      return;
    }
    if (action === 'viewDependencies') {
      if (!singleAsset || !projectStore.activeProject?.has_remote) return;
      openDetailsTab(event, 'view-dependencies');
      return;
    }
    if (action === 'viewCheckpoints') {
      if (!singleAsset || singleAsset.is_link) return;
      openDetailsTab(event, 'view-checkpoints');
      return;
    }
    if (action === 'openDependencyGraph') {
      if (!singleAsset || !projectStore.activeProject?.has_remote) return;
      if (singleAsset.is_link && isValidWeblink(singleAsset.pointer)) return;
      if (!canActOnAsset('manage_dependencies', singleAsset)) return;
      event.preventDefault();
      assetStore.selectAsset(singleAsset);
      modals.setModalVisibility('dependencyGraphModal', true);
      return;
    }
    if (action === 'toggleStar') {
      const target = singleAsset || singleCollection;
      if (!target) return;
      void toggleStar(event, target);
      return;
    }
    if (action === 'toggleWatch') {
      if (!singleAsset) return;
      void toggleWatch(event, singleAsset);
      return;
    }
    if (action === 'openAssignMenu') {
      if (!assetsOnly) return;
      openAssignMenu(event, items);
    }
  };

  onMounted(() => {
    window.addEventListener('keydown', handleKeyDown);
  });

  onBeforeUnmount(() => {
    window.removeEventListener('keydown', handleKeyDown);
  });
};
