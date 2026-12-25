<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
    <div class="settings-component-container">

      <!-- Studio Info -->
      <ProfileCard class="studio-info-card" :title="$t('settings.studioInfo')">
        <div class="header-layout">
          <div class="studio-avatar-column">
            <div class="studio-avatar">
              <img class="studio-avatar-img no-filter" :src="studioLogoUrl" alt="" />
            </div>
            <div v-if="canManageStudioLogo" class="studio-logo-actions studio-hover-action">
              <ActionButton
                :icon="getAppIcon('image-plus')"
                :showLabel="false"
                :ariaLabel="$t('settings.changeLogo')"
                v-tooltip="$t('settings.changeLogo')"
                :disabled="logoBusy"
                :buttonFunction="changeStudioLogo"
              />
              <ActionButton
                v-if="studioInfo?.has_logo"
                class="remove-logo-btn"
                :icon="getAppIcon('image-cancel')"
                :showLabel="false"
                :ariaLabel="$t('settings.removeLogo')"
                v-tooltip="$t('settings.removeLogo')"
                :disabled="logoBusy"
                :buttonFunction="removeStudioLogo"
              />
            </div>
          </div>

          <div class="header-info">
            <div class="profile-name-row">
              <div class="profile-name">{{ studioInfo?.name }}</div>
              <ActionButton
                v-if="!isCloudHosted"
                class="studio-hover-action"
                :icon="getAppIcon('edit')"
                :showLabel="false"
                :ariaLabel="$t('components.profileCard.editSection')"
                v-tooltip="$t('components.profileCard.editSection')"
                :buttonFunction="launchUpdateStudioModal"
              />
            </div>

            <div v-if="studioEntitlements || studioInfo?.hosting_mode" class="meta-info">
              <span v-if="studioEntitlements" class="meta-badge">{{ planLabel }}</span>
              <span v-if="studioEntitlements && studioInfo?.hosting_mode" class="meta-dot">•</span>
              <span v-if="studioInfo?.hosting_mode" class="meta-badge">{{ studioInfo.hosting_mode }}</span>
            </div>

            <div class="studio-details">
              <div v-if="studioInfo?.id" class="info-item" @click="copyStudioId">
                <span>{{ studioInfo.id }}</span>
                <img class="info-icon small-icons" :src="getAppIcon(idCopied ? 'check-circle' : 'copy')">
              </div>

              <div v-if="!isCloudHosted" class="info-item">
                <img class="info-icon small-icons" :src="getAppIcon('website')">
                <span>{{ studioInfo?.url }}</span>
              </div>

              <div v-if="!isCloudHosted" class="info-item">
                <img class="info-icon small-icons" :src="getAppIcon('clustta')">
                <span>{{ serverVersion || $t('common.loading') + '...' }}</span>
              </div>

              <div v-if="negotiatedAPIVersion" class="info-item">
                <img class="info-icon small-icons" :src="getAppIcon('code-bracket')">
                <span>API {{ negotiatedAPIVersion }} [Supports {{ supportedAPIVersions }}]</span>
              </div>

              <div v-if="studioInfo?.project_schema" class="info-item">
                <img class="info-icon small-icons" :src="getAppIcon('database-sync')">
                <span>Project schema {{ studioInfo.project_schema }}</span>
              </div>
            </div>
          </div>
        </div>
      </ProfileCard>

      <!-- Metrics Row -->
      <div v-if="studioEntitlements" class="metrics-row">
        <MetricCard :title="$t('settings.collaborators')" :value="collaboratorsValue" :subtitle="collaboratorsLabel" :icon="getAppIcon('two-persons')" :actionLabel="$t('settings.manage')" :actionFunction="() => openSettingsTab('studiocollaborators')" />

        <MetricCard :title="$t('settings.remoteProjects')" :value="projectsValue" :subtitle="projectsLabel" :icon="getAppIcon('briefcase')" />

        <MetricCard :title="$t('settings.storageUsed')" :value="storageValue" :subtitle="storageLabel" :icon="getAppIcon('floppy-disk')" :percent="storagePercent" :warning="storagePercent >= 90" :actionLabel="!isCloudHosted ? $t('settings.manage') : ''" :actionFunction="() => openSettingsTab('studioprojects')" />

        <MetricCard v-if="studioEntitlements.limits?.ai_credits_monthly > 0" :title="$t('settings.aiCredits')" :value="aiCreditsValue" :subtitle="aiCreditsLabel" :icon="getAppIcon('brain')" />
      </div>

      <!-- Administration Card -->
      <SettingsCard :title="$t('settings.administration')" :items="administrationItems">
        <template #action="{ item }">
          <ActionButton
            :label="item.actionLabel"
            :showIcon="false"
            :buttonFunction="item.action"
          />
        </template>
      </SettingsCard>

      <!-- Danger Zone -->
      <ProfileCard :title="$t('stages.dangerZone')">
        <div class="danger-zone">
          <p class="danger-message">{{ $t('settings.deleteStudioWarning') }}</p>
          <ActionButton :iconAfter="true" :icon="getAppIcon('trash')" :label="$t('settings.deleteStudio')" @click="prepDeleteStudio()" :color="'crimson'" :useBackground="true" />
        </div>
      </ProfileCard>

    </div>
    </div>
  </div>
