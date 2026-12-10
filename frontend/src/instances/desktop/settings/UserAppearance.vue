<template>
  <div class="settings-component-root user-settings-page">
    <div class="settings-component-container">
      <SettingsCard :title="$t('settings.appearance')" :items="appearanceItems">
        <template #action="{ item }">
          <DropDownBox
            v-if="item.id === 'icon-scheme'"
            :items="iconSchemeOptions"
            :onSelect="selectIconType"
            :selectedItem="iconStore.selectedIconType"
            :placeHolder="'None'"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'language'"
            :items="availableLanguages"
            :onSelect="selectLanguage"
            :selectedItem="currentLanguageName"
            :placeHolder="'None'"
            :fixedWidth="true"
          />
        </template>

        <template #item-footer="{ item }">
          <div v-if="item.id === 'theme'" class="appearance-footer">
            <div
              class="theme-grid"
              role="radiogroup"
              :aria-label="$t('settings.theme')"
            >
              <ThemePreviewCard
                v-for="themeId in themeStore.availableThemes"
                :key="themeId"
                :themeId="themeId"
                :label="$t(`settings.themes.${themeId}`)"
                :selected="themeStore.theme === themeId"
                @select="selectTheme"
              />
            </div>
          </div>

          <div v-else-if="item.id === 'text-size'" class="appearance-footer">
            <div
              class="option-card-grid option-card-grid-three"
              role="radiogroup"
              :aria-label="$t('settings.textSize')"
            >
              <button
                v-for="option in textSizeOptions"
                :key="option.size"
                type="button"
                class="option-card"
                :class="{ 'option-card-selected': settingsStore.interfaceTextSize === option.size }"
                role="radio"
                :aria-checked="settingsStore.interfaceTextSize === option.size"
                v-tooltip="`${option.size} px`"
                @click="selectTextSize(option.size)"
              >
                <span
                  class="option-card-sample"
                  :style="{ fontSize: `${option.previewPx}px` }"
                >Aa</span>
                <span class="option-card-label">{{ $t(`settings.textSizes.${option.labelKey}`) }}</span>
              </button>
            </div>
          </div>

          <div v-else-if="item.id === 'interface-font'" class="appearance-footer">
            <div
              class="option-card-grid option-card-grid-four"
              role="radiogroup"
              :aria-label="$t('settings.interfaceFont')"
            >
              <button
                v-for="font in INTERFACE_FONTS"
                :key="font.id"
                type="button"
                class="option-card"
                :class="{ 'option-card-selected': settingsStore.interfaceFont === font.id }"
                role="radio"
                :aria-checked="settingsStore.interfaceFont === font.id"
                @click="selectInterfaceFont(font.id)"
              >
                <span
                  class="option-card-sample option-card-sample-font"
                  :style="{ fontFamily: font.fontFamily }"
                >Aa</span>
                <span class="option-card-label">{{ font.name }}</span>
              </button>
            </div>
          </div>

          <div v-else-if="item.id === 'corner-style'" class="appearance-footer">
            <div
              class="option-card-grid option-card-grid-two"
              role="radiogroup"
              :aria-label="$t('settings.cornerStyle')"
            >
              <button
                v-for="style in CORNER_STYLE_OPTIONS"
                :key="style.id"
                type="button"
                class="option-card"
                :class="{ 'option-card-selected': themeStore.cornerStyle === style.id }"
                role="radio"
                :aria-checked="themeStore.cornerStyle === style.id"
                @click="selectCornerStyle(style.id)"
              >
                <span
                  class="corner-glyph"
                  :style="{ borderRadius: style.previewRadius }"
                  aria-hidden="true"
                ></span>
                <span class="option-card-label">{{ $t(`settings.cornerStyles.${style.id}`) }}</span>
              </button>
            </div>
          </div>
        </template>
      </SettingsCard>

      <SettingsCard :title="$t('settings.codeEditor')" :items="codeEditorItems">
        <template #action="{ item }">
          <DropDownBox
            v-if="item.id === 'code-editor-tab-size'"
            :items="tabSizeOptions"
            :onSelect="selectTabSize"
            :selectedItem="String(codeEditorPreferences.tabSize)"
            :prioritizeSelected="false"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'code-editor-font-size'"
            :items="codeEditorFontSizeOptions"
            :onSelect="selectCodeEditorFontSize"
            :selectedItem="String(codeEditorPreferences.fontSize)"
            :placeHolder="`${codeEditorPreferences.fontSize} px`"
            :prioritizeSelected="false"
            :fixedWidth="true"
          />
          <ToggleSwitch
            v-else-if="item.id === 'code-editor-spaces'"
            :switchValueProp="codeEditorPreferences.insertSpaces"
            @click="toggleInsertSpaces"
          />
          <ToggleSwitch
            v-else-if="item.id === 'code-editor-word-wrap'"
            :switchValueProp="codeEditorPreferences.wordWrap === 'on'"
            @click="toggleWordWrap"
          />
        </template>
      </SettingsCard>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import { useLocale } from '@/composables/useLocale';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import ThemePreviewCard from '@/instances/desktop/settings/components/ThemePreviewCard.vue';
