import { defineStore } from 'pinia';
import { StudioService } from '@/services';
import { generateAvatar, generateStudioAvatar } from '@/lib/avatar';
import { useProjectStore } from '@/stores/projects';

const inFlightRequests = new Map();

function buildCacheKey(studioId, logoMTime) {
  return `${studioId}:${logoMTime}`;
}

export const useStudioLogosStore = defineStore('studioLogos', {
  state: () => ({
    logosByKey: {},
  }),
  actions: {
    // Returns the resolved studio avatar URI, fetching custom logos lazily by (id, logo_mtime).
    resolveStudioAvatar(studio) {
      if (!studio) return '';
      if (studio.hosting_mode === 'shared_personal') {
        return generateAvatar(studio.owner_id || studio.id);
      }

      const fallback = generateStudioAvatar(studio.id || studio.name) || '';
      const hasLogo = Boolean(studio.has_logo);
      const logoMTime = Number(studio.logo_mtime || 0);
      if (!hasLogo || logoMTime <= 0 || !studio.id) {
        return fallback;
      }

      const key = buildCacheKey(studio.id, logoMTime);
      const cached = this.logosByKey[key];
      if (cached !== undefined) {
        return cached || fallback;
      }

      this.fetchStudioLogo(studio);
      return fallback;
    },

    async fetchStudioLogo(studio, resolvedUrl = '') {
      const studioId = studio?.id;
      const logoMTime = Number(studio?.logo_mtime || 0);
      if (!studioId || logoMTime <= 0) return '';

      const key = buildCacheKey(studioId, logoMTime);
      if (inFlightRequests.has(key)) {
        return inFlightRequests.get(key);
      }

      const request = (async () => {
        let effectiveUrl = resolvedUrl || studio.url || '';
        if (studio.hosting_mode !== 'cloud' && !effectiveUrl) {
          effectiveUrl = await useProjectStore().resolveStudioUrl(studio) || '';
        }
        const dataUri = await StudioService.GetStudioLogo(
          studioId,
          effectiveUrl,
          studio.hosting_mode || '',
          logoMTime,
        );
        if (dataUri) {
          this.logosByKey[key] = dataUri;
        }
        return dataUri || '';
      })()
        .catch(() => '')
        .finally(() => {
          inFlightRequests.delete(key);
        });

      inFlightRequests.set(key, request);
      return request;
    },

    evictStudio(studioId) {
      if (!studioId) return;
      const prefix = `${studioId}:`;
      for (const key of Object.keys(this.logosByKey)) {
        if (key.startsWith(prefix)) {
          delete this.logosByKey[key];
        }
      }
    },

    async applyLogoMeta(studioId, meta, resolvedUrl = '') {
      if (!studioId || !meta) return;
      const hasLogo = Boolean(meta.has_logo);
      const logoMTime = Number(meta.logo_mtime || 0);

      this.evictStudio(studioId);

      const projectStore = useProjectStore();
      let updatedStudio = null;

      if (Array.isArray(projectStore.studios)) {
        projectStore.studios = projectStore.studios.map((studio) => {
          if (studio.id !== studioId) return studio;
          updatedStudio = { ...studio, has_logo: hasLogo, logo_mtime: logoMTime };
          return updatedStudio;
        });
      }

      if (projectStore.selectedStudio?.id === studioId) {
        updatedStudio = {
          ...projectStore.selectedStudio,
          has_logo: hasLogo,
          logo_mtime: logoMTime,
        };
        projectStore.selectedStudio = updatedStudio;
      }

      if (hasLogo && logoMTime > 0 && updatedStudio) {
        await this.fetchStudioLogo(updatedStudio, resolvedUrl);
      }
    },
  },
});
