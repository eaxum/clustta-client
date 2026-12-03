<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
      <div class="settings-component-container">
        <SettingsCard
          :title="$t('settings.extensions')"
          :description="$t('settings.extensionsDescription')"
          :items="extensionItems"
        >
          <template #header-action>
            <ActionButton
              :label="$t('settings.installExtension')"
              :showIcon="false"
              :isLoading="installing"
              :isDisabled="installing"
              :buttonFunction="installExtension"
            />
          </template>

          <template #label="{ item }">
            <div class="extension-title">
              <span>{{ item.name }}</span>
              <img
                v-if="item.verified"
                class="verification-icon"
                :src="iconStore.getAppIcon('check-badge')"
                :alt="$t('settings.verifiedExtension')"
                v-tooltip="$t('settings.verifiedExtension')"
              >
            </div>
          </template>

          <template #description="{ item }">
            <span>{{ item.description }}</span>
            <span class="extension-maintainer">
              {{ item.maintainer }} - {{ item.version }}
            </span>
          </template>

          <template #action="{ item }">
            <div class="extension-actions">
              <div class="extension-hover-actions">
                <ActionButton
                  :icon="iconStore.getAppIcon('refresh')"
                  :label="$t('settings.reinstallExtension')"
                  :isDisabled="busyExtensionId === item.id"
                  :buttonFunction="() => updateExtension(item)"
                />
                <ActionButton
                  :icon="iconStore.getAppIcon('trash')"
                  :label="$t('settings.deleteExtension')"
                  :confirmLabel="$t('common.confirm')"
                  :confirmationId="`delete-extension-${item.id}`"
                  :confirmInline="true"
                  :useDanger="true"
                  :isDisabled="busyExtensionId === item.id"
                  :buttonFunction="() => deleteExtension(item)"
                />
              </div>
              <ToggleSwitch
                :switchValueProp="item.enabled"
                @click="setExtensionEnabled(item)"
              />
            </div>
          </template>

          <div v-if="!extensionItems.length" class="extension-empty-state">
            <PageState
              :message="$t('settings.noExtensions')"
              illustration="/page-states/data.png"
              :secondaryIcon="iconStore.getAppIcon('plus-circle')"
              :secondaryActionMessage="$t('settings.installExtension')"
              :secondaryActionFunction="installExtension"
            />
          </div>
        </SettingsCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import PageState from '@/instances/common/components/PageState.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import { DialogService, ExtensionService } from '@/services';
import { useIconStore } from '@/stores/icons';
import { useIntegrationStore } from '@/stores/integrations';
import { useNotificationStore } from '@/stores/notifications';
import { useI18n } from 'vue-i18n';

const EXTENSION_DIALOG_FILTER = '*.clx';

const { t } = useI18n();
const iconStore = useIconStore();
const integrationStore = useIntegrationStore();
const notificationStore = useNotificationStore();
const extensions = ref([]);
const installing = ref(false);
const busyExtensionId = ref('');

const extensionItems = computed(() => extensions.value.map((extension) => {
  return {
    id: extension.manifest.id,
    icon: iconStore.getAppIcon(extension.icon || 'brick'),
    name: extension.manifest.name,
    version: extension.manifest.version,
    description: extension.manifest.description || extension.manifest.id,
    maintainer: extension.manifest.maintainer
      || extension.manifest.developer
      || t('settings.unknownMaintainer'),
    verified: extension.verified,
    enabled: extension.enabled,
  };
}));

const loadExtensions = async () => {
  extensions.value = await ExtensionService.GetExtensions();
};

