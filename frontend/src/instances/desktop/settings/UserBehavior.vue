<template>
  <div class="settings-component-root user-settings-page">
    <div class="settings-component-container">
      <SettingsCard v-for="group in behaviorGroups" :key="group.id" :title="group.title" :items="group.items">
        <template #action="{ item }">
          <DropDownBox
            v-if="item.id === 'startup-view'"
            :items="startupViewOptions"
            :onSelect="selectStartupView"
            :selectedItem="currentStartupViewLabel"
            :useFilter="false"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'default-view'"
            :items="viewModeOptions"
            :onSelect="selectDefaultView"
            :selectedItem="currentViewLabel"
            :placeHolder="$t('common.none')"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'focus-timer-sound'"
            :items="notificationSoundOptions"
            :onSelect="dashboardWidgetStore.setNotificationSound"
            :selectedItem="dashboardWidgetStore.state.notificationSound"
            :ariaLabel="$t('settings.focusTimerSound')"
            :useFilter="false"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'alert-sound'"
            :items="notificationSoundOptions"
            :onSelect="notificationStore.setAlertSound"
            :selectedItem="notificationStore.alertSound"
            :ariaLabel="$t('settings.alertSound')"
            :useFilter="false"
            :fixedWidth="true"
          />
          <DropDownBox
            v-else-if="item.id === 'interface-motion'"
            :items="motionOptions"
            :onSelect="selectMotionPreference"
            :selectedItem="motionPreference"
            :placeHolder="$t('settings.motionSystem')"
            :fixedWidth="true"
          />
          <ToggleSwitch
            v-else-if="item.id === 'minimize-on-close'"
            :switchValueProp="minimizeOnClose"
            @click="toggleMinimizeOnClose"
          />
          <ToggleSwitch
            v-else-if="item.id === 'overwrite-dropped-files'"
            :switchValueProp="overwriteDroppedFiles"
            @click="toggleOverwriteDroppedFiles"
          />
          <ToggleSwitch
            v-else-if="item.id === 'open-text-files-in-clustta'"
            :switchValueProp="openTextFilesInClustta"
            @click="toggleOpenTextFilesInClustta"
          />
        </template>
      </SettingsCard>

      <SettingsCard :title="$t('settings.dataManagement')" :items="dataManagementItems">
        <template #action>
          <ActionButton :label="$t('common.clear')" :showIcon="false" :buttonFunction="clearRecents" />
        </template>
      </SettingsCard>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted } from 'vue';
import { useI18n } from 'vue-i18n';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import { useCommonStore } from '@/stores/common';
import { useDashboardStore } from '@/stores/dashboard';
import { useDashboardWidgetStore } from '@/stores/dashboardWidget';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { usePlatformStore } from '@/stores/platform';
import { useSettingsStore } from '@/stores/settings';
import { NOTIFICATION_SOUNDS } from '@/lib/notificationSounds';

const commonStore = useCommonStore();
const dashboardStore = useDashboardStore();
const dashboardWidgetStore = useDashboardWidgetStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const platformStore = usePlatformStore();
const settingsStore = useSettingsStore();
const { t } = useI18n();

const MOTION_SYSTEM = 'system';
const MOTION_ON = 'on';
const MOTION_OFF = 'off';