import { SettingsService } from '@/services';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useSettingsStore } from '@/stores/settings';
import { useThemeStore } from '@/stores/theme';

const MINIMUM_INTERFACE_TEXT_SIZE = 13;
const MEDIUM_INTERFACE_TEXT_SIZE = 14;
const MAXIMUM_INTERFACE_TEXT_SIZE = 15;
const PREVIEW_TEXT_SIZE_SMALL = 16;
const PREVIEW_TEXT_SIZE_DEFAULT = 20;
const PREVIEW_TEXT_SIZE_LARGE = 24;

const TEXT_SIZE_OPTIONS = [
  { size: MINIMUM_INTERFACE_TEXT_SIZE, labelKey: 'small', previewPx: PREVIEW_TEXT_SIZE_SMALL },
  { size: MEDIUM_INTERFACE_TEXT_SIZE, labelKey: 'default', previewPx: PREVIEW_TEXT_SIZE_DEFAULT },
  { size: MAXIMUM_INTERFACE_TEXT_SIZE, labelKey: 'large', previewPx: PREVIEW_TEXT_SIZE_LARGE },
];

const CODE_EDITOR_TAB_SIZES = [2, 4, 8];
const CODE_EDITOR_FONT_SIZES = [12, 13, 14, 16, 18, 20];
const INTERFACE_FONTS = [
  { id: 'sora', name: 'Sora', fontFamily: "'Sora', sans-serif" },
  { id: 'inter', name: 'Inter', fontFamily: "'Inter', sans-serif" },
  { id: 'jetbrains-mono', name: 'JetBrains Mono', fontFamily: "'JetBrains Mono', monospace" },
  { id: 'sour-gummy', name: 'Sour Gummy', fontFamily: "'Sour Gummy', sans-serif" },
];

const CORNER_STYLE_OPTIONS = [
  { id: 'rounded', previewRadius: '10px' },
  { id: 'square', previewRadius: '0px' },
];

const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const settingsStore = useSettingsStore();
const themeStore = useThemeStore();
const { t, currentLanguage, languageNames, setLocale, getLocaleCode } = useLocale();

const availableLanguages = computed(() => Object.values(languageNames));
const currentLanguageName = computed(() => currentLanguage.value);
const codeEditorPreferences = computed(() => settingsStore.codeEditorPreferences);
const textSizeOptions = TEXT_SIZE_OPTIONS;

const iconSchemeOptions = computed(() => iconStore.iconTypes.map((iconType) => ({
  id: iconType,
  name: t(`settings.iconSchemes.${iconType}`),
  selectionValue: iconType,
})));

const tabSizeOptions = CODE_EDITOR_TAB_SIZES.map((size) => ({
  id: String(size),
  name: String(size),
  selectionValue: String(size),
}));

const codeEditorFontSizeOptions = CODE_EDITOR_FONT_SIZES.map((size) => ({
  id: String(size),
  name: `${size} px`,
  selectionValue: String(size),
}));

const themeIcon = computed(() => (
  themeStore.resolvedMode === 'dark' ? getAppIcon('moon') : getAppIcon('sun')
));

const appearanceItems = computed(() => [
  {
    id: 'theme',
    icon: themeIcon.value,
    label: t('settings.theme'),
    description: t('settings.themeDescription'),
  },
  {
    id: 'text-size',
    icon: getAppIcon('text-size'),
    label: t('settings.textSize'),
    description: t('settings.textSizeDescription'),
  },
  {
    id: 'interface-font',
    icon: getAppIcon('alphabets'),
    label: t('settings.interfaceFont'),
    description: t('settings.interfaceFontDescription'),
  },
  {
    id: 'corner-style',
    icon: getAppIcon('shapes'),
    label: t('settings.cornerStyle'),
    description: t('settings.cornerStyleDescription'),
  },
  {
    id: 'icon-scheme',
    icon: getAppIcon('palette'),
    label: t('settings.iconScheme'),
    description: t('settings.iconSchemeDescription'),
  },
  {
    id: 'language',
    icon: getAppIcon('translation'),
    label: t('settings.language'),
    description: t('settings.languageDescription'),
  },
]);