</template>

<script setup>
// imports
import { ref, computed, onMounted } from "vue";
import { useI18n } from 'vue-i18n';
import { DialogService, StudioService } from "@/services";
import { Browser } from "@wailsio/runtime";

// services
import utils from '@/services/utils';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import MetricCard from '@/instances/desktop/components/MetricCard.vue';
import ProfileCard from '@/instances/desktop/components/ProfileCard.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';

// stores
const entitlementStore = useEntitlementStore();
const iconStore = useIconStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const studioStore = useStudioStore();
const studioLogosStore = useStudioLogosStore();
const settings = useSettingsStore();
const trayStates = useTrayStates();
const { t } = useI18n();

// stores/state imports
import { useProjectStore } from '@/stores/projects';
import { useIconStore } from '@/stores/icons';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useEntitlementStore } from '@/stores/entitlements';
import { useNotificationStore } from '@/stores/notifications';
import { useSettingsStore } from '@/stores/settings';
import { useStudioStore } from '@/stores/studio';
import { useStudioLogosStore } from '@/stores/studioLogos';
import { useTrayStates } from '@/stores/TrayStates';

// refs
const idCopied = ref(false);
const serverVersion = ref("");
const logoBusy = ref(false);

// computed

// Returns the AI credits usage count.
const aiCreditsValue = computed(() => {
  if (!studioEntitlements.value) return '0';
  return String(studioEntitlements.value.usage?.ai_credits_used || 0);
});

// Returns a formatted AI credits usage label.
const aiCreditsLabel = computed(() => {
  if (!studioEntitlements.value) return '';
  const limit = studioEntitlements.value.limits?.ai_credits_monthly || 0;
  return t('settings.aiCreditsOf', { used: aiCreditsValue.value, limit });
});

// Returns the collaborators count.
const collaboratorsValue = computed(() => {
  return String(studioStore.studioUsers?.length || 0);
});

// Returns a formatted collaborators usage label.
const collaboratorsLabel = computed(() => {
  const limit = studioEntitlements.value?.limits?.max_collaborators;
  if (!limit || limit <= 0) return '';
  return t('settings.collaboratorsOf', { used: collaboratorsValue.value, limit });
});

// Returns whether the studio is cloud-hosted.
const isCloudHosted = computed(() => {
  return studioInfo.value?.hosting_mode === 'cloud';
});

const canManageStudioLogo = computed(() => {
  return Boolean(
    studioStore.isStudioAdmin
    && studioInfo.value?.id
    && studioInfo.value?.name !== 'Personal'
    && studioInfo.value?.hosting_mode !== 'shared_personal'
  );
});

const studioLogoUrl = computed(() => {
  return studioLogosStore.resolveStudioAvatar(studioInfo.value);
});

// Returns the project count.
const projectsValue = computed(() => {
  if (!studioEntitlements.value) return '0';
  if (studioEntitlements.value.usage_unavailable) return t('settings.unavailable');
  return String(studioEntitlements.value.usage?.project_count || 0);
});