const minimizeOnClose = computed(() => settingsStore.minimizeOnClose);
const overwriteDroppedFiles = computed(() => settingsStore.overwriteDroppedFiles);
const openTextFilesInClustta = computed(() => settingsStore.openTextFilesInClustta);
const motionPreference = computed(() => settingsStore.motionPreference);
const currentViewLabel = computed(() => {
  if (commonStore.defaultViewMode === 'columns') return t('settings.columns');
  if (commonStore.defaultViewMode === 'grid') return t('settings.grid');
  if (commonStore.defaultViewMode === 'kanban') return t('settings.kanban');
  return t('settings.list');
});
const defaultViewIcon = computed(() => {
  if (commonStore.defaultViewMode === 'columns') return 'columns';
  if (commonStore.defaultViewMode === 'grid') return 'four-squares';
  if (commonStore.defaultViewMode === 'kanban') return 'kanban';
  return 'list';
});
const viewModeOptions = computed(() => [t('settings.list'), t('settings.grid'), t('settings.columns'), t('settings.kanban')]);
const startupViewOptions = computed(() => [
  t('settings.startupViewDashboard'),
  t('settings.startupViewRecentStudio'),
]);
const currentStartupViewLabel = computed(() => (
  settingsStore.startupView === 'recent_studio'
    ? t('settings.startupViewRecentStudio')
    : t('settings.startupViewDashboard')
));
const motionOptions = computed(() => [
  { id: MOTION_SYSTEM, name: t('settings.motionSystem'), selectionValue: MOTION_SYSTEM },
  { id: MOTION_ON, name: t('settings.motionOn'), selectionValue: MOTION_ON },
  { id: MOTION_OFF, name: t('settings.motionOff'), selectionValue: MOTION_OFF },
]);
const notificationSoundOptions = computed(() => NOTIFICATION_SOUNDS.map(sound => ({
  id: sound.id,
  name: t(sound.labelKey),
  selectionValue: sound.id,
})));
const behaviorGroups = computed(() => [
  {
    id: 'application',
    title: t('settings.behaviorApplication'),
    items: platformStore.isDesktop ? [
      {
        id: 'startup-view',
        icon: getAppIcon('home'),
        label: t('settings.startupView'),
        description: t('settings.startupViewDescription'),
      },
      {
        id: 'minimize-on-close',
        icon: getAppIcon('minimize'),
        label: t('settings.minimizeOnClose'),
        description: t('settings.minimizeOnCloseDescription'),
      },
    ] : [],
  },
  {
    id: 'interface',
    title: t('settings.behaviorInterface'),
    items: [
      {
        id: 'default-view',
        icon: getAppIcon(defaultViewIcon.value),
        label: t('settings.defaultView'),
        description: t('settings.defaultViewDescription'),
      },
      {
        id: 'interface-motion',
        icon: getAppIcon('sparkles'),
        label: t('settings.interfaceMotion'),
        description: t('settings.interfaceMotionDescription'),
      },
    ],
  },
  {
    id: 'file-handling',
    title: t('settings.behaviorFileHandling'),
    items: platformStore.isDesktop ? [
      {
        id: 'overwrite-dropped-files',
        icon: getAppIcon('data-download'),
        label: t('settings.overwriteDroppedFiles'),
        description: t('settings.overwriteDroppedFilesDescription'),
      },
      {
        id: 'open-text-files-in-clustta',
        icon: getAppIcon('code-bracket'),
        label: t('settings.openTextFilesInClustta'),
        description: t('settings.openTextFilesInClusttaDescription'),
      },
    ] : [],
  },
  {
    id: 'sounds-notifications',
    title: t('settings.behaviorSoundsNotifications'),
    items: [
      {
        id: 'alert-sound',
        icon: getAppIcon('bell'),
        label: t('settings.alertSound'),
        description: t('settings.alertSoundDescription'),
      },
      {
        id: 'focus-timer-sound',
        icon: getAppIcon('clock'),
        label: t('settings.focusTimerSound'),
        description: t('settings.focusTimerSoundDescription'),
      },
    ],
  },
].filter((group) => group.items.length > 0));
const dataManagementItems = computed(() => [
  {
    id: 'clear-recents',
    icon: getAppIcon('broom'),
    label: t('settings.clearRecents'),
    description: t('settings.clearRecentsDescription'),
  },
]);

const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

const selectStartupView = async (label) => {
  const nextView = label === t('settings.startupViewRecentStudio') ? 'recent_studio' : 'dashboard';
  try {
    await settingsStore.setStartupView(nextView);
    notificationStore.addNotification(
      t('settings.startupViewUpdated'),
      t('settings.startupViewUpdatedMessage', { view: label }),
      'success',
    );
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdate'), 'error');
  }
};

const selectDefaultView = async (viewLabel) => {
  const modes = new Map([
    [t('settings.list'), 'list'],
    [t('settings.grid'), 'grid'],
    [t('settings.columns'), 'columns'],
    [t('settings.kanban'), 'kanban'],
  ]);
  try {
    await commonStore.setDefaultViewMode(modes.get(viewLabel) || 'list');
    notificationStore.addNotification(t('notifications.defaultViewUpdated'), t('notifications.defaultViewSet', { viewType: viewLabel }), 'success');
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdate'), 'error');
  }
};

const selectMotionPreference = async (preference) => {
  try {
    await settingsStore.setMotionPreference(preference);
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdate'), 'error');
  }
};

const toggleMinimizeOnClose = async () => {
  try {
    await settingsStore.toggleMinimizeOnClose();
    notificationStore.addNotification(t('settings.minimizeOnClose'), t('notifications.minimizeOnCloseToggled', { status: settingsStore.minimizeOnClose ? 'enabled' : 'disabled' }), 'success');
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdateMinimizeOnClose'), 'error');
  }
};

const toggleOverwriteDroppedFiles = async () => {
  try {
    await settingsStore.toggleOverwriteDroppedFiles();
    notificationStore.addNotification(t('settings.overwriteDroppedFiles'), t('notifications.overwriteDroppedFilesToggled', { status: settingsStore.overwriteDroppedFiles ? 'enabled' : 'disabled' }), 'success');
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdateOverwriteDroppedFiles'), 'error');
  }
};

const toggleOpenTextFilesInClustta = async () => {
  try {
    await settingsStore.toggleOpenTextFilesInClustta();
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdate'), 'error');
  }
};

const clearRecents = async () => {
  await dashboardStore.clearRecentProjects();
  await dashboardStore.clearRecentFiles();
  notificationStore.addNotification(t('notifications.recentProjectsCleared'), t('notifications.recentProjectsCleared'), 'success');
};

onMounted(async () => {
  await settingsStore.initializeMinimizeOnClose();
  await settingsStore.initializeOverwriteDroppedFiles();
  await settingsStore.initializeOpenTextFilesInClustta();
});
</script>
