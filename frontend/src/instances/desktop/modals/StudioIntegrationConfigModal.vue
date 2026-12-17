<template>
  <div class="modal-container" v-stop-propagation v-esc="closeModal" v-return="handleEnterKey">
    <HeaderArea :title="modalTitle" :icon="getAppIcon(integrationIcon)" :showSearch="false" />

    <div class="general-container">

      <div v-if="bannerError" class="error-banner">{{ bannerError }}</div>

      <p class="card-help">{{ helpText }}</p>

      <template v-if="isKitsu">
        <div class="input-section">
          <FormInput v-model="form.api_url" @input="onApiUrlInput" placeholder="https://your-studio.cg-wire.com" :error="errors.api_url" :needsValidation="true" :showValidation="!!form.api_url" :valid="!errors.api_url && !!form.api_url" :labelTop="true" />
        </div>

        <div class="input-section">
          <FormInput v-model="form.email" @input="onEmailInput" placeholder="bots@studio.com" type="email" :error="errors.email" :needsValidation="true" :showValidation="!!form.email" :valid="!errors.email && !!form.email" :labelTop="true" />
        </div>

        <div class="input-section">
          <FormInput v-model="form.password" @input="clearSaveError" :placeholder="passwordPlaceholder" :isSecret="true" :labelTop="true" />
        </div>
      </template>

      <template v-else-if="isWebhookOrBot">
        <div class="input-section">
          <FormInput
            v-model="form.api_url"
            @input="onApiUrlInput"
            :label="$t('settings.webhookUrlLabel')"
            :placeholder="webhookPlaceholder"
            :error="errors.api_url"
            :needsValidation="true"
            :showValidation="!!form.api_url"
            :valid="!errors.api_url && !!form.api_url"
            :labelTop="true"
          />
        </div>

        <div class="input-section">
          <FormInput
            v-model="form.password"
            @input="clearSaveError"
            :label="$t('settings.botTokenLabel')"
            :placeholder="botTokenPlaceholder"
            :isSecret="true"
            :labelTop="true"
          />
        </div>
      </template>

      <div class="pop-up-actions">
        <GeneralButton :label="$t('common.close')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" :isActive="!isBusy" />

        <GeneralButton
          v-if="!isKitsu"
          :label="$t('settings.testConnection')"
          :fullWidth="true"
          :buttonFunction="onTest"
          :colored="false"
          :isActive="canTest && !isBusy"
          :loading="integrationStore.isTestingStudioConfig"
        />

        <GeneralButton :label="$t('common.save')" :fullWidth="true" :buttonFunction="onSave" :isActive="canSubmit && !isBusy" :loading="integrationStore.isSavingStudioConfig" />
      </div>

    </div>
  </div>
</template>

<script setup>
// imports
import { computed, onMounted, reactive } from 'vue';
import { useI18n } from 'vue-i18n';

// components
import FormInput from '@/instances/desktop/components/FormInput.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';

// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useIntegrationStore } from '@/stores/integrations';
import { useProjectStore } from '@/stores/projects';

const iconStore = useIconStore();
const integrationStore = useIntegrationStore();
const modals = useDesktopModalStore();
const projectStore = useProjectStore();
const { t } = useI18n();

// refs
const form = reactive({ api_url: '', email: '', password: '', enabled: true });
const errors = reactive({ api_url: '', email: '' });

// computed
const integrationId = computed(() => integrationStore.activeStudioIntegrationId || 'kitsu');

const integration = computed(() => integrationStore.getIntegration(integrationId.value));

const integrationIcon = computed(() => {
  if (integration.value?.icon) return integration.value.icon;
  if (integrationId.value === 'discord') return 'megaphone';
  if (integrationId.value === 'slack') return 'bell';
  if (integrationId.value === 'email') return 'mail';
  return integrationId.value;
});

const integrationName = computed(() => integration.value?.name || integrationId.value);

const isKitsu = computed(() => integrationId.value === 'kitsu');
const isEmailExtension = computed(() => integrationId.value === 'email');
const isWebhookOrBot = computed(() => integrationId.value === 'discord' || integrationId.value === 'slack');

const studioId = computed(() => projectStore.selectedStudio?.id || '');

const view = computed(() => integrationStore.studioConfig[integrationId.value] || null);

const saveError = computed(() => integrationStore.studioConfigError[integrationId.value] || '');

const bannerError = computed(() => saveError.value || view.value?.last_error || '');

const modalTitle = computed(() => {
  if (integrationId.value === 'discord') return t('settings.discordIntegrationTitle');
  if (integrationId.value === 'slack') return t('settings.slackIntegrationTitle');
  if (integrationId.value === 'email') return t('settings.emailIntegrationTitle');
  return t('settings.kitsuIntegration');
});

const helpText = computed(() => {
  if (integrationId.value === 'discord') return t('settings.discordIntegrationHelp');
  if (integrationId.value === 'slack') return t('settings.slackIntegrationHelp');
  if (integrationId.value === 'email') return t('settings.emailIntegrationHelp');
  return t('settings.kitsuIntegrationHelp');
});

