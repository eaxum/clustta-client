import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useUserStore } from '@/stores/users';
import { usePlatformStore } from '@/stores/platform';
import { useNotificationStore } from '@/stores/notifications';
import { SyncService } from '@/services';
import { openPowerSearchResult } from '@/lib/powerSearchNavigation';
import { t } from '@/i18n';

export async function openDashboardProject(entry) {
  const projects = useProjectStore();
  const stages = useStageStore();
  const users = useUserStore();
  const platform = usePlatformStore();
  const accountId = users.user?.id;
  const matchesStudio = studio => entry.studio_id && studio?.id
    ? studio.id === entry.studio_id : studio?.name === entry.studio_name;
  const studios = platform.isWeb ? projects.webAccessibleStudios : projects.studios;
  const studio = studios.find(matchesStudio);
  if (!studio) return;

  try {
    if (platform.isDesktop && entry.uri) {
      try {
        await openPowerSearchResult({ ...entry, project_id: entry.id, project_uri: entry.uri, item_type: 'project' });
        return;
      } catch (error) {
        console.warn('Unable to open cached recent project:', error);
      }
    }
    if (users.user?.id !== accountId) return;
    if (!matchesStudio(projects.selectedStudio) && !await projects.selectStudio(studio)) return;
    if (users.user?.id !== accountId || !matchesStudio(projects.selectedStudio)) return;
    const project = projects.projects.find(item => item.id === entry.id);
    if (project && (platform.isWeb || project.is_downloaded)) {
      if (platform.isWeb) {
        await SyncService.SyncData(project.name, projects.studioUrl, false, { syncToken: project.sync_token || '' });
      }
      await projects.gotoProject(project);
      return;
    }
    stages.setStageVisibility('projects', true);
  } catch (error) {
    useNotificationStore().errorNotification(t('common.error'), error);
  }
}
