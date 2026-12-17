<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
      <div class="settings-component-container">
        <SettingsCard
          v-if="channelItems.length > 0"
          :title="$t('settings.notificationsAndChannels')"
          :description="$t('settings.notificationsAndChannelsDesc')"
          :items="channelItems"
          @item-click="handleChannelItemClick"
        >
          <template #action="{ item }">
            <div class="integration-actions">
              <div
                v-if="item.supportsBot"
                class="integration-hover-actions"
                :class="{ 'always-visible': !item.verified }"
              >
                <ActionButton
                  :icon="getAppIcon(item.verified ? 'cog' : 'link')"
                  :label="item.verified ? $t('settings.reverifyChannel') : $t('settings.linkChannel')"
                  :buttonFunction="() => openChannelModal(item)"
                  v-stop-propagation
                />
              </div>
              <div v-stop-propagation>
                <ToggleSwitch
                  :switchValueProp="item.enabled"
                  @click.stop="toggleChannelEnabled(item)"
                />
              </div>
            </div>
          </template>

          <template #item-footer="{ item }">
            <div
              v-if="item.enabled && (!item.supportsBot || item.verified)"
              class="channel-event-row"
              v-stop-propagation
            >
              <span class="channel-event-label">{{ $t('settings.notifyOnEvents') }}</span>
              <div class="channel-event-chips">
                <button
                  v-for="ev in CHANNEL_EVENT_TYPES"
                  :key="ev.id"
                  type="button"
                  class="channel-event-chip"
                  :class="{ 'is-active': isChannelEventEnabled(item, ev.id) }"
                  @click="toggleChannelEvent(item, ev.id)"
                >
                  {{ $t(ev.labelKey) }}
                </button>
              </div>
            </div>
          </template>
        </SettingsCard>

        <SettingsCard :title="$t('settings.aiAgent')" :items="agentItems">
          <template #action>
            <div class="integration-actions">
              <div class="integration-hover-actions always-visible">
                <ActionButton
                  :icon="getAppIcon('cog')"
                  :label="$t('common.configure')"
                  :buttonFunction="openAgentConfig"
                  v-stop-propagation
                />
              </div>
            </div>
          </template>
        </SettingsCard>

        <SettingsCard :title="$t('settings.plugins')" :items="pluginItems">
          <template #action="{ item }">
            <div class="integration-actions">
              <div v-if="item.id !== 'bridge'" class="integration-hover-actions always-visible">
                <ActionButton
                  :icon="getAppIcon('download')"
                  :label="$t('common.download')"
                  :buttonFunction="openPluginsPage"
                  v-stop-propagation
                />
              </div>
              <div v-else v-stop-propagation>
                <ToggleSwitch
                  :switchValueProp="bridgeEnabled"
                  @click.stop="toggleBridgeEnabled"
                />
              </div>
            </div>
          </template>
        </SettingsCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { Browser } from '@wailsio/runtime';
import { useI18n } from 'vue-i18n';
import emitter from '@/lib/mitt';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import { AgentService, DashboardService } from '@/services';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useSettingsStore } from '@/stores/settings';

const desktopModals = useDesktopModalStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const settingsStore = useSettingsStore();
const agentKeyConfigured = ref(false);
const channels = ref([]);
const { t } = useI18n();

const CHANNEL_META = {
  in_app: { icon: 'bell', labelKey: 'settings.channelInApp', descKey: 'settings.channelInAppDesc', supportsBot: false },
  email: { icon: 'mail', labelKey: 'settings.channelEmail', descKey: 'settings.channelEmailDesc', supportsBot: false },
  discord: { icon: 'megaphone', labelKey: 'settings.discordIntegrationName', descKey: 'settings.channelExternalDesc', supportsBot: true },
  slack: { icon: 'bell', labelKey: 'settings.slackIntegrationName', descKey: 'settings.channelExternalDesc', supportsBot: true },
};

const CHANNEL_EVENT_TYPES = [
  { id: 'checkpoint.created', labelKey: 'settings.eventCheckpointCreated' },
  { id: 'status.changed', labelKey: 'settings.eventStatusChanged' },
  { id: 'asset.updated', labelKey: 'settings.eventAssetUpdated' },
];

const parseEventMask = (mask) => {
  const trimmed = String(mask || '').trim();
  if (!trimmed || trimmed.toLowerCase() === 'all') {
    return new Set(CHANNEL_EVENT_TYPES.map((ev) => ev.id));
  }
  const allowed = new Set(CHANNEL_EVENT_TYPES.map((ev) => ev.id));
  return new Set(
    trimmed
      .split(',')
      .map((part) => part.trim())
      .filter((part) => allowed.has(part)),
  );
};

const serializeEventMask = (selectedSet) => {
  if (selectedSet.size === CHANNEL_EVENT_TYPES.length) return 'all';
  if (selectedSet.size === 0) return 'none';
  return CHANNEL_EVENT_TYPES.map((ev) => ev.id).filter((id) => selectedSet.has(id)).join(',');
};

