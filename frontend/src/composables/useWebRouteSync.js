import { onMounted, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { SyncService } from '@/services';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';

const PROJECT_STAGES = new Set(['browser', 'trash', 'projectSettings']);

function buildPathForState(stageName, studioId, projectId) {
  if (!stageName) return null;
  if (stageName === 'dashboard') return '/';
  if (stageName === 'account') return '/profile';
  if (stageName === 'discover') return '/discover';
  if (stageName === 'settings') return '/settings';
  if (!studioId) return null;

  const encodedStudio = encodeURIComponent(studioId);
  if (stageName === 'projects') return `/studio/${encodedStudio}/projects`;
  if (stageName === 'studioSettings') return `/studio/${encodedStudio}/settings`;
  if (!projectId) return `/studio/${encodedStudio}/projects`;

  const encodedProject = encodeURIComponent(projectId);
  if (stageName === 'browser') return `/studio/${encodedStudio}/project/${encodedProject}`;
  if (stageName === 'trash') return `/studio/${encodedStudio}/project/${encodedProject}/trash`;
  if (stageName === 'projectSettings') return `/studio/${encodedStudio}/project/${encodedProject}/settings`;
  return null;
}

export function useWebRouteSync() {
  const platformStore = usePlatformStore();
  if (!platformStore.isWeb) return;

  const route = useRoute();
  const router = useRouter();
  const projectStore = useProjectStore();
  const stage = useStageStore();

  let isHydrating = false;
  let initialized = false;

  const hydrateFromRoute = async () => {
    if (isHydrating) return;
    isHydrating = true;
    try {
      const { name, params } = route;
      if (name === 'home') {
        if (!projectStore.hasWebDashboardAccess) {
          stage.setStageVisibility('account', true);
          if (route.path !== '/profile') await router.replace('/profile');
          return;
        }
        stage.setStageVisibility('dashboard', true);
        return;
      }
      if (name === 'profile') {
        stage.setStageVisibility('account', true);
        return;
      }
      if (name === 'discover') {
        stage.setStageVisibility(projectStore.canAccessDiscover ? 'discover' : 'dashboard', true);
        return;
      }
      if (name === 'settings') {
        stage.setStageVisibility('settings', true);
        return;
      }

      const studioId = params.studioId ? decodeURIComponent(String(params.studioId)) : '';
      if (!studioId) return;

      if (!projectStore.studios.length) {
        await projectStore.loadStudios();
      }
      const studio = projectStore.webAccessibleStudios.find(
        (item) => item.id === studioId || item.name === studioId,
      );
      if (!studio) {
        stage.setStageVisibility('dashboard', true);
        return;
      }
      if (projectStore.selectedStudio?.id !== studio.id) {
        await projectStore.selectStudio(studio);
      }

      if (name === 'studio-projects') {
        stage.setStageVisibility('projects', true);
        return;
      }
      if (name === 'studio-settings') {
        stage.setStageVisibility('studioSettings', true);
        return;
      }

      const projectId = params.projectId ? decodeURIComponent(String(params.projectId)) : '';
      const project = projectStore.projects.find(
        (item) => item.id === projectId || item.name === projectId,
      );
      if (!project) {
        stage.setStageVisibility('projects', true);
        return;
      }

      if (projectStore.activeProject?.id !== project.id) {
        await SyncService.SyncData(project.name, projectStore.studioUrl, false, {
          syncToken: project.sync_token || '',
        });
        await projectStore.gotoProject(project);
      }

      if (name === 'project-trash') {
        stage.setStageVisibility('trash', true);
      } else if (name === 'project-settings') {
        stage.setStageVisibility('projectSettings', true);
      } else {
        stage.setStageVisibility('browser', true);
      }
    } catch (error) {
      console.error('Failed to hydrate web route:', error);
    } finally {
      isHydrating = false;
      initialized = true;
    }
  };

  watch(
    () => route.fullPath,
    () => {
      if (!initialized) return;
      const expected = buildPathForState(
        stage.activeStage,
        projectStore.selectedStudio?.id || '',
        PROJECT_STAGES.has(stage.activeStage) ? (projectStore.activeProject?.id || '') : '',
      );
      if (expected === route.path) return;
      void hydrateFromRoute();
    },
  );

  watch(
    [
      () => stage.activeStage,
      () => projectStore.selectedStudio?.id || '',
      () => projectStore.activeProject?.id || '',
    ],
    ([activeStage, studioId, projectId]) => {
      if (!initialized || isHydrating || !activeStage) return;
      const target = buildPathForState(activeStage, studioId, projectId);
      if (!target || target === route.path) return;
      router.push(target).catch(() => {});
    },
  );

  onMounted(() => {
    void hydrateFromRoute();
  });
}
