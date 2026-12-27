<template>
  <div class="settings-component-root user-settings-page">
    <div class="settings-component-container">
      <SettingsCard
        v-for="group in appearanceGroups"
        :key="group.id"
        :title="group.title"
        :items="group.items"
        @item-click="handleAppearanceItemClick"
      >
        <template #action="{ item }">
          <div v-if="item.id === 'theme'" class="theme-toggle-indicator">
            <span class="theme-current-name">{{ $t(`settings.themes.${themeStore.theme}`) }}</span>
            <img
              class="small-icons theme-chevron"
              :class="{ 'theme-chevron-expanded': themeExpanded }"
              :src="getAppIcon('chevron-down')"
              alt=""
              aria-hidden="true"
            >
          </div>
          <DropDownBox
            v-else-if="item.id === 'text-size'"
            :items="textSizeOptions"
            :onSelect="selectTextSize"
            :selectedItem="String(settingsStore.interfaceTextSize)"
            :placeHolder="$t('settings.textSizes.small')"
            :prioritizeSelected="false"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'interface-font'"
            :items="INTERFACE_FONTS"
            :onSelect="selectInterfaceFont"
            :selectedItem="settingsStore.interfaceFont"
            :placeHolder="'Sora'"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'corner-style'"
            :items="cornerStyleOptions"
            :onSelect="selectCornerStyle"
            :selectedItem="themeStore.cornerStyle"
            :prioritizeSelected="false"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'icon-scheme'"
            :items="iconSchemeOptions"
            :onSelect="selectIconType"
            :selectedItem="iconStore.selectedIconType"
            :placeHolder="$t('common.none')"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'language'"
            :items="availableLanguages"
            :onSelect="selectLanguage"
            :selectedItem="currentLanguageName"
            :placeHolder="$t('common.none')"
            :fixedWidth="true"
          />
        </template>

        <template v-if="group.id === 'visual-style'" #item-footer="{ item }">
          <div
            v-if="item.id === 'theme'"
            class="theme-collapse"
            :class="{ 'theme-collapse-expanded': themeExpanded }"
            :inert="!themeExpanded"
          >
            <div class="theme-collapse-inner">
              <div class="appearance-footer">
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
            </div>
          </div>
        </template>
      </SettingsCard>

      <SettingsCard v-if="platformStore.isDesktop" :title="$t('settings.codeEditor')" :items="codeEditorItems">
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
import { computed, onMounted, ref } from 'vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import { useLocale } from '@/composables/useLocale';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import ThemePreviewCard from '@/instances/desktop/settings/components/ThemePreviewCard.vue';
import { SettingsService } from '@/services';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { usePlatformStore } from '@/stores/platform';
import { useSettingsStore } from '@/stores/settings';
import { useThemeStore } from '@/stores/theme';

const MINIMUM_INTERFACE_TEXT_SIZE = 13;
const MEDIUM_INTERFACE_TEXT_SIZE = 14;
const MAXIMUM_INTERFACE_TEXT_SIZE = 15;

const TEXT_SIZE_OPTIONS = [
  { size: MINIMUM_INTERFACE_TEXT_SIZE, labelKey: 'small' },
  { size: MEDIUM_INTERFACE_TEXT_SIZE, labelKey: 'default' },
  { size: MAXIMUM_INTERFACE_TEXT_SIZE, labelKey: 'large' },
];

const CODE_EDITOR_TAB_SIZES = [2, 4, 8];
const CODE_EDITOR_FONT_SIZES = [12, 13, 14, 16, 18, 20];
const INTERFACE_FONTS = [
  { id: 'sora', name: 'Sora', selectionValue: 'sora' },
  { id: 'inter', name: 'Inter', selectionValue: 'inter' },
  { id: 'jetbrains-mono', name: 'JetBrains Mono', selectionValue: 'jetbrains-mono' },
  { id: 'sour-gummy', name: 'Sour Gummy', selectionValue: 'sour-gummy' },
];

const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const platformStore = usePlatformStore();
const settingsStore = useSettingsStore();
const themeStore = useThemeStore();
const { t, currentLanguage, languageNames, setLocale, getLocaleCode } = useLocale();

const availableLanguages = computed(() => Object.values(languageNames));
const currentLanguageName = computed(() => currentLanguage.value);
const codeEditorPreferences = computed(() => settingsStore.codeEditorPreferences);
const themeExpanded = ref(false);

const textSizeOptions = computed(() => TEXT_SIZE_OPTIONS.map((option) => ({
  id: String(option.size),
  name: t(`settings.textSizes.${option.labelKey}`),
  selectionValue: String(option.size),
})));

const cornerStyleOptions = computed(() => themeStore.availableCornerStyles.map((style) => ({
  id: style,
  name: t(`settings.cornerStyles.${style}`),
  selectionValue: style,
})));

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

const appearanceGroups = computed(() => [
  {
    id: 'visual-style',
    title: t('settings.appearanceVisualStyle'),
    items: [
      {
        id: 'theme',
        icon: themeIcon.value,
        label: t('settings.theme'),
        description: t('settings.themeDescription'),
        clickable: true,
        expanded: themeExpanded.value,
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
    ],
  },
  {
    id: 'typography',
    title: t('settings.appearanceTypography'),
    items: [
      {
        id: 'interface-font',
        icon: getAppIcon('alphabets'),
        label: t('settings.interfaceFont'),
        description: t('settings.interfaceFontDescription'),
      },
      {
        id: 'text-size',
        icon: getAppIcon('text-size'),
        label: t('settings.textSize'),
        description: t('settings.textSizeDescription'),
      },
    ],
  },
  {
    id: 'language',
    title: t('settings.language'),
    items: [
      {
        id: 'language',
        icon: getAppIcon('translation'),
        label: t('settings.interfaceLanguage'),
        description: t('settings.languageDescription'),
      },
    ],
  },
]);

const codeEditorItems = computed(() => [
  {
    id: 'code-editor-font-size',
    icon: getAppIcon('text-size'),
    label: t('settings.codeEditorFontSize'),
    description: t('settings.codeEditorFontSizeDescription'),
  },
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
const handleAppearanceItemClick = (item) => {
  if (item.id === 'theme') {
    themeExpanded.value = !themeExpanded.value;
  }
};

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
.theme-toggle-indicator {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  color: var(--text-muted);
  font-size: var(--font-size-compact);
}

.theme-current-name {
  line-height: 1.2;
}

.theme-chevron {
  width: 14px;
  height: 14px;
  padding: 0;
  transition: transform var(--motion-duration-standard) ease;
}

.theme-chevron-expanded {
  transform: rotate(180deg);
}

.theme-collapse {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition: grid-template-rows var(--motion-duration-layout) var(--motion-easing-layout),
    opacity var(--motion-duration-standard) ease;
}

.theme-collapse-expanded {
  grid-template-rows: 1fr;
  opacity: 1;
}

.theme-collapse-inner {
  min-height: 0;
  overflow: hidden;
}

.appearance-footer {
  padding: 0.25rem 1rem 1rem;
}

.theme-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(112px, 132px));
  gap: 0.75rem 0.6rem;
}

@media (max-width: 480px) {
  .theme-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
