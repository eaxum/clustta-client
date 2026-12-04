<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
      <div class="settings-component-container">
        <SettingsCard :title="$t('settings.authentication')" :items="policyItems">
          <template #action="{ item }">
            <div v-stop-propagation>
              <ToggleSwitch :switchValueProp="item.enabled" @click="togglePolicy(item.id)" />
            </div>
          </template>

          <div v-if="enabledProviders.length" class="default-provider">
            <span>{{ $t('settings.defaultProvider') }}</span>
            <DropDownBox
              :items="providerOptions"
              :selectedItem="authentication.policy.default_provider_id"
              :onSelect="setDefaultProvider"
              :placeHolder="$t('settings.selectProvider')"
            />
          </div>
        </SettingsCard>

        <SettingsCard :title="$t('settings.oidcProviders')" :description="providerLimitDescription" :items="providerItems">
          <template #header-action>
            <ActionButton :label="$t('settings.addProvider')" :showIcon="false" :buttonFunction="newProvider" />
          </template>

          <template #action="{ item }">
            <div v-stop-propagation>
              <ToggleSwitch :switchValueProp="item.provider.enabled" @click="toggleProvider(item.provider)" />
            </div>
            <ActionButton :label="$t('common.configure')" :showIcon="false" :buttonFunction="() => editProvider(item.provider)" />
            <ActionButton :icon="getAppIcon('trash')" :showLabel="false" useDanger useOutline :buttonFunction="() => deleteProvider(item.provider)" />
          </template>

          <div v-if="!providerItems.length && !loading" class="empty-state">
            {{ $t('settings.noOidcProviders') }}
          </div>
        </SettingsCard>

        <SettingsCard v-if="editingProvider" :title="providerFormTitle">
          <div class="provider-form">
            <FormInput v-model="editingProvider.display_name" :label="$t('settings.providerName')" labelTop />
            <FormInput v-model="editingProvider.slug" :label="$t('settings.providerSlug')" labelTop />
            <FormInput v-model="editingProvider.issuer_url" :label="$t('settings.issuerUrl')" labelTop />
            <FormInput v-model="editingProvider.client_id" :label="$t('settings.clientId')" labelTop />
            <FormInput v-model="editingProvider.client_secret" :label="$t('settings.clientSecret')" :placeholder="clientSecretPlaceholder" isSecret labelTop />
            <FormInput v-model="editingProvider.scopes" :label="$t('settings.oidcScopes')" labelTop />

            <div class="form-field">
              <span>{{ $t('settings.provisioningMode') }}</span>
              <DropDownBox
                :items="provisioningOptions"
                :selectedItem="editingProvider.provisioning_mode"
                :onSelect="setProvisioningMode"
              />
            </div>

            <div v-if="formError" class="error-message">{{ formError }}</div>

            <div class="form-actions">
              <GeneralButton :label="$t('common.cancel')" :buttonFunction="cancelEdit" :colored="false" />
              <GeneralButton v-if="editingProvider.id" :label="$t('settings.testConnection')" :buttonFunction="testProvider" :colored="false" />
              <GeneralButton :label="$t('common.save')" :buttonFunction="saveProvider" :loading="saving" />
            </div>
          </div>
        </SettingsCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import FormInput from '@/instances/desktop/components/FormInput.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import { StudioService } from '@/services';
import { useIconStore } from '@/stores/icons';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useProjectStore } from '@/stores/projects';
import { useTrayStates } from '@/stores/TrayStates';

const desktopModals = useDesktopModalStore();
const iconStore = useIconStore();
const projectStore = useProjectStore();
const trayStates = useTrayStates();
const { t } = useI18n();

const authentication = ref({
  providers: [],
  policy: {
    local_login_enabled: true,
    registration_enabled: true,
    default_provider_id: '',
  },
  multiple_providers_allowed: false,
});
const editingProvider = ref(null);
const formError = ref('');
const loading = ref(false);
const saving = ref(false);
const studioURL = ref('');

const enabledProviders = computed(() => authentication.value.providers.filter((provider) => provider.enabled));
const policyItems = computed(() => [
  {
    id: 'local_login_enabled',
    label: t('settings.localPasswordLogin'),
    description: t('settings.localPasswordLoginDescription'),
    enabled: authentication.value.policy.local_login_enabled,
  },
  {
    id: 'registration_enabled',
    label: t('settings.localRegistration'),
    description: t('settings.localRegistrationDescription'),
    enabled: authentication.value.policy.registration_enabled,
  },
]);
const providerItems = computed(() => authentication.value.providers.map((provider) => ({
  id: provider.id,
  label: provider.display_name,
  description: provider.issuer_url,
  icon: getAppIcon('key'),
  provider,
})));
const providerOptions = computed(() => enabledProviders.value.map((provider) => ({
  name: provider.display_name,
  selectionValue: provider.id,
})));
const provisioningOptions = [
  { name: 'Invitation only', selectionValue: 'invitation_only' },
  { name: 'Just in time', selectionValue: 'just_in_time' },
];
const providerFormTitle = computed(() => editingProvider.value?.id ? t('settings.editProvider') : t('settings.addProvider'));
const clientSecretPlaceholder = computed(() => editingProvider.value?.has_client_secret ? t('settings.keepExistingSecret') : '');
const providerLimitDescription = computed(() => authentication.value.multiple_providers_allowed
  ? t('settings.multipleProvidersAvailable')
  : t('settings.oneProviderLimit'));

