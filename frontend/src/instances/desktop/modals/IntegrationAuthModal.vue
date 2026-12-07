<template>
  <div class="modal-container" v-stop-propagation v-esc="closeModal" v-return="handleEnterKey">
    <HeaderArea :title="title" :icon="headerIcon" />

    <div class="general-container">
      <!-- Integration Selection -->
      <div v-if="!selectedIntegration" class="integration-list">
        <div v-for="integration in availableIntegrations" :key="integration.id" class="integration-item"
          :class="{ 'authenticated': isAuthenticated(integration.id) }" v-stop-propagation @click="selectIntegration(integration)">
          <img :src="getAppIcon(integration.icon)" :alt="integration.name" class="integration-icon" />
          <div class="integration-info">
            <span class="integration-name">{{ integration.name }}</span>
            <span class="integration-desc">{{ integration.description }}</span>
          </div>
          <span v-if="isAuthenticated(integration.id)" class="auth-status">Connected</span>
        </div>
      </div>

      <!-- Authentication Form -->
      <div v-else class="auth-form">
        <div v-if="hasDevelopmentEndpoint" class="environment-selector">
          <span :class="{ 'environment-active': !useDevelopment }">Live</span>
          <ToggleSwitch :switchValueProp="useDevelopment" @click="toggleEnvironment" />
          <span :class="{ 'environment-active': useDevelopment }">Development</span>
        </div>
        <FormInput v-model="apiUrl" placeholder="Server URL" needsValidation
          :valid="isApiUrlValid" :showValidation="!!apiUrl" :error="apiUrlError"
          :readonly="usesFixedEndpoint" />
        <div v-if="usesCredentialAuthentication" class="form-fields">
          <FormInput v-if="selectedIntegration.auth_type === 'password'" v-model="email" placeholder="Email address" needsValidation :valid="isEmailValid"
            :showValidation="!!email" />
          <FormInput v-if="selectedIntegration.auth_type === 'password'" v-model="password" placeholder="Password" isSecret />
          <FormInput v-else v-model="apiKey" placeholder="API key or access token" isSecret />
        </div>

        <!-- OAuth Info -->
        <div v-else-if="usesBrowserAuthentication" class="oauth-info">
          <p>Click the button below to authorize with {{ selectedIntegration.name }}.</p>
          <p class="oauth-note">You'll be redirected to {{ selectedIntegration.name }} to grant access.</p>
        </div>

        <div class="pop-up-actions">
          <GeneralButton :label="$t('common.back')" :fullWidth="true" :buttonFunction="clearSelection" :colored="false" />
          <GeneralButton v-if="usesCredentialAuthentication" :label="isAuthenticated(selectedIntegration.id) ? 'Reconnect' : 'Connect'"
            :fullWidth="true" @click="authenticate" :isActive="canAuthenticate" :loading="isAuthenticating" />
          <GeneralButton v-else :label="'Authorize'" :fullWidth="true" @click="startOAuth"
            :isActive="canAuthenticate" :loading="isAuthenticating" />
        </div>

        <!-- Disconnect Option -->
        <div v-if="isAuthenticated(selectedIntegration.id)" class="disconnect-section">
          <ActionButton :icon="getAppIcon('plug-cancel')" :label="'Disconnect'" :buttonFunction="disconnect" />
        </div>
      </div>

      <!-- Close Button (when showing list) -->
      <div v-if="!selectedIntegration" class="pop-up-actions">
        <GeneralButton :label="$t('common.close')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" />
      </div>
    </div>
  </div>
</template>

<script setup>
// imports
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import FormInput from '@/instances/desktop/components/FormInput.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';

// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useIntegrationStore } from '@/stores/integrations';
import { useNotificationStore } from '@/stores/notifications';
import { useTrayStates } from '@/stores/TrayStates';

const { t } = useI18n();
const iconStore = useIconStore();
const integrationStore = useIntegrationStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const trayStates = useTrayStates();

// refs
const apiUrl = ref('');
const apiUrlError = ref('');
const apiKey = ref('');
const email = ref('');
const isAuthenticating = ref(false);
const password = ref('');
const selectedIntegration = ref(null);
const useDevelopment = ref(false);

// computed
const title = computed(() => {
  if (selectedIntegration.value) {
    return selectedIntegration.value.name;
  }
  return 'Connect Integration';
});

const availableIntegrations = computed(() => integrationStore.availableIntegrations);

const usesBrowserAuthentication = computed(() => {
  return ['oauth', 'oauth2', 'oidc'].includes(selectedIntegration.value?.auth_type);
});

const usesCredentialAuthentication = computed(() => {
  return ['password', 'token'].includes(selectedIntegration.value?.auth_type);
});

const usesFixedEndpoint = computed(() => {
  return !!selectedIntegration.value?.api_url;
});

const hasDevelopmentEndpoint = computed(() => {
  return !!selectedIntegration.value?.development_api_url;
});

const headerIcon = computed(() => {
  if (selectedIntegration.value) {
    return selectedIntegration.value.icon;
  }
  return 'plug';
});

// Validates the API URL format.
const isApiUrlValid = computed(() => {
  if (!apiUrl.value) return false;
  const urlRegex = /^https?:\/\/.+/;
  return urlRegex.test(apiUrl.value.trim());
});

// Validates the email format.
const isEmailValid = computed(() => {
  if (!email.value) return false;
  const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
  return emailRegex.test(email.value);
});

// Checks if form can be submitted.
const canAuthenticate = computed(() => {
  if (!selectedIntegration.value || !isApiUrlValid.value) return false;
  if (usesBrowserAuthentication.value) return true;
  if (selectedIntegration.value.auth_type === 'token') return apiKey.value.length > 0;
  return isEmailValid.value && password.value.length > 0;
});

