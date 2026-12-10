<template>
  <div class="settings-component-root">
    <div class="settings-component-scroll">
      <div class="settings-component-container">
        <SettingsCard
          :title="$t('settings.mailServer')"
          :description="$t('settings.mailServerDescription')"
          :items="toggleItems"
        >
          <template #action="{ item }">
            <div v-stop-propagation>
              <ToggleSwitch
                :switchValueProp="item.enabled"
                :isDisabled="form.managed_by_env || isBusy"
                @click="toggleEnabled"
              />
            </div>
          </template>

          <div v-if="form.managed_by_env" class="mail-banner">
            <NotificationBox
              type="info"
              :icon="getAppIcon('info')"
              :title="$t('settings.mailServer')"
              :message="$t('settings.mailManagedByEnv')"
            />
          </div>

          <div class="mail-form">
            <div class="mail-dropdown-field">
              <label class="mail-field-label">{{ $t('settings.smtpPreset') }}</label>
              <DropDownBox
                :items="presetOptions"
                :selectedItem="selectedPreset"
                :onSelect="applyPreset"
                :disabled="form.managed_by_env || isBusy"
                :minHeight="40"
                :fullWidth="true"
              />
              <div v-if="selectedPresetHint" class="mail-preset-hint">
                {{ selectedPresetHint }}
              </div>
            </div>

            <div class="mail-row">
              <FormInput
                v-model="form.host"
                :label="$t('settings.smtpHost')"
                placeholder="smtp.example.com"
                :disabled="form.managed_by_env || isBusy"
                labelTop
              />
              <FormInput
                v-model="portText"
                :label="$t('settings.smtpPort')"
                placeholder="587"
                type="text"
                :disabled="form.managed_by_env || isBusy"
                labelTop
              />
            </div>

            <div class="mail-row">
              <div class="mail-dropdown-field">
                <label class="mail-field-label">{{ $t('settings.smtpTlsMode') }}</label>
                <DropDownBox
                  :items="tlsOptions"
                  :selectedItem="form.tls_mode"
                  :onSelect="selectTLSMode"
                  :disabled="form.managed_by_env || isBusy"
                  :minHeight="40"
                  :fullWidth="true"
                />
              </div>
              <FormInput
                v-model="form.username"
                :label="$t('settings.smtpUsername')"
                :disabled="form.managed_by_env || isBusy"
                labelTop
              />
            </div>

            <div class="mail-row">
              <FormInput
                v-model="form.password"
                :label="$t('settings.smtpPassword')"
                :placeholder="passwordPlaceholder"
                :disabled="form.managed_by_env || isBusy"
                isSecret
                labelTop
              />
              <FormInput
                v-model="form.from_email"
                :label="$t('settings.smtpFromEmail')"
                placeholder="noreply@example.com"
                :disabled="form.managed_by_env || isBusy"
                labelTop
              />
            </div>

            <FormInput
              v-model="form.from_name"
              :label="$t('settings.smtpFromName')"
              placeholder="Clustta Studio"
              :disabled="form.managed_by_env || isBusy"
              labelTop
            />

            <div v-if="formError" class="mail-error">{{ formError }}</div>

            <div v-if="!form.managed_by_env" class="mail-actions">
              <GeneralButton
                :label="$t('common.save')"
                :buttonFunction="saveMailConfig"
                :isActive="!isBusy"
                :loading="isSaving"
                :fullWidth="false"
              />
            </div>
          </div>
        </SettingsCard>

        <SettingsCard :title="$t('settings.sendTestEmail')">
          <div class="mail-form">
            <div class="mail-test-row">
              <FormInput
                v-model="testRecipient"
                :label="$t('settings.testEmailAddress')"
                placeholder="you@example.com"
                :disabled="isBusy"
                labelTop
              />
              <GeneralButton
                :label="$t('settings.sendTestEmail')"
                :buttonFunction="sendTestEmail"
                :isActive="!isBusy && form.configured && !!testRecipient.trim()"
                :loading="isTesting"
                :colored="false"
                :fullWidth="false"
              />
            </div>
          </div>
        </SettingsCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import NotificationBox from '@/instances/common/components/NotificationBox.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import FormInput from '@/instances/desktop/components/FormInput.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';
import { StudioService } from '@/services';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useUserStore } from '@/stores/users';