// Returns a formatted projects usage label.
const projectsLabel = computed(() => {
  const limit = studioEntitlements.value?.limits?.max_remote_projects;
  if (!limit || limit <= 0) return '';
  return t('settings.projectsOf', { used: projectsValue.value, limit });
});

// Returns a formatted plan label from a snake_case plan name.
const planLabel = computed(() => {
  if (!studioEntitlements.value) return '';
  const plan = studioEntitlements.value.plan || 'free';
  return plan.replace(/_/g, ' ').replace(/\b\w/g, c => c.toUpperCase());
});

const billingStatusText = computed(() => {
  const subscription = studioEntitlements.value;
  if (!subscription) return t('settings.manageBilling');
  if (subscription.access_status === 'grace') return 'Payment failed - update the payment method to avoid suspension.';
  if (subscription.access_status === 'suspended') return 'Subscription suspended - update billing to restore access.';
  if (subscription.cancel_at_period_end) {
    return `Cancels ${formatBillingDate(subscription.current_period_end)}.`;
  }
  if (subscription.current_period_end) {
    return `Renews ${formatBillingDate(subscription.current_period_end)}.`;
  }
  return t('settings.manageBilling');
});
const administrationItems = computed(() => {
  if (!isCloudHosted.value || !studioStore.isStudioAdmin) return [];
  const items = [
    {
      id: 'billing',
      icon: getAppIcon('credit-card'),
      label: t('settings.billing'),
      description: billingStatusText.value,
      actionLabel: t('settings.manageBilling'),
      action: openBillingPortal,
    },
  ];
  if (studioEntitlements.value?.plan === 'free') return items;
  const cancellationPending = studioEntitlements.value?.cancel_at_period_end;
  items.push({
    id: 'subscription-cancellation',
    icon: getAppIcon(cancellationPending ? 'refresh' : 'close-circle'),
    label: cancellationPending ? 'Keep subscription' : 'Cancel subscription',
    description: cancellationPending
      ? 'Continue the subscription beyond the current billing period.'
      : 'Your plan remains available until the end of the billing period.',
    actionLabel: cancellationPending ? 'Keep subscription' : 'Cancel subscription',
    action: toggleSubscriptionCancellation,
  });
  return items;
});

// Returns the storage usage as a percentage (0–100).
const storagePercent = computed(() => {
  if (!studioEntitlements.value) return -1;
  if (studioEntitlements.value.usage_unavailable) return -1;
  const limit = studioEntitlements.value.limits?.storage_bytes;
  if (!limit || limit <= 0) return -1;
  const used = studioEntitlements.value.usage?.storage_bytes || 0;
  return Math.min((used / limit) * 100, 100);
});

// Returns the formatted storage usage value.
const storageValue = computed(() => {
  if (!studioEntitlements.value) return '0 B';
  if (studioEntitlements.value.usage_unavailable) return t('settings.unavailable');
  return utils.formatBytes(studioEntitlements.value.usage?.storage_bytes || 0, 2);
});

// Returns a formatted storage usage label.
const storageLabel = computed(() => {
  if (!studioEntitlements.value) return '';
  if (studioEntitlements.value.usage_unavailable) return '';
  const limit = studioEntitlements.value.limits?.storage_bytes;
  if (!limit || limit <= 0) return '';
  const used = studioEntitlements.value.usage?.storage_bytes || 0;
  const available = studioEntitlements.value.usage?.storage_available_bytes || Math.max(limit - used, 0);
  return `${utils.formatBytes(available, 0)} available`;
});

// Returns the cached entitlement bundle for the selected studio.
const studioEntitlements = computed(() => {
  const id = studioInfo.value?.id;
  if (!id) return null;
  return entitlementStore.studioEntitlements[id] || null;
});

// Returns the selected studio metadata.
const studioInfo = computed(() => {
  return projectStore.selectedStudio;
});

const negotiatedAPIVersion = computed(() => {
  return studioInfo.value?.api_version || '';
});

const supportedAPIVersions = computed(() => {
  const versions = studioInfo.value?.api?.supported_versions;
  return Array.isArray(versions) && versions.length ? versions.join(', ') : negotiatedAPIVersion.value;
});

// methods