const codeEditorItems = computed(() => [
  {
    id: 'code-editor-tab-size',
    icon: getAppIcon('columns'),
    label: t('settings.codeEditorTabSize'),
    description: t('settings.codeEditorTabSizeDescription'),
  },
  {
    id: 'code-editor-spaces',
    icon: getAppIcon('code-bracket'),
    label: t('settings.codeEditorInsertSpaces'),
    description: t('settings.codeEditorInsertSpacesDescription'),
  },
  {
    id: 'code-editor-word-wrap',
    icon: getAppIcon('workflow-arrow'),
    label: t('settings.codeEditorWordWrap'),
    description: t('settings.codeEditorWordWrapDescription'),
  },
  {
    id: 'code-editor-font-size',
    icon: getAppIcon('text-size'),
    label: t('settings.codeEditorFontSize'),
    description: t('settings.codeEditorFontSizeDescription'),
  },
]);

const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

const selectIconType = async (iconType) => {
  await SettingsService.SetIconScheme(iconType);
  iconStore.selectedIconType = iconType;
};

const selectLanguage = async (languageName) => {
  const success = await setLocale(getLocaleCode(languageName));
  if (success) {
    notificationStore.addNotification(t('notifications.languageUpdated'), t('notifications.languageChanged', { language: languageName }), 'success');
    return;
  }
  notificationStore.addNotification(t('common.error'), t('notifications.errorOccurred'), 'error');
};

const selectTheme = (themeId) => themeStore.setTheme(themeId);
const selectCornerStyle = (style) => themeStore.setCornerStyle(style);

const selectInterfaceFont = async (font) => {
  try {
    await settingsStore.setInterfaceFont(font);
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdate'), 'error');
  }
};

const selectTextSize = async (size) => {
  try {
    await settingsStore.setInterfaceTextSize(size);
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdate'), 'error');
  }
};

const selectTabSize = (size) => settingsStore.setCodeEditorPreferences({ tabSize: Number(size) });
const selectCodeEditorFontSize = (size) => settingsStore.setCodeEditorPreferences({ fontSize: Number(size) });
const toggleInsertSpaces = () => settingsStore.setCodeEditorPreferences({
  insertSpaces: !codeEditorPreferences.value.insertSpaces,
});
const toggleWordWrap = () => settingsStore.setCodeEditorPreferences({
  wordWrap: codeEditorPreferences.value.wordWrap === 'on' ? 'off' : 'on',
});

onMounted(() => settingsStore.initializeCodeEditorPreferences());
</script>

<style scoped>
.appearance-footer {
  padding: 0.25rem 1rem 1rem;
}

.theme-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 188px));
  gap: 0.85rem 0.75rem;
}

.option-card-grid {
  display: grid;
  gap: 0.65rem;
}

.option-card-grid-two {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.option-card-grid-three {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.option-card-grid-four {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.option-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 0.4rem;
  min-height: 76px;
  padding: 0.65rem 0.75rem;
  border-radius: var(--normal-radius);
  border: 1.5px solid var(--border);
  background-color: var(--surface-2);
  color: var(--text);
  font-family: inherit;
  cursor: pointer;
  transition: border-color var(--motion-duration-fast) ease,
    background-color var(--motion-duration-fast) ease;
}

.option-card:hover {
  border-color: var(--border-strong);
  background-color: var(--surface-3);
}

.option-card:focus-visible {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

.option-card-selected,
.option-card-selected:hover {
  border-color: var(--accent);
  background-color: var(--selected-soft);
}

.option-card-sample {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 28px;
  font-weight: 600;
  line-height: 1;
  color: var(--text);
}

.option-card-sample-font {
  font-size: 22px;
}

.option-card-label {
  font-size: var(--font-size-compact);
  font-weight: 400;
  color: var(--text-muted);
  line-height: 1.25;
}

.option-card-selected .option-card-label {
  color: var(--text);
  font-weight: 600;
}

.corner-glyph {
  display: block;
  width: 26px;
  height: 26px;
  border: 2px solid var(--text);
  background-color: var(--surface-1);
  box-sizing: border-box;
}

.option-card-selected .corner-glyph {
  border-color: var(--accent);
}

@media (max-width: 680px) {
  .option-card-grid-four {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 480px) {
  .theme-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
