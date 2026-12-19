import { useProjectStore } from '@/stores/projects';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useNotificationStore } from '@/stores/notifications';
import { useI18n } from 'vue-i18n';

export function useStudioCreation() {
  const projects = useProjectStore();
  const modals = useDesktopModalStore();
  const notifications = useNotificationStore();
  const { t } = useI18n();

  return () => {
    const inactive = projects.studios.find(studio => studio.active === false && studio.hosting_mode === 'cloud');
    if (inactive) {
      notifications.addNotification(t('dashboard.finishStudioSetup'), t('dashboard.finishStudioSetupMessage', { name: inactive.name }), 'error', false);
      return;
    }
    modals.setModalVisibility('configClusttaCloudStudioModal', true);
  };
}
