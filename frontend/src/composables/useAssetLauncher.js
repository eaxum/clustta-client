import { Browser } from '@wailsio/runtime';
import { useI18n } from 'vue-i18n';
import emitter from '@/lib/mitt';
import { isValidWeblink } from '@/lib/pointer';
import { AssetService, CheckpointService, FSService } from '@/services';
import { useBrowserTreeStore } from '@/stores/browserTree';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useDashboardStore } from '@/stores/dashboard';
import { useSettingsStore } from '@/stores/settings';

export const useAssetLauncher = () => {
  const browserTreeStore = useBrowserTreeStore();
  const modals = useDesktopModalStore();
  const notificationStore = useNotificationStore();
  const projectStore = useProjectStore();
  const trayStates = useTrayStates();
  const userStore = useUserStore();
  const codeEditor = useCodeEditorStore();
  const dashboardStore = useDashboardStore();
  const settingsStore = useSettingsStore();
  const { t } = useI18n();

  const activeLaunchContext = () => ({
    project: projectStore.activeProject,
    studio: projectStore.selectedStudio,
    remoteURL: projectStore.activeProject ? projectStore.getActiveProjectUrl : '',
    accountID: userStore.user?.id,
  });

  const assertLaunchContext = (context) => {
    if (userStore.user?.id !== context.accountID
      || (!context.detached && projectStore.activeProject?.uri !== context.project.uri)) {
      throw new Error('Launch cancelled because the project or account changed.');
    }
  };

  const preLaunchTrustKey = (trust, context) => {
    return `clustta-prelaunch-trust:${context.project.id}:${trust.hook_id}`;
  };

  const launchProjectAsset = async (asset, filePath, context) => {
    try {
      assertLaunchContext(context);
      const trust = await FSService.PreparePreLaunch(
        context.project.uri,
        context.remoteURL,
        asset.id
      );
      assertLaunchContext(context);
      if (trust?.required && localStorage.getItem(preLaunchTrustKey(trust, context)) !== trust.digest) {
        confirmPreLaunchTrust(asset, filePath, trust, context);
        return;
      }
      await FSService.LaunchProjectAsset(context.project.uri, asset.id);
      if (userStore.user?.id === context.accountID) {
        await recordAssetLaunch(asset, filePath, context);
      }
    } catch (error) {
      notificationStore.errorNotification(t('notifications.errorLaunchingAsset'), error);
    }
  };

  const confirmPreLaunchTrust = (asset, filePath, trust, context) => {
    trayStates.dangerousActionTitle = t('blocks.trustLaunchHookTitle', { name: trust.hook_name });
    trayStates.dangerousActionMessage = t('blocks.trustLaunchHookMessage', {
      scripts: trust.scripts.join(', '),
    });
    trayStates.dangerousActionIcon = 'alert';
    trayStates.dangerousActionConfirmLabel = t('blocks.trustAndLaunch');
    trayStates.dangerousActionConfirmText = '';
    trayStates.dangerousActionShowInput = false;
    trayStates.dangerousActionShowToggle = false;
    trayStates.dangerousActionFunction = async () => {
      assertLaunchContext(context);
      localStorage.setItem(preLaunchTrustKey(trust, context), trust.digest);
      await launchProjectAsset(asset, filePath, context);
    };
    modals.setModalVisibility('confirmDangerousActionModal', true);
  };

  const renameAssetPath = async (asset, context = activeLaunchContext()) => {
    assertLaunchContext(context);
    await AssetService.ApplyPathUpdate(context.project.uri, asset.id);
    assertLaunchContext(context);
    asset.local_path = '';
    asset.file_status = await AssetService.GetAssetState(context.project.uri, asset.id);
    if (projectStore.activeProject?.uri === context.project.uri) {
      browserTreeStore.patchItemsById(asset.id, {
        file_status: asset.file_status,
        local_path: '',
      });
      emitter.emit('refresh-browser');
    }
  };

  const recordAssetLaunch = async (asset, localPath, context) => {
    try {
      const { project, studio } = context;
      await dashboardStore.recordRecentFile({
        id: asset.id || localPath,
        item_type: 'file',
        studio_id: studio?.id || (studio?.name === 'Personal' ? 'personal' : ''),
        studio_name: studio?.name || 'Personal',
        project_id: project?.id || '',
        project_name: project?.name || '',
        name: asset.name ? `${asset.name}${asset.extension || ''}` : (localPath.split(/[\\/]/).pop() || 'Untitled'),
        local_path: localPath || asset.pointer || asset.file_path || '',
        remote_uri: project?.uri || '',
        opened_at: new Date().toISOString(),
      });
    } catch (error) {
      console.warn('Failed to track recent file launch:', error);
    }
  };

  const launchAssetFile = async (asset, context) => {
    assertLaunchContext(context);
    const filePath = asset.pointer || asset.file_path;
    if (await FSService.Exists(filePath)) {
      if (asset.type === 'untracked_asset') {
        await FSService.LaunchFile(filePath);
        await recordAssetLaunch(asset, filePath, context);
        return;
      }
      await launchProjectAsset(asset, filePath, context);
      return;
    }

    if (asset.type === 'untracked_asset') return;

    try {
      assertLaunchContext(context);
      const response = context.detached
        ? await CheckpointService.RevertUnmodified(context.project.uri, context.remoteURL, [asset.id])
        : await CheckpointService.Revert(context.project.uri, context.remoteURL, [asset.id]);
      if (!response?.restored_asset_ids?.includes(asset.id) && !(context.detached && await FSService.Exists(filePath))) {
        if (context.detached) throw new Error(t('notifications.fileNotOnDiskDesc'));
        return;
      }
      assertLaunchContext(context);
      if (projectStore.activeProject?.uri === context.project.uri) {
        browserTreeStore.markAssetsAvailable(response?.restored_asset_ids || []);
      }
      await launchProjectAsset(asset, filePath, context);
    } catch (error) {
      notificationStore.errorNotification(t('notifications.errorFetchingAsset'), error);
    }
  };

  const confirmRenameBeforeLaunch = (asset, context) => {
    trayStates.dangerousActionTitle = t('blocks.renameRequiredTitle');
    trayStates.dangerousActionMessage = t('blocks.renameRequiredMessage', {
      oldName: asset.local_path?.split(/[\\/]/).pop(),
      newName: `${asset.name}${asset.extension}`,
    });
    trayStates.dangerousActionIcon = 'alert';
    trayStates.dangerousActionConfirmLabel = t('common.proceed');
    trayStates.dangerousActionConfirmText = '';
    trayStates.dangerousActionShowInput = false;
    trayStates.dangerousActionShowToggle = false;
    trayStates.dangerousActionFunction = async () => {
      await renameAssetPath(asset, context);
      await launchAssetFile(asset, context);
    };
    modals.setModalVisibility('confirmDangerousActionModal', true);
  };

  const launchAsset = async (asset, context = activeLaunchContext()) => {
    if (!asset || !context.project) return;
    if (!context.detached && !userStore.canDo('pull_chunk')) return;
    assertLaunchContext(context);
    if (asset.is_link && isValidWeblink(asset.pointer)) {
      Browser.OpenURL(asset.pointer);
      return;
    }
    if (asset.local_path) {
      confirmRenameBeforeLaunch(asset, context);
      return;
    }
    const filePath = asset.pointer || asset.file_path;
    if (!context.detached && settingsStore.openTextFilesInClustta && await FSService.Exists(filePath)) {
      const classification = await FSService.ClassifyCodeFile(context.project.uri, filePath);
      if (classification.text) {
        await codeEditor.openDocument(filePath, asset, false);
        return;
      }
    }
    await launchAssetFile(asset, context);
  };

  const launchAssetForProject = (asset, context) => launchAsset(asset, { ...context, detached: true });

  return { launchAsset, launchAssetForProject, renameAssetPath };
};
