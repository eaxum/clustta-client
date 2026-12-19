import { createI18n } from 'vue-i18n';
import en from './locales/en.json';

const localeLoaders = {
  de: () => import('./locales/de.json'),
  es: () => import('./locales/es.json'),
  fr: () => import('./locales/fr.json'),
  hi: () => import('./locales/hi.json'),
  it: () => import('./locales/it.json'),
  ja: () => import('./locales/ja.json'),
  ko: () => import('./locales/ko.json'),
  'pt-BR': () => import('./locales/pt-BR.json'),
  ru: () => import('./locales/ru.json'),
  zh: () => import('./locales/zh.json'),
};

const loadedLocales = new Set(['en']);

// Supported languages configuration
export const SUPPORTED_LANGUAGES = {
  de: 'Deutsch',
  en: 'English',
  es: 'Español',
  fr: 'Français',
  hi: 'हिन्दी',
  it: 'Italiano',
  ja: '日本語',
  ko: '한국어',
  'pt-BR': 'Português (Brasil)',
  ru: 'Русский',
  zh: '中文'
};

// Get valid locale codes
export const VALID_LOCALES = Object.keys(SUPPORTED_LANGUAGES);

// Get the user's language preference from settings
// This will be loaded from the backend settings service
let defaultLocale = 'en';

// Try to get language from localStorage for initial load
// The actual value will be loaded from backend settings after app initialization
try {
  const savedLocale = localStorage.getItem('clustta_language');
  // Validate the saved locale is supported
  if (savedLocale && VALID_LOCALES.includes(savedLocale)) {
    defaultLocale = savedLocale;
  }
} catch (e) {
  console.warn('Failed to load language preference from localStorage:', e);
}

const i18n = createI18n({
  legacy: false, // Use Composition API mode
  locale: 'en',
  fallbackLocale: 'en',
  messages: {
    en
  },
  // Global injection for $t, $tc, etc.
  globalInjection: true
});

export async function ensureLocaleLoaded(locale) {
  if (!VALID_LOCALES.includes(locale)) return false;
  if (loadedLocales.has(locale)) return true;
  const loader = localeLoaders[locale];
  if (!loader) return false;
  try {
    const mod = await loader();
    i18n.global.setLocaleMessage(locale, mod.default || mod);
    loadedLocales.add(locale);
    return true;
  } catch (e) {
    console.warn(`Failed to load locale '${locale}':`, e);
    return false;
  }
}

if (defaultLocale !== 'en') {
  ensureLocaleLoaded(defaultLocale).then((loaded) => {
    if (loaded) i18n.global.locale.value = defaultLocale;
  });
}

export default i18n;

// Helper function to change locale dynamically
// Returns true if successful, false if locale is invalid
export async function setLocale(locale) {
  if (VALID_LOCALES.includes(locale)) {
    const loaded = await ensureLocaleLoaded(locale);
    if (!loaded) return false;
    i18n.global.locale.value = locale;
    // Save to localStorage for persistence across sessions
    try {
      localStorage.setItem('clustta_language', locale);
    } catch (e) {
      console.warn('Failed to save language preference to localStorage:', e);
    }
    return true;
  } else {
    console.warn(`Locale '${locale}' is not supported. Available locales:`, VALID_LOCALES);
    return false;
  }
}

// Helper function to get current locale
export function getLocale() {
  return i18n.global.locale.value;
}

// Helper function to get available locales
export function getAvailableLocales() {
  return VALID_LOCALES;
}

// Translate function for non-component code (stores, libs, utils).
// Usage: import { t } from '@/i18n'; t('common.delete');
export function t(key, params) {
  return i18n.global.t(key, params);
}
