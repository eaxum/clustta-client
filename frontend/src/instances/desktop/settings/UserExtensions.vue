<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
      <div class="settings-component-container">
        <div class="settings-component-tabs">
          <PaneHeaderTabs
            :iconsOnly="false"
            :fullWidth="true"
            :useSelected="true"
            :selectedTab="activeTab"
            :dataTypes="extensionTabs"
            @filter="(tab) => { activeTab = tab; }"
          />
        </div>

        <SettingsCard
          v-if="activeTab === 'installed'"
          class="extensions-card"
          :title="$t('settings.extensions')"
          :description="$t('settings.extensionsDescription')"
          :items="showInstalledSkeleton ? [] : extensionItems"
        >
          <template #header-action>
            <div class="extension-header-actions">
              <ActionButton
                :icon="iconStore.getAppIcon('refresh')"
                :label="$t('integrations.refresh')"
                :isLoading="refreshing"
                :isDisabled="isLoading || refreshing || installing"
                :buttonFunction="refreshExtensions"
              />
              <ActionButton
                :icon="iconStore.getAppIcon(installing ? 'loading' : 'plus-circle')"
                :label="$t('settings.installFromFile')"
                :isLoading="installing"
                :isDisabled="isLoading || installing || refreshing"
                :buttonFunction="installExtension"
              />
            </div>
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
              <span
                class="extension-health"
                :class="`extension-health-${item.health}`"
              >
                {{ item.healthLabel }}
              </span>
              <span
                v-if="(item.verified || item.revoked) && item.updateAvailable"
                class="extension-update-badge"
              >
                {{ $t('settings.updateAvailable') }}
              </span>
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
              <ActionButton
                v-if="(item.verified || item.revoked) && item.updateAvailable"
                :icon="iconStore.getAppIcon(busyExtensionId === item.id ? 'loading' : 'download')"
                :label="$t('settings.updateToVersion', { version: item.latestVersion })"
                :useGo="true"
                :isLoading="busyExtensionId === item.id"
                :isDisabled="Boolean(busyExtensionId) || installing"
                :buttonFunction="() => updateExtensionFromCatalog(item)"
              />
              <div class="extension-hover-actions" :class="{ 'always-visible': item.isInvalid }">
                <ActionButton
                  v-if="!item.isInvalid && item.requiresAuthentication"
                  :icon="iconStore.getAppIcon('login')"
                  :label="item.authenticated ? $t('common.manage') : $t('common.signIn')"
                  :isDisabled="busyExtensionId === item.id"
                  :buttonFunction="() => openAuthentication(item)"
                />
                <ActionButton
                  v-if="!item.verified && !item.revoked"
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
                v-if="!item.isInvalid"
                :switchValueProp="item.enabled"
                @click="setExtensionEnabled(item)"
              />
            </div>
          </template>

          <template #item-footer="{ item }">
            <div v-if="item.isInvalid" class="extension-validation-error">
              <img class="tiny-icons extension-error-icon" :src="iconStore.getAppIcon('info')" alt="">
              <span>{{ item.validationError }}</span>
            </div>
            <div v-else-if="item.revoked" class="extension-revoked-warning">
              <img class="tiny-icons extension-error-icon" :src="iconStore.getAppIcon('info')" alt="">
              <span>
                {{
                  item.revokeReason
                    ? $t('settings.extensionRevokedWithReason', { reason: item.revokeReason })
                    : $t('settings.extensionRevoked')
                }}
              </span>
            </div>
          </template>

          <ExtensionListSkeleton v-if="showInstalledSkeleton" variant="installed" />

          <div v-else-if="!extensionItems.length" class="extension-empty-state">
            <PageState
              :message="$t('settings.noExtensions')"
              illustration="/page-states/extensions.png"
            />
          </div>
        </SettingsCard>

        <SettingsCard
          v-else
          class="extensions-card"
          :title="$t('settings.availableExtensions')"
          :description="$t('settings.availableExtensionsDescription')"
          :items="showAvailableSkeleton ? [] : availableCatalogItems"
        >
          <template #header-action>
            <div class="extension-header-actions">
              <ActionButton
                :icon="iconStore.getAppIcon('refresh')"
                :label="$t('integrations.refresh')"
                :isLoading="refreshing"
                :isDisabled="isLoading || refreshing || installing"
                :buttonFunction="refreshExtensions"
              />
              <ActionButton
                :icon="iconStore.getAppIcon(installing ? 'loading' : 'plus-circle')"
                :label="$t('settings.installFromFile')"
                :isLoading="installing"
                :isDisabled="isLoading || installing || refreshing"
                :buttonFunction="installExtension"
              />
            </div>
          </template>

          <template #label="{ item }">
            <div class="extension-title">
              <span>{{ item.name }}</span>
              <img
                v-if="catalogVerified"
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
              {{ item.publisher }} - {{ item.latestVersion }}
            </span>
            <span v-if="!item.compatible" class="extension-incompatible">
              {{ $t('settings.extensionIncompatible', { version: item.minimumClusttaVersion }) }}
            </span>
          </template>

          <template #action="{ item }">
            <ActionButton
              :icon="iconStore.getAppIcon(busyExtensionId === item.id ? 'loading' : 'download')"
              :label="$t('settings.install')"
              :isLoading="busyExtensionId === item.id"
              :isDisabled="!item.compatible || Boolean(busyExtensionId) || installing"
              :buttonFunction="() => installFromCatalog(item)"
            />
          </template>

          <ExtensionListSkeleton v-if="showAvailableSkeleton" variant="available" />

          <div v-else-if="!availableCatalogItems.length" class="extension-empty-state">
            <PageState
              :message="catalogError && !catalogEntries.length ? $t('settings.catalogUnavailable') : $t('settings.noAvailableExtensions')"
              illustration="/page-states/extensions.png"
            />
          </div>
        </SettingsCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref, watch } from 'vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import ExtensionListSkeleton from '@/instances/desktop/components/ExtensionListSkeleton.vue';