const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const userStore = useUserStore();
const { t } = useI18n();

const studioURL = ref('');
const isLoading = ref(false);
const isSaving = ref(false);
const isTesting = ref(false);
const formError = ref('');
const testRecipient = ref(userStore.user?.email || '');
const selectedPreset = ref('custom');

const form = reactive({
  enabled: false,
  host: '',
  port: 587,
  tls_mode: 'starttls',
  username: '',
  password: '',
  from_email: '',
  from_name: '',
  has_password: false,
  configured: false,
  managed_by_env: false,
});

const PROVIDER_PRESETS = {
  google: {
    name: 'Google / Gmail',
    host: 'smtp.gmail.com',
    port: 587,
    tls_mode: 'starttls',
    hint: 'Use your full Gmail/Workspace email as Username and a 16-character Google App Password (requires 2-Step Verification).',
  },
  resend: {
    name: 'Resend',
    host: 'smtp.resend.com',
    port: 587,
    tls_mode: 'starttls',
    username: 'resend',
    hint: 'Set Username to "resend", Password to your Resend API key, and From Email to a verified Resend domain address.',
  },
  microsoft365: {
    name: 'Microsoft 365 / Outlook',
    host: 'smtp.office365.com',
    port: 587,
    tls_mode: 'starttls',
    hint: 'Requires Authenticated SMTP enabled for the mailbox in Microsoft 365 Admin.',
  },
  ses: {
    name: 'Amazon SES',
    host: 'email-smtp.us-east-1.amazonaws.com',
    port: 587,
    tls_mode: 'starttls',
    hint: 'Update the AWS region in SMTP Host if needed and use SES SMTP credentials (not IAM console credentials).',
  },
  postmark: {
    name: 'Postmark',
    host: 'smtp.postmarkapp.com',
    port: 587,
    tls_mode: 'starttls',
    hint: 'Use your Postmark Server API Token for both Username and Password.',
  },
  mailgun: {
    name: 'Mailgun',
    host: 'smtp.mailgun.org',
    port: 587,
    tls_mode: 'starttls',
    hint: 'Use smtp.eu.mailgun.org for EU domains and your Mailgun domain SMTP credentials.',
  },
};

const presetOptions = computed(() => [
  { name: t('settings.smtpPresetCustom'), selectionValue: 'custom' },
  ...Object.entries(PROVIDER_PRESETS).map(([key, preset]) => ({
    name: preset.name,
    selectionValue: key,
  })),
]);

const selectedPresetHint = computed(() => PROVIDER_PRESETS[selectedPreset.value]?.hint || '');

const tlsOptions = [
  { name: 'STARTTLS (587)', selectionValue: 'starttls' },
  { name: 'TLS / SSL (465)', selectionValue: 'tls' },
  { name: 'None (Plain SMTP)', selectionValue: 'none' },
];

const portText = computed({
  get: () => (form.port ? String(form.port) : ''),
  set: (value) => {
    const digits = String(value || '').replace(/\D/g, '');
    form.port = digits ? parseInt(digits, 10) : 0;
  },
});

const isBusy = computed(() => isLoading.value || isSaving.value || isTesting.value);
const passwordPlaceholder = computed(() => (form.has_password ? t('settings.smtpPasswordPlaceholder') : ''));

const toggleItems = computed(() => [
  {
    id: 'enabled',
    label: t('settings.enableMailDelivery'),
    description: t('settings.enableMailDeliveryDescription'),
    enabled: form.enabled,
  },
]);

const getAppIcon = (name) => iconStore.getAppIcon(name);

const detectPreset = (host) => {
  const normalizedHost = (host || '').trim().toLowerCase();
  if (!normalizedHost) return 'custom';
  for (const [key, preset] of Object.entries(PROVIDER_PRESETS)) {
    if (normalizedHost === preset.host) return key;
  }
  if (normalizedHost.startsWith('email-smtp.') && normalizedHost.endsWith('.amazonaws.com')) {
    return 'ses';
  }
  if (normalizedHost === 'smtp.eu.mailgun.org') {
    return 'mailgun';
  }
  return 'custom';
};