const bridgeEnabled = computed(() => settingsStore.bridgeEnabled);

const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

const channelItems = computed(() => {
  return (channels.value || []).map((ch) => {
    const meta = CHANNEL_META[ch.channel] || { icon: 'bell', labelKey: ch.channel, descKey: '', supportsBot: false };
    let description = meta.descKey ? t(meta.descKey) : '';
    if (meta.supportsBot) {
      description = ch.verified
        ? t('settings.channelVerifiedStatus', { handle: ch.external_handle })
        : (ch.external_handle ? t('settings.channelPendingStatus', { handle: ch.external_handle }) : t('settings.channelNotLinked'));
    } else if (ch.channel === 'email' && ch.external_handle) {
      description = `${t(meta.descKey)} (${ch.external_handle})`;
    }
    return {
      id: ch.channel,
      icon: getAppIcon(meta.icon),
      label: t(meta.labelKey),
      description,
      enabled: Boolean(ch.enabled),
      verified: Boolean(ch.verified),
      external_handle: ch.external_handle || '',
      event_mask: ch.event_mask || 'all',
      supportsBot: meta.supportsBot,
      clickable: meta.supportsBot,
    };
  });
});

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
const openChannelModal = (item) => desktopModals.openNotificationChannelModal(item);
const handleChannelItemClick = (item) => {
  if (item?.supportsBot) openChannelModal(item);
};

const loadChannels = async () => {
  try {
    const list = await DashboardService.GetNotificationChannels();
    channels.value = Array.isArray(list) ? list : [];
  } catch (error) {
    console.warn('Unable to load notification channels:', error);
    channels.value = [];
  }
};

const isChannelEventEnabled = (item, eventId) => (
  parseEventMask(item?.event_mask).has(eventId)
);

const toggleChannelEvent = async (item, eventId) => {
  const selected = parseEventMask(item.event_mask);
  if (selected.has(eventId)) {
    selected.delete(eventId);
  } else {
    selected.add(eventId);
  }
  const nextMask = serializeEventMask(selected);
  try {
    const updated = await DashboardService.SaveNotificationChannel(
      item.id,
      item.external_handle || '',
      item.enabled,
      nextMask,
    );
    channels.value = channels.value.map((ch) => (ch.channel === item.id ? { ...ch, ...updated } : ch));
  } catch (error) {
    notificationStore.addNotification(t('common.error'), error?.message || String(error), 'error');
  }
};

const toggleChannelEnabled = async (item) => {
  if (item.supportsBot && !item.verified) {
    openChannelModal(item);
    return;
  }
  try {
    const updated = await DashboardService.SaveNotificationChannel(
      item.id,
      item.external_handle || '',
      !item.enabled,
      item.event_mask || 'all',
    );
    channels.value = channels.value.map((ch) => (ch.channel === item.id ? { ...ch, ...updated } : ch));
  } catch (error) {
    notificationStore.addNotification(t('common.error'), error?.message || String(error), 'error');
  }
};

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
  emitter.on('notification-channels-updated', loadChannels);
  try {
    await settingsStore.initializeBridge();
    const status = await AgentService.GetAPIKeyStatus();
    agentKeyConfigured.value = status.configured;
  } catch (error) {
    console.error('Unable to load user integrations:', error);
  }
  await loadChannels();
});

onBeforeUnmount(() => {
  emitter.off('notification-channels-updated', loadChannels);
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

.integration-actions,
.integration-hover-actions {
  display: flex;
  align-items: center;
}

.integration-actions {
  gap: .75rem;
}

.integration-hover-actions {
  gap: .35rem;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease-in-out;
}

.integration-hover-actions.always-visible,
:deep(.settings-card-item:hover) .integration-hover-actions,
.integration-hover-actions:focus-within {
  opacity: 1;
  pointer-events: auto;
}

.channel-event-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 0.5rem;
  padding: 0 1rem 0.65rem 3rem;
}

.channel-event-label {
  font-size: calc(var(--font-size-interface) - 2px);
  color: var(--text-muted);
}

.channel-event-chips {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 0.35rem;
}

.channel-event-chip {
  border: 1px solid var(--surface-4);
  background-color: var(--surface-3);
  color: var(--text-muted);
  border-radius: var(--pill-radius);
  padding: 0.2rem 0.6rem;
  font-size: calc(var(--font-size-interface) - 2px);
  cursor: pointer;
  transition: background-color var(--motion-duration-fast) ease, border-color var(--motion-duration-fast) ease, color var(--motion-duration-fast) ease;
}

.channel-event-chip:hover {
  border-color: var(--accent);
  color: var(--text);
}

.channel-event-chip.is-active {
  background-color: var(--accent);
  border-color: var(--accent);
  color: #ffffff;
}
</style>