const installExtension = async () => {
  const packagePath = await DialogService.SelectFileDialog(
    t('settings.installExtension'),
    EXTENSION_DIALOG_FILTER,
  );
  if (!packagePath) return;

  installing.value = true;
  try {
    const extension = await ExtensionService.InstallExtension(packagePath);
    await loadExtensions();
    notificationStore.addNotification(
      t('settings.extensionInstalled'),
      t('settings.extensionInstalledDescription', { name: extension.manifest.name }),
      'success',
    );
  } catch (error) {
    console.error('Unable to install extension:', error);
    notificationStore.addNotification(
      t('settings.extensionInstallFailed'),
      error.message || String(error),
      'error',
    );
  } finally {
    installing.value = false;
  }
};

const setExtensionEnabled = async (item) => {
  if (busyExtensionId.value) return;
  busyExtensionId.value = item.id;
  try {
    await ExtensionService.SetExtensionEnabled(item.id, !item.enabled);
    await loadExtensions();
    await integrationStore.loadAvailableIntegrations();
    notificationStore.addNotification(
      t('settings.extensionUpdated'),
      t('settings.extensionUpdatedDescription'),
      'success',
    );
  } catch (error) {
    console.error('Unable to update extension:', error);
    notificationStore.addNotification(
      t('settings.extensionUpdateFailed'),
      error.message || String(error),
      'error',
    );
  } finally {
    busyExtensionId.value = '';
  }
};

const updateExtension = async (item) => {
  const packagePath = await DialogService.SelectFileDialog(
    t('settings.reinstallExtension'),
    EXTENSION_DIALOG_FILTER,
  );
  if (!packagePath) return;

  busyExtensionId.value = item.id;
  try {
    const extension = await ExtensionService.UpdateExtension(item.id, packagePath);
    await Promise.all([
      loadExtensions(),
      integrationStore.loadAvailableIntegrations(),
    ]);
    notificationStore.addNotification(
      t('settings.extensionUpdated'),
      t('settings.extensionReinstalledDescription', { name: extension.manifest.name }),
      'success',
    );
  } catch (error) {
    console.error('Unable to update extension:', error);
    notificationStore.addNotification(
      t('settings.extensionUpdateFailed'),
      error.message || String(error),
      'error',
    );
  } finally {
    busyExtensionId.value = '';
  }
};

const deleteExtension = async (item) => {
  busyExtensionId.value = item.id;
  try {
    await ExtensionService.UninstallExtension(item.id);
    await Promise.all([
      loadExtensions(),
      integrationStore.loadAvailableIntegrations(),
    ]);
    notificationStore.addNotification(
      t('settings.extensionDeleted'),
      t('settings.extensionDeletedDescription', { name: item.name }),
      'success',
    );
  } catch (error) {
    console.error('Unable to delete extension:', error);
    notificationStore.addNotification(
      t('settings.extensionDeleteFailed'),
      error.message || String(error),
      'error',
    );
  } finally {
    busyExtensionId.value = '';
  }
};

onMounted(async () => {
  try {
    await loadExtensions();
  } catch (error) {
    console.error('Unable to load extensions:', error);
    notificationStore.addNotification(
      t('settings.extensionLoadFailed'),
      error.message || String(error),
      'error',
    );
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
  width: 100%;
  padding-right: .2rem;
  box-sizing: border-box;
}

.extension-title,
.extension-actions,
.extension-hover-actions {
  display: flex;
  align-items: center;
}

.extension-title {
  gap: .45rem;
}

.extension-actions {
  gap: .75rem;
}

.extension-hover-actions {
  gap: .35rem;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease-in-out;
}

:deep(.settings-card-item:hover) .extension-hover-actions,
.extension-hover-actions:focus-within {
  opacity: 1;
  pointer-events: auto;
}

.verification-icon {
  width: 16px;
  height: 16px;
}

.extension-maintainer {
  display: block;
  padding-top: .1rem;
  color: var(--text-faint);
  font-size: var(--font-size-tiny);
}

.extension-empty-state {
  width: 100%;
  min-height: 440px;
  display: flex;
  align-items: center;
}

@media (max-height: 720px) {
  .extension-empty-state {
    min-height: 320px;
  }
}
</style>
