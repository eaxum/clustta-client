import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';
import { resetStoreInitialization } from '@/router';

import { useAccountStore } from '@/stores/accounts';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useNotificationStore } from '@/stores/notifications';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useSettingsStore } from '@/stores/settings';
import { useStageStore } from '@/stores/stages';
import { useThemeStore } from '@/stores/theme';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';

export const useAccountActions = (options = {}) => {
  const { onClose = () => {} } = options;

  const { t } = useI18n();
  const accountStore = useAccountStore();
  const modals = useDesktopModalStore();
  const notificationStore = useNotificationStore();
  const platformStore = usePlatformStore();
  const projectStore = useProjectStore();
  const router = useRouter();
  const settingsStore = useSettingsStore();
  const stage = useStageStore();
  const themeStore = useThemeStore();
  const trayStates = useTrayStates();
  const userStore = useUserStore();

  const additionalAccounts = computed(() => accountStore.additionalAccounts);
  const currentAccount = computed(() => accountStore.currentAccount?.user || userStore.user);
  const isOfflineMode = computed(() => accountStore.isOfflineMode);

  const profileColor = (uuid) => {
    if (!uuid) return 'var(--surface-3)';
    const parts = uuid.split('-');
    return '#' + (parts[0] || '000000').substring(0, 6);
  };

  const isStudioAccount = (account, isCurrent = false) => {
    return (isCurrent && accountStore.isStudioAuth) || account?.auth_mode === 'studio';
  };

  const getAccountSubtitle = (account, isCurrent = false) => {
    if (isStudioAccount(account, isCurrent)) {
      const studioName = isCurrent
        ? (projectStore.selectedStudio?.name || projectStore.studios[0]?.name || accountStore.currentAccount?.studio_name)
        : account?.studio_name;
      return studioName || '';
    }
    return account?.email || '';
  };

  const ensureAccountsLoaded = () => {
    if (!accountStore.isLoaded) {
      accountStore.initialize();
    }
  };

  const addAccount = () => {
    try {
      accountStore.isAdditionalAccount = true;
      modals.setModalVisibility('loginModal', true);
      onClose();
    } catch (error) {
      notificationStore.errorNotification(t('notifications.addAccountFailed'), error);
    }
  };

  const openAccountSettings = () => {
    try {
      settingsStore.pendingTab = 'profile';
      settingsStore.activeModalName = 'profile';
      settingsStore.setModalVisibility('profile', true);
      stage.setStageVisibility('settings', true);
      onClose();
    } catch (error) {
      notificationStore.errorNotification(t('notifications.settingsFailed'), error);
    }
  };

  const removeAccountFromList = async (accountId) => {
    try {
      await accountStore.removeAccount(accountId);
      notificationStore.addNotification(t('notifications.accountRemoved'), t('notifications.accountRemovedDesc'), 'success');
    } catch (error) {
      console.error('Remove account error:', error);
      notificationStore.errorNotification(t('notifications.removeFailed'), error.message || t('notifications.unableToRemoveAccount'));
    }
  };

  const signInFromOffline = async () => {
    try {
      const offlineUserId = 'offline-user';
      await accountStore.removeAccount(offlineUserId);

      userStore.$reset();
      projectStore.$reset();
      trayStates.$reset();
      resetStoreInitialization();

      onClose();
      router.push('/auth/login');
    } catch (error) {
      console.error('Sign in from offline error:', error);
      onClose();
      router.push('/auth/login');
    }
  };

  const signOutCurrentAccount = async () => {
    try {
      const currentUserId = userStore.user?.id;
      onClose();

      if (!currentUserId) {
        throw new Error('No active user to sign out');
      }

      await accountStore.removeAccount(currentUserId);

      userStore.$reset();
      projectStore.$reset();
      trayStates.$reset();

      const accountCount = await accountStore.getAccountCount();

      if (accountCount > 0) {
        const activeAccount = accountStore.activeAccount;
        if (activeAccount && activeAccount.user) {
          await accountStore.switchToAccount(activeAccount.user.id);
        }
      } else {
        userStore.user = null;
        userStore.isUserAuthenticated = false;
        notificationStore.addNotification(t('notifications.signedOut'), t('notifications.allAccountsSignedOut'), 'info');
        resetStoreInitialization();
        router.push(platformStore.isWeb ? '/auth/login' : '/auth/welcome');
      }

      onClose();
    } catch (error) {
      console.error('Sign out error:', error);
      notificationStore.errorNotification(t('notifications.signOutFailed'), error.message || t('notifications.unableToSignOut'));
    }
  };

  const switchToAccount = async (accountId) => {
    try {
      stage.operationActive = true;

      await accountStore.switchToAccount(accountId, {
        userStore,
        projectStore,
        trayStates,
        themeStore,
        notificationStore,
        stageStore: stage
      });

      onClose();
    } catch (error) {
      console.error('Switch account error:', error);
    } finally {
      stage.operationActive = false;
    }
  };

  return {
    additionalAccounts,
    currentAccount,
    isOfflineMode,
    profileColor,
    isStudioAccount,
    getAccountSubtitle,
    ensureAccountsLoaded,
    addAccount,
    openAccountSettings,
    removeAccountFromList,
    signInFromOffline,
    signOutCurrentAccount,
    switchToAccount
  };
};
