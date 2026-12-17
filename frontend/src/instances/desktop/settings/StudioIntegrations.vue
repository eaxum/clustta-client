<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
      <div class="settings-component-container">
        <SettingsCard :title="$t('settings.studioIntegrations')" :items="studioIntegrationItems">
          <template #details="{ item }">
            <div v-if="viewFor(item.id)?.warning" class="integration-warning">
              {{ viewFor(item.id).warning }}
            </div>
          </template>

          <template #action="{ item }">
            <div class="integration-actions">
              <div class="integration-hover-actions" :class="{ 'always-visible': !viewFor(item.id)?.configured }">
                <ActionButton
                  :icon="getAppIcon('cog')"
                  :label="$t('common.configure')"
                  :buttonFunction="() => openIntegration(item.id)"
                  v-stop-propagation
                />
                <ActionButton
                  v-if="viewFor(item.id)?.configured"
                  :icon="getAppIcon('trash')"
                  :label="$t('common.delete')"
                  :buttonFunction="() => onDelete(item.id)"
                  useDanger
                  v-stop-propagation
                />
              </div>
              <div v-if="viewFor(item.id)?.configured" v-stop-propagation>
                <ToggleSwitch
                  :switchValueProp="viewFor(item.id)?.enabled"
                  @click="toggleEnabled(item.id)"
                />
              </div>
            </div>
          </template>

          <div v-if="studioIntegrationItems.length === 0" class="empty-state">
            {{ $t('common.loading') }}...
          </div>
        </SettingsCard>
      </div>
    </div>
  </div>
</template>

<script setup>
// imports
import { computed, onMounted, watch } from 'vue';
import { useI18n } from 'vue-i18n';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';

// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useIntegrationStore } from '@/stores/integrations';
import { useProjectStore } from '@/stores/projects';
import { useTrayStates } from '@/stores/TrayStates';

const desktopModals = useDesktopModalStore();
const iconStore = useIconStore();
const integrationStore = useIntegrationStore();
const projectStore = useProjectStore();
const trayStates = useTrayStates();
const { t } = useI18n();

// refs
const SUPPORTED_STUDIO_INTEGRATIONS = ['kitsu', 'discord', 'slack', 'email'];

const BUILTIN_EXTENSION_DEFS = {
  discord: {
    id: 'discord',
    icon: 'megaphone',
    nameKey: 'settings.discordIntegrationName',
    descKey: 'settings.discordIntegrationDescription',
  },
  slack: {
    id: 'slack',
    icon: 'bell',
    nameKey: 'settings.slackIntegrationName',
    descKey: 'settings.slackIntegrationDescription',
  },
  email: {
    id: 'email',
    icon: 'mail',
    nameKey: 'settings.emailIntegrationName',
    descKey: 'settings.emailIntegrationDescription',
  },
};

// computed
const studioId = computed(() => projectStore.selectedStudio?.id || '');

const studioIntegrations = computed(() => {
  return SUPPORTED_STUDIO_INTEGRATIONS
    .map((id) => {
      const registered = integrationStore.getIntegration(id);
      if (registered) return registered;
      const ext = BUILTIN_EXTENSION_DEFS[id];
      if (!ext) return null;
      return {
        id: ext.id,
        icon: ext.icon,
        name: t(ext.nameKey),
        description: t(ext.descKey),
      };
    })
    .filter((i) => !!i);
});
const studioIntegrationItems = computed(() => {
  return studioIntegrations.value.map((integration) => ({
    id: integration.id,
    icon: getAppIcon(integration.icon),
    label: integration.name,
    description: rowBody(integration),
  }));
});

// methods
// Returns the app icon path for the given icon name.
const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

// Returns the cached studio config view for the given integration id.
const viewFor = (id) => integrationStore.studioConfig[id] || null;

// Returns the badge label for a row based on its current status.
const statusLabel = (id) => {
  const v = viewFor(id);
  if (!v?.configured) return t('settings.statusNotConfigured');
  if (v.last_error) return t('settings.statusError');
  return (v.status === 'running' || v.status === 'active') ? t('settings.statusRunning') : t('settings.statusStopped');
};

// Returns the descriptive body line for an integration row.
// Shows the live status when configured (Running/Stopped/Error), otherwise the integration description.
const rowBody = (integration) => {
  const v = viewFor(integration.id);
  if (v?.configured) return statusLabel(integration.id);
  return integration.description || '';
};

// Opens the studio integration config modal for the given integration id.
const openIntegration = (id) => {
  integrationStore.setActiveStudioIntegration(id);
  desktopModals.setModalVisibility('studioIntegrationConfigModal', true);
};

// Toggles the enabled flag of an already-configured integration.
const toggleEnabled = async (id) => {
  const v = viewFor(id);
  if (!v?.configured || !studioId.value) return;
  await integrationStore.setStudioIntegrationEnabled(studioId.value, id, !v.enabled);
};

// Opens the PopUpModal to confirm removal of an integration's stored credentials.
const onDelete = (id) => {
  if (!studioId.value) return;
  const integration = integrationStore.getIntegration(id);
  const name = integration?.name || id;
  trayStates.popUpModalTitle = t('common.delete') + ` "${name}"?`;
  trayStates.popUpModalMessage = t('settings.confirmDeleteIntegration');
  trayStates.popUpModalIcon = 'trash';
  trayStates.popUpModalFunction = async () => {
    try {
      await integrationStore.deleteStudioIntegrationConfig(studioId.value, id);
    } finally {
      desktopModals.setModalVisibility('popUpModal', false);
    }
  };
  desktopModals.setModalVisibility('popUpModal', true);
};

// Refreshes the cached studio config for all supported integrations.
const refresh = async () => {
  if (!studioId.value) return;
  await integrationStore.loadAvailableIntegrations();
  await Promise.all(
    SUPPORTED_STUDIO_INTEGRATIONS.map((id) =>
      integrationStore.loadStudioIntegrationConfig(studioId.value, id)
    )
  );
};

// watchers
watch(studioId, async (id) => {
  if (id) await refresh();
});

// lifecycle hooks
onMounted(async () => {
  await refresh();
});
</script>

<style scoped>
@import "@/assets/desktop.css";

.settings-component-root {
  width: 100%;
  height: 100%;
  overflow: hidden;
  display: block;
  overflow-y: scroll;
  border-radius: var(--very-large-radius);
  box-sizing: border-box;
}

.settings-component-root::-webkit-scrollbar {
  width: 6px;
}

.settings-component-root::-webkit-scrollbar-thumb {
  background-color: var(--bg);
  border-radius: var(--tiny-radius);
}

.settings-component-root::-webkit-scrollbar-track {
  background-color: var(--surface-4);
  border-radius: var(--tiny-radius);
}

.settings-component-scroll {
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
}

.settings-component-container {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  height: 100%;
  gap: 1.5rem;
  width: 100%;
  padding-right: .2rem;
  border-radius: var(--large-radius);
}

.integration-warning {
  margin-top: .25rem;
  padding: .25rem .5rem;
  border-radius: var(--small-radius);
  background-color: rgba(255, 176, 32, .12);
  color: #ffb020;
  font-size: 11px;
  line-height: 1.3;
}

.empty-state {
  padding: 1rem;
  color: var(--white-half);
  font-size: .85rem;
  text-align: center;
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
</style>