import PageState from '@/instances/common/components/PageState.vue';
import PaneHeaderTabs from '@/instances/common/components/PaneHeaderTabs.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import { DialogService, ExtensionService } from '@/services';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useIntegrationStore } from '@/stores/integrations';
import { useNotificationStore } from '@/stores/notifications';
import { useSettingsStore } from '@/stores/settings';
import { useTrayStates } from '@/stores/TrayStates';
import { useI18n } from 'vue-i18n';

const EXTENSION_DIALOG_FILTER = '*.clx';
const extensionTabs = [
  { id: 'installed', nameKey: 'settings.installedExtensions', icon: 'circle-check' },
  { id: 'available', nameKey: 'settings.availableExtensionsTab', icon: 'download' },
];

const { t } = useI18n();
const desktopModals = useDesktopModalStore();
const iconStore = useIconStore();
const integrationStore = useIntegrationStore();
const notificationStore = useNotificationStore();
const settingsStore = useSettingsStore();
const trayStates = useTrayStates();
const extensions = ref([]);
const activeTab = ref('installed');
const catalogEntries = ref([]);
const catalogVerified = ref(false);
const catalogError = ref('');
const healthByExtensionId = ref({});
const isLoading = ref(true);
const installing = ref(false);
const refreshing = ref(false);
const busyExtensionId = ref('');

const showInstalledSkeleton = computed(() => (
  isLoading.value || (refreshing.value && !extensionItems.value.length)
));
const showAvailableSkeleton = computed(() => (
  isLoading.value || (refreshing.value && !availableCatalogItems.value.length)
));

const formatValidationError = (message) => {
  const trimmed = String(message || '').trim();
  if (!trimmed) return '';
  const capitalized = trimmed.charAt(0).toUpperCase() + trimmed.slice(1);
  return /[.!?]$/.test(capitalized) ? capitalized : `${capitalized}.`;
};

const extensionHealthLabel = (health) => {
  const labels = {
    checking: t('settings.checkingExtensionHealth'),
    disabled: t('settings.extensionDisabled'),
    healthy: t('settings.extensionHealthy'),
    invalid: t('settings.extensionInvalid'),
    needs_authentication: t('settings.needsAuthentication'),
    unavailable: t('settings.extensionUnavailable'),
  };
  return labels[health] || labels.unavailable;
};

