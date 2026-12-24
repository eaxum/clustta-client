import { defineStore } from 'pinia';
import { SettingsService } from '@/services';
import { applyCornerStyle, applyTheme } from '@/theme/apply';
import {
  CORNER_STYLES,
  THEME_IDS,
  migrateLegacyTheme,
  resolveMode,
  resolveTheme,
} from '@/theme/palette';

const CORNER_STYLE_STORAGE_KEY = 'clustta.cornerStyle';

export const useThemeStore = defineStore('theme', {
  state: () => ({
    theme: 'system',
    cornerStyle: 'rounded',
    initialized: false,
  }),

  getters: {
    availableThemes: () => THEME_IDS,
    availableCornerStyles: () => CORNER_STYLES,
    resolvedTheme: (state) => resolveTheme(state.theme),
    resolvedMode: (state) => resolveMode(state.theme),

    // Backward-compatible getters kept for existing callers.
    mode: (state) => state.theme,
    isDarkMode: (state) => resolveMode(state.theme) === 'dark',
    currentTheme: (state) => state.theme,
    selectedTheme: (state) => state.theme,
    themes: () => THEME_IDS,
  },

  actions: {
    apply() {
      applyTheme(this.theme);
      applyCornerStyle(this.cornerStyle);
    },

    async setTheme(themeId) {
      if (!THEME_IDS.includes(themeId)) return;
      this.theme = themeId;
      applyTheme(themeId);
      try {
        await SettingsService.SetTheme(themeId);
      } catch (e) {
        console.error(e);
      }
    },

    async setMode(mode) {
      await this.setTheme(mode);
    },

    async setCornerStyle(style) {
      if (!CORNER_STYLES.includes(style)) return;
      this.cornerStyle = style;
      applyCornerStyle(style);
      if (typeof SettingsService.SetCornerStyle === 'function') {
        try {
          await SettingsService.SetCornerStyle(style);
          return;
        } catch (e) {
          console.error(e);
        }
      }
      try {
        localStorage.setItem(CORNER_STYLE_STORAGE_KEY, style);
      } catch (e) {
        console.error(e);
      }
    },

    applyStartupPreferences(prefs) {
      const storedTheme = prefs?.theme || '';
      const storedTint = prefs?.theme_tint || '';
      if (storedTheme || storedTint) {
        this.theme = migrateLegacyTheme(storedTheme, storedTint);
      }
      const prefCorner = prefs?.corner_style;
      if (prefCorner && CORNER_STYLES.includes(prefCorner)) {
        this.cornerStyle = prefCorner;
      } else if (typeof SettingsService.GetCornerStyle !== 'function') {
        try {
          const storedCorner = localStorage.getItem(CORNER_STYLE_STORAGE_KEY);
          if (storedCorner && CORNER_STYLES.includes(storedCorner)) {
            this.cornerStyle = storedCorner;
          }
        } catch (e) {
          console.error(e);
        }
      }
      this.apply();
      this.initialized = true;
    },

    async initialize() {
      if (this.initialized) return;

      let storedTheme = '';
      let storedTint = '';
      try {
        storedTheme = await SettingsService.GetTheme();
      } catch (e) {
        console.error(e);
      }
      try {
        if (typeof SettingsService.GetThemeTint === 'function') {
          storedTint = await SettingsService.GetThemeTint();
        }
      } catch (e) {
        console.error(e);
      }

      if (storedTheme || storedTint) {
        this.theme = migrateLegacyTheme(storedTheme, storedTint);
      }

      let storedCorner = '';
      if (typeof SettingsService.GetCornerStyle === 'function') {
        try {
          storedCorner = await SettingsService.GetCornerStyle();
        } catch (e) {
          console.error(e);
        }
      } else {
        try {
          storedCorner = localStorage.getItem(CORNER_STYLE_STORAGE_KEY) || '';
        } catch (e) {
          console.error(e);
        }
      }
      if (storedCorner && CORNER_STYLES.includes(storedCorner)) {
        this.cornerStyle = storedCorner;
      }

      this.apply();
      this.initialized = true;
    },

    applyTheme() {
      this.apply();
    },

    async initializeTheme() {
      await this.initialize();
    },

    toggleTheme() {
      const next = this.resolvedMode === 'dark' ? 'light' : 'dark';
      this.setTheme(next);
    },
  },
});