// Copies the studio ID to the clipboard.
const copyStudioId = async () => {
  if (!studioInfo.value?.id) return;
  await navigator.clipboard.writeText(studioInfo.value.id);
  notificationStore.addNotification(t('common.copied'), t('settings.studioIdCopied'), 'success');
  idCopied.value = true;
  setTimeout(() => { idCopied.value = false; }, 2000);
};

// Fetches the studio server version.
const fetchServerVersion = async () => {
  try {
    const studioUrl = await projectStore.resolveStudioUrl();
    if (!studioUrl) {
      serverVersion.value = t('settings.noStudioConnected');
      return;
    }
    const version = await StudioService.GetServerVersion(studioUrl);
    serverVersion.value = version || t('settings.unknown');
  } catch (error) {
    serverVersion.value = t('settings.unavailable');
  }
};

// Returns the resolved icon path for an icon name.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

const formatBillingDate = (timestamp) => {
  if (!timestamp) return 'at the end of the billing period';
  return new Date(timestamp * 1000).toLocaleDateString();
};

// Opens the update studio modal.
const launchUpdateStudioModal = () => {
  modals.setModalVisibility('updateStudioModal', true);
};

const changeStudioLogo = async () => {
  const studio = studioInfo.value;
  if (!studio?.id || logoBusy.value) return;
  try {
    const filePath = await DialogService.SelectFileDialog(t('settings.selectStudioLogo'), '*.png;*.jpg;*.jpeg');
    if (!filePath) return;
    logoBusy.value = true;
    const studioUrl = isCloudHosted.value ? '' : (await projectStore.resolveStudioUrl() || studio.url || '');
    const meta = await StudioService.UploadStudioLogo(studio.id, studioUrl, studio.hosting_mode || '', filePath);
    await studioLogosStore.applyLogoMeta(studio.id, meta, studioUrl);
    notificationStore.addNotification(t('settings.logoUpdated'), t('settings.logoUpdatedBody'), 'success');
  } catch (error) {
    const message = String(error?.message || error || '');
    const detail = message.includes('does not support custom logos')
      ? t('settings.logoUnsupported')
      : (message || t('settings.logoUpdateFailed'));
    notificationStore.addNotification(t('settings.logoUpdateFailed'), detail, 'error');
  } finally {
    logoBusy.value = false;
  }
};

const removeStudioLogo = async () => {
  const studio = studioInfo.value;
  if (!studio?.id || logoBusy.value) return;
  try {
    logoBusy.value = true;
    const studioUrl = isCloudHosted.value ? '' : (await projectStore.resolveStudioUrl() || studio.url || '');
    const meta = await StudioService.DeleteStudioLogo(studio.id, studioUrl, studio.hosting_mode || '');
    await studioLogosStore.applyLogoMeta(studio.id, meta, studioUrl);
    notificationStore.addNotification(t('settings.logoRemoved'), t('settings.logoRemovedBody'), 'success');
  } catch (error) {
    const message = String(error?.message || error || '');
    const detail = message.includes('does not support custom logos')
      ? t('settings.logoUnsupported')
      : (message || t('settings.logoRemoveFailed'));
    notificationStore.addNotification(t('settings.logoRemoveFailed'), detail, 'error');
  } finally {
    logoBusy.value = false;
  }
};

// Opens the Stripe billing portal in the system browser.
const openBillingPortal = async () => {
  const portalUrl = await entitlementStore.openBillingPortal(studioInfo.value?.id || '');
  if (portalUrl) {
    Browser.OpenURL(portalUrl);
    return;
  }
  notificationStore.addNotification('Billing unavailable', 'Failed to open the billing portal.', 'error');
};

const toggleSubscriptionCancellation = async () => {
  const studioId = studioInfo.value?.id;
  if (!studioId) return;
  const shouldResume = studioEntitlements.value?.cancel_at_period_end;
  if (!shouldResume) {
    trayStates.popUpModalIcon = 'close-circle';
    trayStates.popUpModalTitle = 'Cancel studio subscription?';
    trayStates.popUpModalMessage = 'The studio remains active until the end of the current billing period. You can reverse this before then.';
    trayStates.popUpModalFunction = updateSubscriptionCancellation;
    modals.setModalVisibility('popUpModal', true);
    return;
  }
  await updateSubscriptionCancellation();
};