const catalogEntryById = computed(() => Object.fromEntries(
  catalogEntries.value.map((entry) => [entry.id, entry]),
));

const extensionItems = computed(() => extensions.value.map((extension) => {
  const isInvalid = Boolean(extension.validationError);
  const catalogEntry = catalogEntryById.value[extension.manifest.id];
  const health = isInvalid
    ? 'invalid'
    : (healthByExtensionId.value[extension.manifest.id] || (extension.enabled ? 'checking' : 'disabled'));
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
    revoked: Boolean(extension.revoked),
    revokeReason: extension.revokeReason || '',
    updateAvailable: Boolean(catalogEntry?.updateAvailable),
    latestVersion: catalogEntry?.latestVersion || '',
    enabled: extension.enabled,
    isInvalid,
    validationError: formatValidationError(extension.validationError),
    authenticated: health === 'healthy',
    requiresAuthentication: !isInvalid && extension.manifest.authentication?.type !== 'none',
    health,
    healthLabel: extensionHealthLabel(health),
  };
}));

const availableCatalogItems = computed(() => catalogEntries.value
  .filter((entry) => !entry.installed && entry.status !== 'revoked')
  .map((entry) => ({
    id: entry.id,
    icon: iconStore.getAppIcon('brick'),
    name: entry.name || entry.id,
    description: entry.description || entry.id,
    publisher: entry.publisher?.name || t('settings.unknownMaintainer'),
    latestVersion: entry.latestVersion,
    minimumClusttaVersion: entry.minimumClusttaVersion,
    compatible: entry.compatible,
  })));

const loadExtensions = async () => {
  extensions.value = await ExtensionService.GetExtensions();
};

const loadCatalog = async (forceRefresh = false) => {
  try {
    const state = await ExtensionService.GetExtensionCatalog(forceRefresh);
    catalogEntries.value = state.entries || [];
    catalogVerified.value = Boolean(state.verified);
    catalogError.value = state.error || '';
  } catch (error) {
    console.error('Unable to load extension catalog:', error);
    catalogError.value = error.message || String(error);
  }
};

const refreshExtensions = async () => {
  if (isLoading.value || refreshing.value || installing.value) return;
  refreshing.value = true;
  try {
    await loadCatalog(true);
    await Promise.all([
      loadExtensions(),
      integrationStore.loadAvailableIntegrations(),
    ]);
    await loadExtensionHealth();
  } catch (error) {
    console.error('Unable to refresh extensions:', error);
    notificationStore.addNotification(
      t('settings.extensionLoadFailed'),
      error.message || String(error),
      'error',
    );
  } finally {
    refreshing.value = false;
  }
};

const loadExtensionHealth = async () => {
  const entries = await Promise.all(extensions.value.map(async (extension) => {
    if (extension.validationError) {
      return [extension.manifest.id, 'invalid'];
    }
    try {
      const health = await ExtensionService.GetExtensionHealth(extension.manifest.id);
      return [extension.manifest.id, health.status];
    } catch (error) {
      console.error(`Unable to check ${extension.manifest.id} health:`, error);
      return [extension.manifest.id, 'unavailable'];
    }
  }));
  healthByExtensionId.value = Object.fromEntries(entries);
};