const applyConfig = (cfg) => {
  Object.assign(form, {
    enabled: !!cfg?.enabled,
    host: cfg?.host || '',
    port: cfg?.port || 587,
    tls_mode: cfg?.tls_mode || 'starttls',
    username: cfg?.username || '',
    password: '',
    from_email: cfg?.from_email || '',
    from_name: cfg?.from_name || '',
    has_password: !!cfg?.has_password,
    configured: !!cfg?.configured,
    managed_by_env: !!cfg?.managed_by_env,
  });
  selectedPreset.value = detectPreset(form.host);
};

const applyPreset = (presetKey) => {
  selectedPreset.value = presetKey;
  const preset = PROVIDER_PRESETS[presetKey];
  if (!preset) return;
  form.host = preset.host;
  form.port = preset.port;
  form.tls_mode = preset.tls_mode;
  if (preset.username) {
    form.username = preset.username;
  }
};

const loadMailConfig = async () => {
  isLoading.value = true;
  formError.value = '';
  try {
    studioURL.value = await projectStore.resolveStudioUrl();
    const cfg = await StudioService.GetStudioMail(studioURL.value);
    applyConfig(cfg);
  } catch (error) {
    formError.value = error?.message || String(error);
  } finally {
    isLoading.value = false;
  }
};

const toggleEnabled = () => {
  if (form.managed_by_env || isBusy.value) return;
  form.enabled = !form.enabled;
};

const selectTLSMode = (mode) => {
  form.tls_mode = mode;
  if (!form.port || form.port === 587 || form.port === 465) {
    form.port = mode === 'tls' ? 465 : 587;
  }
};

const saveMailConfig = async () => {
  if (form.managed_by_env || isBusy.value) return;
  isSaving.value = true;
  formError.value = '';
  try {
    const saved = await StudioService.SaveStudioMail(studioURL.value, {
      enabled: form.enabled,
      host: form.host,
      port: Number(form.port) || 587,
      tls_mode: form.tls_mode,
      username: form.username,
      password: form.password,
      from_email: form.from_email,
      from_name: form.from_name,
      has_password: form.has_password,
      configured: form.configured,
      managed_by_env: form.managed_by_env,
    });
    applyConfig(saved);
    notificationStore.addNotification(t('settings.mailSaved'), '', 'success');
  } catch (error) {
    formError.value = error?.message || String(error);
    notificationStore.errorNotification(t('settings.mailServer'), formError.value);
  } finally {
    isSaving.value = false;
  }
};

const sendTestEmail = async () => {
  if (isBusy.value || !testRecipient.value.trim()) return;
  isTesting.value = true;
  formError.value = '';
  try {
    await StudioService.TestStudioMail(studioURL.value, testRecipient.value.trim());
    notificationStore.addNotification(t('settings.testEmailSent'), '', 'success');
  } catch (error) {
    formError.value = error?.message || String(error);
    notificationStore.errorNotification(t('settings.sendTestEmail'), formError.value);
  } finally {
    isTesting.value = false;
  }
};

onMounted(loadMailConfig);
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

.mail-banner {
  padding: .75rem 1rem 0;
}

.mail-form {
  display: flex;
  flex-direction: column;
  gap: 1rem;
  padding: .9rem 1rem 1rem;
}

.mail-form :deep(.form-group) {
  margin-bottom: 0;
}

.mail-row {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: .85rem;
  align-items: start;
}

.mail-dropdown-field {
  display: flex;
  flex-direction: column;
  gap: .5rem;
}

.mail-field-label {
  color: var(--text);
  font-weight: 400;
  font-size: 0.875rem;
  padding-left: .5rem;
}

.mail-preset-hint {
  padding-left: .5rem;
  color: var(--text-muted);
  font-size: var(--font-size-compact);
  line-height: 1.35;
}

.mail-actions {
  display: flex;
  justify-content: flex-end;
  padding-top: .25rem;
}

.mail-actions :deep(.general-button) {
  height: 36px;
}

.mail-test-row {
  display: flex;
  align-items: flex-end;
  gap: .85rem;
}

.mail-test-row > :first-child {
  flex: 1;
}

.mail-test-row :deep(.general-button) {
  height: 40px;
  flex-shrink: 0;
}

.mail-error {
  color: var(--alert);
  font-size: var(--font-size-compact);
}

@media (max-width: 720px) {
  .mail-row,
  .mail-test-row {
    grid-template-columns: 1fr;
    flex-direction: column;
    align-items: stretch;
  }
}
</style>