const updateSubscriptionCancellation = async () => {
  const studioId = studioInfo.value?.id;
  if (!studioId) return;
  const shouldResume = studioEntitlements.value?.cancel_at_period_end;
  const success = shouldResume
    ? await entitlementStore.resumeSubscription(studioId)
    : await entitlementStore.cancelSubscription(studioId);
  if (!success) {
    notificationStore.addNotification('Subscription unchanged', 'Please try again or manage billing in Stripe.', 'error');
    return;
  }
  notificationStore.addNotification(
    shouldResume ? 'Subscription resumed' : 'Cancellation scheduled',
    shouldResume ? 'Your subscription will continue.' : 'Your plan remains active until the end of the billing period.',
    'success',
  );
  modals.setModalVisibility('popUpModal', false);
};

// Prepares the delete studio confirmation.
const prepDeleteStudio = () => {
  modals.setModalVisibility('deleteStudioModal', true);
};

// Navigates to another Studio Settings tab from a metric card.
const openSettingsTab = (tab) => {
  settings.setModalVisibility(tab, true);
};

// lifecycle hooks
onMounted(async () => {
  if (!isCloudHosted.value) {
    try {
      await projectStore.ensureStudioCapabilities();
    } catch (error) {
      console.warn('Unable to refresh Studio API metadata:', error);
    }
    await fetchServerVersion();
  }
  const studioId = studioInfo.value?.id;
  if (studioId) {
    await studioStore.getStudioUsers();
    if (isCloudHosted.value) {
      await entitlementStore.fetchStudioEntitlements(studioId);
    } else {
      await entitlementStore.fetchPrivateStudioUsage(studioInfo.value);
    }
  }
});
</script>


<style scoped>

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
  width: 4px;
}

.settings-component-root::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.settings-component-root::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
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

/* Studio Info Header — matches UserProfile header-layout */
.header-layout {
  display: flex;
  flex-direction: row;
  gap: 1.5rem;
  align-items: flex-start;
}

.studio-avatar-column {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.5rem;
}

.studio-logo-actions {
  display: flex;
  flex-direction: row;
  align-items: center;
  justify-content: center;
  gap: 0.25rem;
}

.studio-hover-action {
  opacity: 0;
  pointer-events: none;
  transition: opacity 0.15s ease;
}

.studio-info-card:hover .studio-hover-action {
  opacity: 1;
  pointer-events: auto;
}

.remove-logo-btn :deep(img) {
  filter: brightness(0) saturate(100%) invert(31%) sepia(88%) saturate(2800%) hue-rotate(341deg) brightness(95%) contrast(96%) !important;
}

.studio-avatar {
  width: 80px;
  height: 80px;
  min-width: 80px;
  border-radius: var(--large-radius);
  overflow: hidden;
  background-color: var(--surface-2);
  display: flex;
  align-items: center;
  justify-content: center;
}

.studio-avatar-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.studio-avatar-icon {
  width: 44px;
  height: 44px;
  opacity: 0.9;
}

.header-info {
  flex: 1;
  width: 100%;
}

.profile-name-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.profile-name {
  font-size: 2rem;
  font-weight: 500;
  margin: 0 0 0.25rem 0;
  color: var(--text);
}

.meta-info {
  display: flex;
  flex-wrap: wrap;
  gap: 0.75rem;
  align-items: center;
  margin-bottom: 0.25rem;
}

.meta-badge {
  font-size: 0.875rem;
  color: var(--text-muted);
  text-transform: capitalize;
}

.meta-dot {
  font-size: 0.875rem;
  color: var(--text-muted);
  opacity: 0.6;
}

.studio-details {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
}

.info-item {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  color: var(--text-muted);
  font-size: 0.875rem;
  cursor: pointer;
}

.info-icon {
  width: 16px;
  height: 16px;
  opacity: 0.7;
}

/* Metrics Row */
.metrics-row {
  display: flex;
  gap: 1rem;
}

/* Danger Zone */
.danger-zone {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  padding: 1rem;
  background-color: rgba(220, 38, 38, 0.1);
  border-radius: var(--normal-radius);
  border: 1px solid rgba(220, 38, 38, 0.3);
}

.danger-message {
  color: var(--text);
  margin: 0;
  font-size: 0.875rem;
}

</style>
