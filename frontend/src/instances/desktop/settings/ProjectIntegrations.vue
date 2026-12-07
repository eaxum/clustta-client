<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
      <div class="settings-component-container">
        <SettingsCard
          v-if="entitlementStore.hasIntegrations && userStore.canDo('manage_integrations')"
          :title="$t('settings.externalIntegrations')"
          :description="$t('settings.linkIntegrationDescription')"
          :items="integrationItems"
          :showContent="true"
        >
          <template #header-action>
            <ActionButton
              v-if="headerAction"
              :icon="getAppIcon('link')"
              :label="headerAction.label"
              :buttonFunction="headerAction.open"
            />
          </template>

          <template #action="{ item }">
            <ActionButton
              :label="item.actionLabel"
              :showIcon="false"
              :isDisabled="item.disabled"
              :buttonFunction="item.open"
              v-stop-propagation
            />
          </template>

          <div v-if="availabilityMessage" class="integration-availability" :class="availabilityClass">
            {{ availabilityMessage }}
          </div>

          <div v-if="!linkedIntegration && !availableIntegrations.length" class="empty-state">
            {{ $t('settings.noEnabledIntegrations') }}
          </div>
        </SettingsCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { getMappingCapabilities } from '@/lib/directoryMapping';
import { useI18n } from 'vue-i18n';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import { ExtensionService } from '@/services';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useEntitlementStore } from '@/stores/entitlements';
import { useIconStore } from '@/stores/icons';
import { useIntegrationStore } from '@/stores/integrations';
import { useSettingsStore } from '@/stores/settings';
import { useStageStore } from '@/stores/stages';
import { useUserStore } from '@/stores/users';

const desktopModals = useDesktopModalStore();
const entitlementStore = useEntitlementStore();
const iconStore = useIconStore();
const integrationStore = useIntegrationStore();
const settingsStore = useSettingsStore();
const stageStore = useStageStore();
const userStore = useUserStore();
const { t } = useI18n();
const installedExtensions = ref([]);

const linkedIntegration = computed(() => integrationStore.linkedIntegration);
const availableIntegrations = computed(() => integrationStore.availableIntegrations);
const linkedProvider = computed(() => availableIntegrations.value.find((integration) => {
  return integration.id === linkedIntegration.value?.integration_id;
}));
const linkedExtension = computed(() => installedExtensions.value.find((extension) => {
  return extension.manifest.id === linkedIntegration.value?.integration_id;
}));
const availability = computed(() => {
  if (!linkedIntegration.value) return 'unlinked';
  if (linkedProvider.value) {
    return integrationStore.isAuthenticated(linkedProvider.value.id) ? 'active' : 'authentication';
  }
  if (!linkedExtension.value) return 'missing';
  return linkedExtension.value.enabled ? 'failed' : 'disabled';
});
const availabilityMessage = computed(() => {
  const messages = {
    authentication: t('settings.integrationAuthenticationRequired'),
    disabled: t('settings.integrationExtensionDisabled'),
    failed: t('settings.integrationExtensionFailed'),
    missing: t('settings.integrationExtensionMissing'),
  };
  return messages[availability.value] || '';
});
const availabilityClass = computed(() => `is-${availability.value}`);
const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

const openIntegrationLink = () => {
  desktopModals.setModalVisibility('integrationLinkModal', true);
};

const openDirectoryMapping = () => {
  desktopModals.setModalVisibility('directoryMappingModal', true);
};

const openAssetTypeMapping = () => {
  desktopModals.setModalVisibility('assetTypeMappingModal', true);
};

const openStatusMapping = () => {
  desktopModals.setModalVisibility('statusMappingModal', true);
};

const openExtensions = () => {
  settingsStore.pendingTab = 'extensions';
  stageStore.setStageVisibility('settings', true);
};

const enableLinkedExtension = async () => {
  await ExtensionService.SetExtensionEnabled(linkedIntegration.value.integration_id, true);
  await Promise.all([
    integrationStore.loadAvailableIntegrations(),
    loadExtensions(),
  ]);
};

const loadExtensions = async () => {
  installedExtensions.value = await ExtensionService.GetExtensions();
};

const headerAction = computed(() => {
  if (!linkedIntegration.value) {
    if (availableIntegrations.value.length) {
      return { label: t('common.link'), open: openIntegrationLink };
    }
    return { label: t('settings.manageExtensions'), open: openExtensions };
  }
  if (availability.value === 'disabled') {
    return { label: t('settings.enableExtension'), open: enableLinkedExtension };
  }
  if (['failed', 'missing'].includes(availability.value)) {
    return { label: t('settings.manageExtensions'), open: openExtensions };
  }
  return null;
});

const integrationItems = computed(() => {
  if (!linkedIntegration.value) return [];
  const configurationDisabled = availability.value !== 'active';
  const capabilities = getMappingCapabilities(linkedProvider.value?.mapping);
  const items = [
    {
      id: 'linked-project',
      icon: getAppIcon(linkedProvider.value?.icon || 'plug'),
      label: linkedIntegration.value.external_project_name,
      description: configurationDisabled
        ? t('settings.linkedIntegrationUnavailable', { integration: linkedIntegration.value.integration_id })
        : t('settings.linkedTo', { integration: linkedIntegration.value.integration_id }),
      actionLabel: t('common.manage'),
      disabled: false,
      open: openIntegrationLink,
    },
  ];

  if (capabilities.directoryMapping) {
    items.push({
      id: 'directory-mapping',
      icon: getAppIcon('file-path'),
      label: 'Directory Mapping',
      description: 'Configure folder structure for synced items',
      actionLabel: t('common.configure'),
      disabled: configurationDisabled,
      open: openDirectoryMapping,
    });
  }

  if (capabilities.assetTemplates) {
    items.push({
      id: 'asset-type-mapping',
      icon: getAppIcon('extension'),
      label: 'Asset Type Mapping',
      description: 'Map asset types to file templates',
      actionLabel: t('common.configure'),
      disabled: configurationDisabled,
      open: openAssetTypeMapping,
    });
  }

  if (capabilities.statusMapping) {
    items.push({
      id: 'status-mapping',
      icon: getAppIcon('clock'),
      label: 'Status Mapping',
      description: 'Map statuses to push on checkpoint',
      actionLabel: t('common.configure'),
      disabled: configurationDisabled,
      open: openStatusMapping,
    });
  }

  return items;
});

onMounted(async () => {
  try {
    await Promise.all([
      integrationStore.loadAvailableIntegrations(),
      integrationStore.loadLinkedIntegration(),
      loadExtensions(),
    ]);
  } catch (error) {
    console.error('Unable to load project integration:', error);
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

.integration-availability,
.empty-state {
  margin: .75rem 1rem;
  padding: .75rem;
  border-radius: var(--normal-radius);
  color: var(--text-muted);
  background-color: var(--surface-1);
  font-size: var(--font-size-compact);
}

.integration-availability.is-disabled,
.integration-availability.is-authentication {
  color: var(--warning);
}

.integration-availability.is-failed,
.integration-availability.is-missing {
  color: var(--error);
}

</style>