// methods
// Authenticates with the selected integration.
const authenticate = async () => {
  if (!canAuthenticate.value) return;

  isAuthenticating.value = true;
  try {
    const result = await integrationStore.authenticate(selectedIntegration.value.id, {
      api_url: apiUrl.value.trim(),
      environment: useDevelopment.value ? 'development' : 'live',
      email: email.value,
      password: password.value,
      api_key: apiKey.value,
    });

    if (result.success) {
      notificationStore.addNotification('Connected to ' + selectedIntegration.value.name, '', 'success');
      const returnTo = integrationStore.authenticationRequest?.returnTo;
      integrationStore.clearAuthenticationRequest();
      if (returnTo) {
        modals.setModalVisibility(returnTo, true);
        return;
      }
      clearSelection();
    }
  } finally {
    isAuthenticating.value = false;
  }
};

// Clears the selected integration.
const clearSelection = () => {
  selectedIntegration.value = null;
  apiUrl.value = '';
  apiKey.value = '';
  email.value = '';
  password.value = '';
  apiUrlError.value = '';
  useDevelopment.value = false;
};

// Closes the modal.
const closeModal = () => {
  integrationStore.clearAuthenticationRequest();
  modals.disableAllModals();
};

// Confirms account-level credential removal.
const disconnect = () => {
  const integration = selectedIntegration.value;
  trayStates.popUpModalTitle = t('integrations.disconnectTitle', { name: integration.name });
  trayStates.popUpModalMessage = t('integrations.disconnectMessage', { name: integration.name });
  trayStates.popUpModalIcon = 'plug-cancel';
  trayStates.popUpModalButtons = ['Cancel', t('integrations.disconnectAccount')];
  trayStates.popUpModalFunction = async () => {
    try {
      await integrationStore.disconnect(integration.id);
      notificationStore.addNotification(`Disconnected from ${integration.name}`, '', 'success');
      integrationStore.clearAuthenticationRequest();
      modals.disableAllModals();
    } catch (error) {
      notificationStore.addNotification(`Failed to disconnect ${integration.name}`, error.message || '', 'error');
    }
  };
  modals.setModalVisibility('popUpModal', true);
};

// Returns the app icon path.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Handles enter key press.
const handleEnterKey = (event) => {
  if (event.key === 'Enter' && selectedIntegration.value && canAuthenticate.value) {
    authenticate();
  }
};

// Checks if authenticated with integration.
const isAuthenticated = (integrationId) => {
  return integrationStore.isAuthenticated(integrationId);
};

// Selects an integration for authentication.
const selectIntegration = (integration) => {
  selectedIntegration.value = integration;
  const existingUrl = integrationStore.getApiUrl(integration.id);
  useDevelopment.value = !!integration.development_api_url
    && existingUrl === integration.development_api_url;
  apiUrl.value = existingUrl
    || integration.api_url
    || '';
};

const toggleEnvironment = () => {
  if (!hasDevelopmentEndpoint.value || isAuthenticating.value) return;
  useDevelopment.value = !useDevelopment.value;
  apiUrl.value = useDevelopment.value
    ? selectedIntegration.value.development_api_url
    : selectedIntegration.value.api_url;
};

// Starts OAuth flow.
const startOAuth = async () => {
  await authenticate();
};

// lifecycle
onMounted(async () => {
  await integrationStore.initialize();
  const requestedId = integrationStore.authenticationRequest?.integrationId;
  const requestedIntegration = availableIntegrations.value.find(integration => integration.id === requestedId);
  if (requestedIntegration) selectIntegration(requestedIntegration);
});
</script>

<style scoped>
.integration-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.integration-item {
  display: flex;
  align-items: center;
  gap: .5rem;
  padding: 1rem 1rem;
  border-radius: var(--large-radius);
  background-color: var(--surface-2);
  outline: var(--transparent-line);
  outline-offset: -1px;
  cursor: pointer;
  transition: all 0.2s ease-in-out;
}

.integration-item:hover {
  background-color: var(--surface-3);
  border-radius: var(--small-radius);
}

.integration-item.authenticated {
  outline: 1px solid var(--accent-primary);
}

.integration-icon {
  width: 32px;
  height: 32px;
  object-fit: contain;
  filter: invert(100%);
}

[data-theme="dark"] .integration-icon {
  filter: none;
}

.integration-info {
  display: flex;
  flex-direction: column;
  flex: 1;
}

.integration-name {
  font-weight: 500;
  color: var(--text);
}

.integration-desc {
  font-size: 12px;
  color: var(--text);
}

.auth-status {
  font-size: 11px;
  color: var(--online);
  padding: 2px 8px;
  border-radius: var(--small-radius);
  font-weight: 500;
}

.auth-form {
  display: flex;
  flex-direction: column;
  gap: .65rem;
  width: 100%;
}

.form-fields {
  display: flex;
  flex-direction: column;
  gap: .65rem;
}

.oauth-info {
  text-align: center;
  padding: .5rem 1rem;
  color: var(--text);
}

.oauth-info p {
  margin: 0;
}

.oauth-note {
  font-size: 12px;
  margin-top: .35rem !important;
}

.environment-selector {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: .5rem;
  color: var(--text-muted);
  font-size: var(--font-size-small);
}

.environment-active {
  color: var(--text);
}

.auth-form :deep(.form-group) {
  margin-bottom: 0;
}

.disconnect-section {
  display: flex;
  justify-content: center;
  padding-top: 12px;
  border-top: 1px solid var(--border-primary);
}
</style>