const webhookPlaceholder = computed(() => integrationId.value === 'discord'
  ? 'https://discord.com/api/webhooks/...'
  : 'https://hooks.slack.com/services/...');

const isBusy = computed(() => integrationStore.isSavingStudioConfig || integrationStore.isTestingStudioConfig);

const hasNoErrors = computed(() => !errors.api_url && (!isKitsu.value || !errors.email));

const canSubmit = computed(() => {
  if (isEmailExtension.value) return true;
  if (isWebhookOrBot.value) {
    return (!!form.api_url || !!form.password || !!view.value?.configured) && !errors.api_url;
  }
  return !!form.api_url && !!form.email && (!!form.password || !!view.value?.configured) && hasNoErrors.value;
});

const canTest = computed(() => {
  if (isEmailExtension.value) return true;
  return (!!form.api_url || !!form.password || !!view.value?.configured) && !errors.api_url;
});

const passwordPlaceholder = computed(() => view.value?.configured ? t('settings.serviceAccountPasswordUnchanged') : t('settings.serviceAccountPasswordPlaceholder'));
const botTokenPlaceholder = computed(() => view.value?.configured ? t('settings.serviceAccountPasswordUnchanged') : t('settings.botTokenPlaceholder'));

// methods
// Returns the app icon path for the given icon name.
const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

// Clears any inline save error so a stale failure doesn't linger while editing.
const clearSaveError = () => {
  integrationStore.clearStudioIntegrationError(integrationId.value);
};

// Validates api_url with a URL parser; sets errors.api_url.
const validateApiUrl = () => {
  if (!form.api_url) {
    errors.api_url = '';
    return;
  }
  try {
    const u = new URL(form.api_url);
    errors.api_url = (u.protocol === 'http:' || u.protocol === 'https:') ? '' : t('settings.errorInvalidApiUrl');
  } catch {
    errors.api_url = t('settings.errorInvalidApiUrl');
  }
};

// Validates email format; sets errors.email.
const validateEmail = () => {
  if (!form.email) {
    errors.email = '';
    return;
  }
  const emailRe = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
  errors.email = emailRe.test(form.email) ? '' : t('settings.errorInvalidEmail');
};

// Validates the api_url and clears any stale save error on input.
const onApiUrlInput = () => {
  clearSaveError();
  validateApiUrl();
};

// Validates the email and clears any stale save error on input.
const onEmailInput = () => {
  clearSaveError();
  validateEmail();
};

// Seeds the form with existing values if the integration is configured.
const seedForm = () => {
  if (view.value?.configured) {
    form.api_url = view.value.api_url || '';
    form.email = view.value.email || '';
    form.enabled = view.value.enabled;
    form.password = '';
  } else {
    form.api_url = '';
    form.email = '';
    form.password = '';
    form.enabled = true;
  }
  errors.api_url = '';
  errors.email = '';
};

// Closes the modal and clears the active integration id.
const closeModal = () => {
  clearSaveError();
  modals.setModalVisibility('studioIntegrationConfigModal', false);
  integrationStore.setActiveStudioIntegration(null);
};

const buildPayload = () => {
  const enabledForSave = view.value?.configured ? view.value.enabled : true;
  if (isEmailExtension.value) {
    return { api_url: 'smtp://clustta', email: 'digest', password: 'enabled', enabled: enabledForSave };
  }
  if (isWebhookOrBot.value) {
    return { api_url: form.api_url, email: 'bot', password: form.password, enabled: enabledForSave };
  }
  return { api_url: form.api_url, email: form.email, password: form.password, enabled: enabledForSave };
};

const onTest = async () => {
  if (!studioId.value || !canTest.value || isBusy.value) return;
  await integrationStore.testStudioIntegrationConfig(studioId.value, integrationId.value, buildPayload());
};

// Saves the form to the server and closes the modal on success.
const onSave = async () => {
  if (!studioId.value || !canSubmit.value || isBusy.value) return;
  const result = await integrationStore.saveStudioIntegrationConfig(studioId.value, integrationId.value, buildPayload());
  if (result) {
    closeModal();
  }
};

// Handles enter key press to submit the form when valid.
const handleEnterKey = () => {
  if (canSubmit.value && !isBusy.value) onSave();
};

// lifecycle hooks
onMounted(async () => {
  if (studioId.value && integrationId.value) {
    await integrationStore.loadStudioIntegrationConfig(studioId.value, integrationId.value);
  }
  seedForm();
});
</script>

<style scoped>
@import "@/assets/desktop.css";

.card-help {
  margin: 0;
  font-size: .85rem;
  line-height: 1.4;
  color: var(--text);
  padding-bottom: .5rem;
}

.error-banner {
  background-color: rgba(255, 80, 80, 0.12);
  color: #ff6b6b;
  border-radius: var(--small-radius);
  padding: .5rem .75rem;
  font-size: .85rem;
}

.input-section {
  width: 100%;
}
</style>