const getAppIcon = (name) => iconStore.getAppIcon(name);

const loadAuthentication = async () => {
  loading.value = true;
  try {
    studioURL.value = await projectStore.resolveStudioUrl();
    authentication.value = await StudioService.GetStudioAuthentication(studioURL.value);
  } catch (error) {
    formError.value = error.message || String(error);
  } finally {
    loading.value = false;
  }
};

const savePolicy = async () => {
  authentication.value.policy = await StudioService.SaveStudioAuthenticationPolicy(
    studioURL.value,
    authentication.value.policy,
  );
};

const togglePolicy = async (key) => {
  const previous = authentication.value.policy[key];
  authentication.value.policy[key] = !previous;
  try {
    await savePolicy();
  } catch (error) {
    authentication.value.policy[key] = previous;
    formError.value = error.message || String(error);
  }
};

const setDefaultProvider = async (providerID) => {
  authentication.value.policy.default_provider_id = providerID;
  try {
    await savePolicy();
  } catch (error) {
    formError.value = error.message || String(error);
    await loadAuthentication();
  }
};

const newProvider = () => {
  editingProvider.value = {
    id: '',
    slug: '',
    display_name: '',
    issuer_url: '',
    client_id: '',
    client_secret: '',
    scopes: 'openid email profile',
    enabled: false,
    provisioning_mode: 'invitation_only',
  };
  formError.value = '';
};

const editProvider = (provider) => {
  editingProvider.value = { ...provider, client_secret: '' };
  formError.value = '';
};

const cancelEdit = () => {
  editingProvider.value = null;
  formError.value = '';
};

const setProvisioningMode = (mode) => {
  editingProvider.value.provisioning_mode = mode;
};

const saveProvider = async () => {
  if (saving.value) return;
  saving.value = true;
  formError.value = '';
  try {
    await StudioService.SaveStudioAuthenticationProvider(studioURL.value, editingProvider.value);
    cancelEdit();
    await loadAuthentication();
  } catch (error) {
    formError.value = error.message || String(error);
  } finally {
    saving.value = false;
  }
};

const toggleProvider = async (provider) => {
  try {
    await StudioService.SaveStudioAuthenticationProvider(studioURL.value, {
      ...provider,
      enabled: !provider.enabled,
    });
    await loadAuthentication();
  } catch (error) {
    formError.value = error.message || String(error);
  }
};

const deleteProvider = (provider) => {
  trayStates.popUpModalTitle = `${t('common.delete')} "${provider.display_name}"?`;
  trayStates.popUpModalMessage = t('settings.confirmDeleteProvider');
  trayStates.popUpModalIcon = 'trash';
  trayStates.popUpModalFunction = async () => {
    try {
      await StudioService.DeleteStudioAuthenticationProvider(studioURL.value, provider.id);
      await loadAuthentication();
    } catch (error) {
      formError.value = error.message || String(error);
    } finally {
      desktopModals.setModalVisibility('popUpModal', false);
    }
  };
  desktopModals.setModalVisibility('popUpModal', true);
};

const testProvider = async () => {
  try {
    await StudioService.TestStudioAuthenticationProvider(studioURL.value, editingProvider.value.id);
    formError.value = t('settings.providerConnectionSuccessful');
  } catch (error) {
    formError.value = error.message || String(error);
  }
};

onMounted(loadAuthentication);
</script>

<style scoped>
@import "@/assets/desktop.css";

.settings-component-root {
  width: 100%;
  height: 100%;
  overflow-y: auto;
}

.settings-component-scroll {
  display: flex;
  justify-content: center;
}

.settings-component-container {
  display: flex;
  width: 100%;
  flex-direction: column;
  gap: 1.5rem;
  padding-right: .2rem;
  box-sizing: border-box;
}

.default-provider,
.form-field {
  display: flex;
  align-items: center;
  gap: 1rem;
  padding: .75rem 1rem;
}

.default-provider > span,
.form-field > span {
  min-width: 150px;
}

.provider-form {
  display: flex;
  flex-direction: column;
  gap: .75rem;
  padding: 1rem;
}

.form-actions {
  display: flex;
  justify-content: flex-end;
  gap: .5rem;
}

.empty-state,
.error-message {
  padding: 1rem;
  color: var(--text-muted);
}
</style>