const installExtensionPackage = async (packagePath) => {
  installing.value = true;
  try {
    const extension = await ExtensionService.InstallExtension(packagePath);
    await Promise.all([loadExtensions(), loadCatalog(false)]);
    await loadExtensionHealth();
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

const installFromCatalog = async (entry) => {
  if (busyExtensionId.value || installing.value) return;
  busyExtensionId.value = entry.id;
  try {
    const extension = await ExtensionService.InstallExtensionFromCatalog(entry.id, entry.latestVersion);
    await Promise.all([loadExtensions(), loadCatalog(false)]);
    await loadExtensionHealth();
    notificationStore.addNotification(
      t('settings.extensionInstalled'),
      t('settings.extensionInstalledDescription', { name: extension.manifest.name }),
      'success',
    );
  } catch (error) {
    console.error('Unable to install extension from catalog:', error);
    notificationStore.addNotification(
      t('settings.extensionInstallFailed'),
      error.message || String(error),
      'error',
    );
  } finally {
    busyExtensionId.value = '';
  }
};

const updateExtensionFromCatalog = async (item) => {
  if (busyExtensionId.value || installing.value) return;
  busyExtensionId.value = item.id;
  try {
    const extension = await ExtensionService.UpdateExtensionFromCatalog(item.id, item.latestVersion);
    await Promise.all([
      loadExtensions(),
      loadCatalog(false),
      integrationStore.loadAvailableIntegrations(),
    ]);
    await loadExtensionHealth();
    notificationStore.addNotification(
      t('settings.extensionUpdated'),
      t('settings.extensionReinstalledDescription', { name: extension.manifest.name }),
      'success',
    );
  } catch (error) {
    console.error('Unable to update extension from catalog:', error);
    notificationStore.addNotification(
      t('settings.extensionUpdateFailed'),
      error.message || String(error),
      'error',
    );
  } finally {
    busyExtensionId.value = '';
  }
};

const installExtension = async () => {
  const packagePath = await DialogService.SelectFileDialog(
    t('settings.installExtension'),
    EXTENSION_DIALOG_FILTER,
  );
  if (!packagePath) return;
  await installExtensionPackage(packagePath);
};

const confirmExtensionPackageInstall = (packagePath) => {
  if (!packagePath) return;
  settingsStore.pendingExtensionPackagePath = '';
  const packageName = packagePath.split(/[\\/]/).pop() || packagePath;
  trayStates.popUpModalTitle = t('settings.installExtension');
  trayStates.popUpModalMessage = t('settings.confirmExtensionInstall', { name: packageName });
  trayStates.popUpModalIcon = 'extension';
  trayStates.popUpModalButtons = [t('common.cancel'), t('settings.installExtension')];
  trayStates.popUpModalFunction = async () => {
    trayStates.popUpModalLoading = true;
    try {
      await installExtensionPackage(packagePath);
      desktopModals.disableAllModals();
    } finally {
      trayStates.popUpModalLoading = false;
    }
  };
  desktopModals.setModalVisibility('popUpModal', true);
};

const setExtensionEnabled = async (item) => {
  if (busyExtensionId.value) return;
  busyExtensionId.value = item.id;
  try {
    await ExtensionService.SetExtensionEnabled(item.id, !item.enabled);
    await loadExtensions();
    await integrationStore.loadAvailableIntegrations();
    await loadExtensionHealth();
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
      loadCatalog(false),
      integrationStore.loadAvailableIntegrations(),
    ]);
    await loadExtensionHealth();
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

const openAuthentication = async (item) => {
  if (busyExtensionId.value) return;
  busyExtensionId.value = item.id;
  try {
    if (!item.enabled) {
      await ExtensionService.SetExtensionEnabled(item.id, true);
      await Promise.all([
        loadExtensions(),
        integrationStore.loadAvailableIntegrations(),
      ]);
      await loadExtensionHealth();
    }
    integrationStore.requestAuthentication(item.id);
    desktopModals.setModalVisibility('integrationAuthModal', true);
  } catch (error) {
    console.error('Unable to open extension authentication:', error);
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
      loadCatalog(false),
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
    await integrationStore.initialize();
    await loadCatalog(false);
    await loadExtensions();
    await loadExtensionHealth();
  } catch (error) {
    console.error('Unable to load extensions:', error);
    notificationStore.addNotification(
      t('settings.extensionLoadFailed'),
      error.message || String(error),
      'error',
    );
  } finally {
    isLoading.value = false;
  }
});

watch(
  () => integrationStore.tokens,
  async () => {
    if (!extensions.value.length) return;
    await loadExtensionHealth();
  },
  { deep: true },
);

watch(
  () => settingsStore.pendingExtensionPackagePath,
  (packagePath) => confirmExtensionPackageInstall(packagePath),
  { immediate: true },
);
</script>

<style scoped>
@import "@/assets/desktop.css";

.settings-component-root {
  display: flex;
  flex-direction: column;
  width: 100%;
  height: 100%;
  overflow-y: auto;
  /* border-radius: var(--very-large-radius); */
  box-sizing: border-box;
}

.settings-component-scroll {
  display: flex;
  flex: 1;
  min-height: 100%;
  justify-content: center;
}

.settings-component-container {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-height: 100%;
  max-width: 900px;
  gap: .75rem;
  width: 100%;
  padding-right: .2rem;
  box-sizing: border-box;
}

.settings-component-tabs {
  width: 100%;
  width: min-content;
  display: flex;
  align-items: flex-start;
  background-color: var(--surface-1);
  border-radius: var(--very-large-radius);
  box-sizing: border-box;
  padding: .3rem;
}

.extensions-card {
  width: 100%;
  flex: 1;
  display: flex;
  flex-direction: column;
}

.extensions-card :deep(.settings-card-content) {
  flex: 1;
  display: flex;
  flex-direction: column;
}

.extension-update-badge {
  padding: .2rem .55rem;
  border-radius: var(--small-radius);
  color: var(--online);
  background-color: color-mix(in srgb, var(--online) 14%, transparent);
  font-size: var(--font-size-tiny);
  white-space: nowrap;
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

.extension-header-actions {
  display: flex;
  align-items: center;
  gap: .45rem;
}

.extension-health {
  padding: .2rem .55rem;
  border-radius: var(--small-radius);
  color: var(--text-muted);
  background-color: color-mix(in srgb, var(--text-muted) 12%, transparent);
  font-size: var(--font-size-tiny);
  white-space: nowrap;
}

.extension-error-icon {
  width: 14px;
  height: 14px;
  margin-top: 1px;
  flex-shrink: 0;
}

.extension-health-healthy {
  color: var(--online);
  background-color: color-mix(in srgb, var(--online) 14%, transparent);
}

.extension-health-needs_authentication {
  color: var(--warning);
  background-color: color-mix(in srgb, var(--warning) 14%, transparent);
}

.extension-health-invalid,
.extension-health-unavailable {
  color: var(--danger);
  background-color: color-mix(in srgb, var(--danger) 14%, transparent);
}

.extension-validation-error,
.extension-revoked-warning {
  display: flex;
  align-items: flex-start;
  gap: .45rem;
  width: calc(100% - 2rem);
  margin: 0 1rem .65rem 1rem;
  padding: .5rem .75rem;
  box-sizing: border-box;
  border: 1px solid color-mix(in srgb, var(--danger) 24%, transparent);
  border-radius: var(--normal-radius);
  background-color: color-mix(in srgb, var(--danger) 10%, transparent);
  color: var(--danger);
  font-size: var(--font-size-tiny);
  line-height: 1.4;
}

.extension-revoked-warning {
  border-color: color-mix(in srgb, var(--warning) 28%, transparent);
  background-color: color-mix(in srgb, var(--warning) 10%, transparent);
  color: var(--warning);
}

.extension-incompatible {
  display: block;
  padding-top: .15rem;
  color: var(--warning);
  font-size: var(--font-size-tiny);
}

.extension-hover-actions {
  gap: .35rem;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease-in-out;
}

.extension-hover-actions.always-visible,
:deep(.settings-card-item:hover) .extension-hover-actions,
.extension-hover-actions:focus-within {
  opacity: 1;
  pointer-events: auto;
}

.verification-icon {
  width: 16px;
  height: 16px;
  filter: invert(calc(1 - var(--icon-invert)));
}

.extension-maintainer {
  display: block;
  padding-top: .1rem;
  color: var(--text-faint);
  font-size: var(--font-size-tiny);
}

.extension-empty-state {
  width: 100%;
  flex: 1;
  min-height: 360px;
  display: flex;
  align-items: center;
}

@media (max-height: 720px) {
  .extension-empty-state {
    min-height: 320px;
  }
}
</style>
