<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
      <div class="settings-component-container">
        <SettingsCard :title="$t('settings.aiAgent')" :items="agentItems">
          <template #action>
            <ActionButton
              :label="$t('common.configure')"
              :showIcon="false"
              :buttonFunction="openAgentConfig"
            />
          </template>
        </SettingsCard>

        <SettingsCard :title="$t('settings.plugins')" :items="pluginItems">
          <template #action="{ item }">
            <ToggleSwitch
              v-if="item.id === 'bridge'"
              :switchValueProp="bridgeEnabled"
              @click="toggleBridgeEnabled"
            />
            <ActionButton
              v-else
              :label="$t('common.download')"
              :showIcon="false"
              :buttonFunction="openPluginsPage"
            />
          </template>
        </SettingsCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { Browser } from '@wailsio/runtime';
import { useI18n } from 'vue-i18n';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import { AgentService } from '@/services';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useSettingsStore } from '@/stores/settings';

const desktopModals = useDesktopModalStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const settingsStore = useSettingsStore();
const agentKeyConfigured = ref(false);
const { t } = useI18n();

const bridgeEnabled = computed(() => settingsStore.bridgeEnabled);

const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);
const agentItems = computed(() => [
  {
    id: 'llm-provider',
    icon: getAppIcon('brain'),
    label: t('settings.llmProvider'),
    description: agentKeyConfigured.value
      ? t('settings.providerConfigured')
      : t('settings.configureProvider'),
  },
]);
const pluginItems = computed(() => [
  {
    id: 'bridge',
    icon: getAppIcon('plug'),
    label: bridgeEnabled.value ? t('settings.disableBridge') : t('settings.enableBridge'),
    description: t('settings.bridgeEnabledDescription'),
  },
  {
    id: 'download-plugins',
    icon: getAppIcon('brick'),
    label: t('settings.downloadPlugins'),
    description: t('settings.downloadPluginsDescription'),
  },
]);

const openAgentConfig = () => desktopModals.setModalVisibility('configAgentModal', true);
const openPluginsPage = () => Browser.OpenURL('https://www.clustta.com/plugins');

const toggleBridgeEnabled = async () => {
  try {
    await settingsStore.toggleBridge();
    notificationStore.addNotification(
      t('settings.bridgeEnabled'),
      t('notifications.bridgeToggled', { status: settingsStore.bridgeEnabled ? 'enabled' : 'disabled' }),
      'success',
    );
  } catch (error) {
    console.error(error);
    notificationStore.addNotification(t('common.error'), t('notifications.failedToUpdateBridge'), 'error');
  }
};

onMounted(async () => {
  try {
    await settingsStore.initializeBridge();
    const status = await AgentService.GetAPIKeyStatus();
    agentKeyConfigured.value = status.configured;
  } catch (error) {
    console.error('Unable to load user integrations:', error);
  }
});
</script>

<style scoped>
@import "@/assets/desktop.css";

.settings-component-root {
  display: block;
  width: 100%;
  height: 100%;
  overflow-y: auto;
  border-radius: var(--very-large-radius);
  box-sizing: border-box;
}

.settings-component-scroll {
  display: flex;
  justify-content: center;
}

.settings-component-container {
  display: flex;
  flex-direction: column;
  width: 100%;
  gap: 1.5rem;
  padding-right: .2rem;
  box-sizing: border-box;
}

</style>
