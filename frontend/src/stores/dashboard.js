import { defineStore } from 'pinia';
import { DashboardService, ProjectService, SettingsService } from '@/services';
import { useProjectStore } from './projects';
import { useUserStore } from './users';
import { usePlatformStore } from './platform';
import { useNotificationStore } from './notifications';

const DEFAULT_RECENT_FILES_LIMIT = 8;
const DEFAULT_ACTIVITY_LIMIT = 15;
const DEFAULT_NOTIFICATIONS_LIMIT = 20;
const RECENT_PROJECT_LIMIT = 10;
let recentProjectLoadSequence = 0;
let notificationLoadSequence = 0;

export const useDashboardStore = defineStore('dashboard', {
  state: () => ({
    previewStudio: null,
    recentFiles: [],
    recentProjects: [],
    starredItems: [],
    pinnedProjects: [],
    activityItems: [],
    notifications: [],
    notificationsAccountId: '',
    unreadCount: 0,
    unreadByAccountId: {},
    selectedYear: new Date().getUTCFullYear(),
    contributions: {
      year: new Date().getUTCFullYear(),
      total: 0,
      projects_count: 0,
      studios_count: 0,
      days: [],
    },
    loading: false,
    loaded: false,
  }),

  getters: {
    unreadCountForAccount: (state) => (accountId) => {
      if (!accountId) return 0;
      if (state.notificationsAccountId === accountId) return state.unreadCount || 0;
      return state.unreadByAccountId[accountId] || 0;
    },
  },

  actions: {
    openStudioPreview(studio) {
      this.previewStudio = studio || null;
    },

    closeStudioPreview() {
      this.previewStudio = null;
    },

    async loadRecentProjects() {
      const userStore = useUserStore();
      const userId = userStore.user?.id;
      const projectStore = useProjectStore();
      const sequence = ++recentProjectLoadSequence;
      const isCurrent = () => userStore.user?.id === userId && sequence === recentProjectLoadSequence;
      if (!userId) {
        this.recentProjects = [];
        return;
      }
      try {
        const entries = await SettingsService.GetRecentProjectEntries();
        if (!isCurrent()) return;
        const platform = usePlatformStore();
        const visibleStudios = (platform.isWeb ? projectStore.webAccessibleStudios : projectStore.studios) || [];
        const matchesStudio = (entry, studio) => entry.studio_id && studio.id
          ? entry.studio_id === studio.id : entry.studio_name === studio.name;
        const recent = (entries || []).filter(entry => visibleStudios.some(studio => matchesStudio(entry, studio)));
        this.recentProjects = recent;
        if (recent.length >= RECENT_PROJECT_LIMIT) return;

        const legacyEntries = await Promise.all(visibleStudios.map(async studio => {
          try {
            const ids = await SettingsService.GetRecentProjects(studio.name);
            if (!ids?.length) return [];
            const missing = ids.filter(id => !recent.some(entry => matchesStudio(entry, studio) && entry.id === id));
            if (!missing.length) return [];
            let projects = projectStore.selectedStudio?.name === studio.name ? projectStore.projects : [];
            if (typeof ProjectService.GetCachedStudioProjects === 'function' && missing.some(id => !projects.some(project => project.id === id))) {
              try {
                const cached = await ProjectService.GetCachedStudioProjects(studio.id || '', studio.name);
                if (cached?.available) projects = [...projects, ...(cached.projects || [])];
              } catch (error) {
                console.warn(`Unable to resolve cached projects for ${studio.name}:`, error);
              }
            }
            if (!isCurrent()) return [];
            if (platform.isWeb && missing.some(id => !projects.some(project => project.id === id))) {
              const url = await projectStore.resolveStudioUrl(studio);
              projects = await ProjectService.GetStudioProjects(url, studio.name, studio.hosting_mode || '', studio.id || '');
            }
            return missing.flatMap(id => {
              const project = projects.find(item => item.id === id || item.uri === id);
              return project ? [{
                id: project.id, name: project.name, icon: project.icon, uri: project.uri,
                studio_name: studio.name, studio_id: studio.id || '', has_remote: project.has_remote,
              }] : [];
            });
          } catch (error) {
            console.warn(`Unable to load recent projects for ${studio.name}:`, error);
            return [];
          }
        }));
        if (!isCurrent()) return;
        this.recentProjects = [...recent, ...legacyEntries.flat()].slice(0, RECENT_PROJECT_LIMIT);
      } catch (error) {
        console.warn('Unable to load recent projects:', error);
        if (isCurrent()) this.recentProjects = [];
      }
    },

    async clearRecentProjects() {
      await SettingsService.ClearRecentProject();
      recentProjectLoadSequence++;
      this.recentProjects = [];
      useProjectStore().recentProjects = [];
    },

    async removeRecentProject(entry) {
      const userId = useUserStore().user?.id;
      try {
        const ids = await SettingsService.RemoveRecentProject({ ...entry, opened_at: entry.opened_at || '' });
        if (useUserStore().user?.id !== userId) return;
        recentProjectLoadSequence++;
        const matchesStudio = item => entry.studio_id && item.studio_id
          ? entry.studio_id === item.studio_id : entry.studio_name === item.studio_name;
        this.recentProjects = this.recentProjects.filter(item => !(matchesStudio(item) && item.id === entry.id));
        const projectStore = useProjectStore();
        const studio = projectStore.selectedStudio;
        if (studio && matchesStudio({ studio_id: studio.id, studio_name: studio.name })) {
          projectStore.recentProjects = ids || [];
        }
        await this.loadRecentProjects();
      } catch (error) {
        console.warn('Unable to remove recent project:', error);
        throw error;
      }
    },

    async loadRecentFiles() {
      try {
        const items = await SettingsService.GetRecentFiles(DEFAULT_RECENT_FILES_LIMIT);
        this.recentFiles = Array.isArray(items) ? items : [];
      } catch (error) {
        console.warn('Unable to load recent files:', error);
        this.recentFiles = [];
      }
    },

    async recordRecentFile(entry) {
      try {
        const items = await SettingsService.RecordRecentFile(entry);
        if (Array.isArray(items)) {
          this.recentFiles = items.slice(0, DEFAULT_RECENT_FILES_LIMIT);
        }
      } catch (error) {
        console.warn('Unable to record recent file:', error);
      }
    },

    async removeRecentFile(localPath = '', id = '') {
      try {
        const items = await SettingsService.RemoveRecentFile(localPath, id);
        if (Array.isArray(items)) {
          this.recentFiles = items.slice(0, DEFAULT_RECENT_FILES_LIMIT);
        }
      } catch (error) {
        console.warn('Unable to remove recent file:', error);
      }
    },

    async clearRecentFiles() {
      try {
        await SettingsService.ClearRecentFiles();
      } finally {
        this.recentFiles = [];
      }
    },

    async loadPinnedProjects(studios = []) {
      try {
        const cached = await SettingsService.GetPinnedProjectEntries();
        if (Array.isArray(cached)) {
          this.pinnedProjects = cached;
        }
      } catch (error) {
        console.warn('Unable to load cached pinned projects:', error);
      }

      const studioList = Array.isArray(studios) ? studios : [];
      if (!studioList.length) return;

      try {
        const allPinnedMap = await SettingsService.GetAllPinnedProjects();
        const cachedSet = new Set(
          (this.pinnedProjects || []).map((entry) => `${entry.studio_name}:${entry.id}`),
        );
        const missingStudios = studioList.filter((studio) => {
          const ids = allPinnedMap?.[studio.name] || [];
          return ids.some((id) => !cachedSet.has(`${studio.name}:${id}`));
        });
        if (!missingStudios.length) return;

        const projectStore = useProjectStore();
        let nextEntries = [...(this.pinnedProjects || [])];
        for (const studio of missingStudios) {
          const pinnedIds = allPinnedMap?.[studio.name] || [];
          let studioProjects = [];
          if (
            projectStore.selectedStudio?.name === studio.name
            && Array.isArray(projectStore.projects)
            && projectStore.projects.length > 0
          ) {
            studioProjects = projectStore.projects;
          } else {
            try {
              const studioUrl = studio.name === 'Personal'
                ? studio.url
                : await projectStore.resolveStudioUrl(studio).catch(() => studio.url);
              studioProjects = await ProjectService.GetStudioProjects(
                studioUrl,
                studio.name,
                studio.hosting_mode || '',
                studio.id || '',
              );
            } catch (error) {
              console.warn(`Unable to backfill pinned projects for ${studio.name}:`, error);
              continue;
            }
          }

          for (const id of pinnedIds) {
            const match = (studioProjects || []).find((p) => p.id === id || p.uri === id);
            if (!match) continue;
            const entry = {
              id: match.id,
              name: match.name || 'Untitled',
              icon: match.icon || '',
              uri: match.uri || '',
              studio_name: studio.name,
              studio_id: studio.id || '',
              has_remote: Boolean(match.has_remote ?? (studio.name !== 'Personal')),
            };
            const updated = await SettingsService.UpsertPinnedProjectEntry(entry);
            if (Array.isArray(updated)) {
              nextEntries = updated;
            }
          }
        }
        this.pinnedProjects = nextEntries;
      } catch (error) {
        console.warn('Unable to sync pinned projects:', error);
      }
    },

    async syncStudioPinnedProjects(studio, projects = [], pinnedIds = []) {
      if (!studio?.name) return;
      try {
        const pinnedSet = new Set(Array.isArray(pinnedIds) ? pinnedIds : []);
        const projectList = Array.isArray(projects) ? projects : [];
        let latest = null;
        for (const project of projectList) {
          if (!pinnedSet.has(project.id) && !pinnedSet.has(project.uri)) continue;
          latest = await SettingsService.UpsertPinnedProjectEntry({
            id: project.id,
            name: project.name || 'Untitled',
            icon: project.icon || '',
            uri: project.uri || '',
            studio_name: studio.name,
            studio_id: studio.id || '',
            has_remote: Boolean(project.has_remote ?? (studio.name !== 'Personal')),
          });
        }
        if (Array.isArray(latest)) {
          this.pinnedProjects = latest;
        } else {
          const refreshed = await SettingsService.GetPinnedProjectEntries();
          if (Array.isArray(refreshed)) {
            this.pinnedProjects = refreshed;
          }
        }
      } catch (error) {
        console.warn('Unable to sync studio pinned projects:', error);
      }
    },

    async loadStarredItems() {
      try {
        const items = await SettingsService.GetStarredItems();
        this.starredItems = Array.isArray(items) ? items : [];
      } catch (error) {
        console.warn('Unable to load starred items:', error);
        this.starredItems = [];
      }
    },

    isStarred(id, projectId = '') {
      if (!id) return false;
      return this.starredItems.some(
        (item) => item.id === id && (!projectId || item.project_id === projectId),
      );
    },

    async toggleStar(entry) {
      if (!entry?.id) return false;
      if (this.isStarred(entry.id, entry.project_id)) {
        await this.removeStarredItem(entry.id, entry.project_id || '');
        return false;
      }
      const items = await SettingsService.AddStarredItem({
        ...entry,
        opened_at: entry.opened_at || new Date().toISOString(),
      });
      this.starredItems = Array.isArray(items) ? items : [];
      return true;
    },

    async removeStarredItem(id, projectId = '') {
      try {
        const items = await SettingsService.RemoveStarredItem(id, projectId);
        if (Array.isArray(items)) {
          this.starredItems = items;
        }
      } catch (error) {
        console.warn('Unable to remove starred item:', error);
      }
    },

    async fetchActivity(studioId = '') {
      const items = await DashboardService.GetActivity(DEFAULT_ACTIVITY_LIMIT, studioId);
      this.activityItems = Array.isArray(items) ? items : [];
    },

    async fetchContributions(year = this.selectedYear) {
      const result = await DashboardService.GetContributions(year);
      this.selectedYear = year;
      this.contributions = {
        year: result?.year || year,
        total: result?.total || 0,
        projects_count: result?.projects_count || 0,
        studios_count: result?.studios_count || 0,
        days: Array.isArray(result?.days) ? result.days : [],
      };
    },

    async fetchNotifications() {
      const user = useUserStore();
      const accountId = user.user?.id || '';
      if (!accountId) return;
      const sequence = ++notificationLoadSequence;
      const result = await DashboardService.GetNotifications(false, DEFAULT_NOTIFICATIONS_LIMIT);
      if (user.user?.id !== accountId || sequence !== notificationLoadSequence) return;
      const items = Array.isArray(result?.items) ? result.items : [];
      const previousIds = new Set(this.notifications.map(item => item.id));
      const hasNewUnread = this.notificationsAccountId === accountId
        && items.some(item => !item.read_at && !previousIds.has(item.id));
      this.notifications = items;
      this.notificationsAccountId = accountId;
      this.unreadCount = result?.unread_count || 0;
      this.unreadByAccountId[accountId] = this.unreadCount;
      if (hasNewUnread) useNotificationStore().playAlertSound();
    },

    async markNotificationRead(id) {
      if (!id) return;
      await DashboardService.MarkNotificationRead(id);
      const target = this.notifications.find((item) => item.id === id);
      if (target && !target.read_at) {
        target.read_at = new Date().toISOString();
        this.unreadCount = Math.max(0, this.unreadCount - 1);
        if (this.notificationsAccountId) {
          this.unreadByAccountId[this.notificationsAccountId] = this.unreadCount;
        }
      }
    },

    async markAllNotificationsRead() {
      await DashboardService.MarkAllNotificationsRead();
      const now = new Date().toISOString();
      this.notifications = this.notifications.map((item) => ({
        ...item,
        read_at: item.read_at || now,
      }));
      this.unreadCount = 0;
      if (this.notificationsAccountId) {
        this.unreadByAccountId[this.notificationsAccountId] = 0;
      }
    },

    async refreshAll() {
      this.loading = true;
      try {
        const tasks = [
          this.loadRecentProjects(),
          this.loadRecentFiles(),
          this.loadStarredItems(),
          this.fetchActivity(),
          this.fetchContributions(this.selectedYear),
          this.fetchNotifications(),
        ];
        await Promise.allSettled(tasks);
        this.loaded = true;
      } finally {
        this.loading = false;
      }
    },
  },
});
