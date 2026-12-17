import { defineStore } from 'pinia';
import { DashboardService, ProjectService, SettingsService } from '@/services';
import { useProjectStore } from './projects';

const DEFAULT_RECENT_FILES_LIMIT = 8;
const DEFAULT_ACTIVITY_LIMIT = 15;
const DEFAULT_NOTIFICATIONS_LIMIT = 20;

export const useDashboardStore = defineStore('dashboard', {
  state: () => ({
    recentFiles: [],
    favoriteItems: [],
    pinnedProjects: [],
    activityItems: [],
    notifications: [],
    unreadCount: 0,
    selectedYear: new Date().getUTCFullYear(),
    streakDays: [],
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

  actions: {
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

    async loadFavoriteItems() {
      try {
        const items = await SettingsService.GetFavoriteItems();
        this.favoriteItems = Array.isArray(items) ? items : [];
      } catch (error) {
        console.warn('Unable to load favorite items:', error);
        this.favoriteItems = [];
      }
    },

    isFavorite(id, projectId = '') {
      if (!id) return false;
      return this.favoriteItems.some(
        (item) => item.id === id && (!projectId || item.project_id === projectId),
      );
    },

    async toggleFavorite(entry) {
      if (!entry?.id) return false;
      if (this.isFavorite(entry.id, entry.project_id)) {
        await this.removeFavorite(entry.id, entry.project_id || '');
        return false;
      }
      const items = await SettingsService.AddFavoriteItem({
        ...entry,
        opened_at: entry.opened_at || new Date().toISOString(),
      });
      this.favoriteItems = Array.isArray(items) ? items : [];
      return true;
    },

    async removeFavorite(id, projectId = '') {
      try {
        const items = await SettingsService.RemoveFavoriteItem(id, projectId);
        if (Array.isArray(items)) {
          this.favoriteItems = items;
        }
      } catch (error) {
        console.warn('Unable to remove favorite item:', error);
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
      if (year === new Date().getUTCFullYear()) {
        this.streakDays = this.contributions.days;
      }
    },

    async fetchStreakDays() {
      const result = await DashboardService.GetContributions(new Date().getUTCFullYear());
      this.streakDays = Array.isArray(result?.days) ? result.days : [];
    },

    async fetchNotifications() {
      const result = await DashboardService.GetNotifications(false, DEFAULT_NOTIFICATIONS_LIMIT);
      this.notifications = Array.isArray(result?.items) ? result.items : [];
      this.unreadCount = result?.unread_count || 0;
    },

    async markNotificationRead(id) {
      if (!id) return;
      await DashboardService.MarkNotificationRead(id);
      const target = this.notifications.find((item) => item.id === id);
      if (target && !target.read_at) {
        target.read_at = new Date().toISOString();
        this.unreadCount = Math.max(0, this.unreadCount - 1);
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
    },

    async refreshAll() {
      this.loading = true;
      try {
        const currentYear = new Date().getUTCFullYear();
        const tasks = [
          this.loadRecentFiles(),
          this.loadFavoriteItems(),
          this.fetchActivity(),
          this.fetchContributions(this.selectedYear),
          this.fetchNotifications(),
        ];
        if (this.selectedYear !== currentYear) {
          tasks.push(this.fetchStreakDays());
        }
        await Promise.allSettled(tasks);
        this.loaded = true;
      } finally {
        this.loading = false;
      }
    },
  },
});
