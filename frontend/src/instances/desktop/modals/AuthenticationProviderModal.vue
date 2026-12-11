<template>
  <div ref="modalContainer" class="modal-container provider-modal" v-stop-propagation v-esc="closeModal" v-return="handleEnterKey">
    <HeaderArea :title="title" :icon="getAppIcon('key')" :showSearch="false" />

    <div class="general-container">
      <div class="provider-modal-container">
        <div class="provider-modal-body">
          <div v-if="error" class="status-banner error-banner">{{ error }}</div>
          <div v-else-if="successMessage" class="status-banner success-banner">{{ successMessage }}</div>

          <FormInput v-model="form.display_name" :label="$t('settings.providerName')" labelTop />
          <FormInput v-model="form.slug" :label="$t('settings.providerSlug')" labelTop />
          <div class="input-section">
            <label class="input-label">{{ $t('settings.oidcCallbackUrl') }}</label>
            <div class="callback-url-row">
              <div class="callback-url-input">
                <FormInput :modelValue="callbackURL" readonly />
              </div>
              <ActionButton
                class="callback-copy-btn"
                v-tooltip="copiedCallbackURL ? $t('common.copied') : $t('common.copy')"
                :ariaLabel="copiedCallbackURL ? $t('common.copied') : $t('common.copy')"
                :icon="getAppIcon(copiedCallbackURL ? 'circle-check' : 'copy')"
                :showLabel="false"
                :useGo="copiedCallbackURL"
                :useOutline="true"
                :isInactive="!callbackURL"
                :buttonFunction="copyCallbackURL"
              />
            </div>
            <InputAlert :show="true" :message="$t('settings.oidcCallbackUrlHint')" type="info" />
          </div>
          <FormInput v-model="form.issuer_url" :label="$t('settings.issuerUrl')" placeholder="https://id.example.com" labelTop />
          <FormInput v-model="form.client_id" :label="$t('settings.clientId')" labelTop />
          <FormInput v-model="form.client_secret" :label="$t('settings.clientSecret')" :placeholder="clientSecretPlaceholder" isSecret labelTop />
          <FormInput v-model="form.scopes" :label="$t('settings.oidcScopes')" labelTop />

          <div class="input-section">
            <label class="input-label">{{ $t('settings.provisioningMode') }}</label>
            <DropDownBox
              :items="provisioningOptions"
              :selectedItem="form.provisioning_mode"
              :onSelect="setProvisioningMode"
            />
          </div>
        </div>
      </div>
      <div class="pop-up-actions provider-modal-footer">
        <GeneralButton :label="$t('common.close')" :fullWidth="true" :buttonFunction="closeModal" :isActive="!isBusy" :colored="false" />
        <GeneralButton v-if="form.id" :label="$t('common.test')" :fullWidth="true" :buttonFunction="testProvider" :isActive="!isBusy" :loading="isTesting" :colored="false" />
        <GeneralButton :label="$t('common.save')" :fullWidth="true" :buttonFunction="saveProvider" :isActive="canSubmit" :loading="isSaving" />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watchEffect } from 'vue';
import { useI18n } from 'vue-i18n';

import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import InputAlert from '@/instances/common/components/InputAlert.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import FormInput from '@/instances/desktop/components/FormInput.vue';
import { StudioService } from '@/services';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { useProjectStore } from '@/stores/projects';

const iconStore = useIconStore();
const menu = useMenu();
const modals = useDesktopModalStore();
const projectStore = useProjectStore();
const { t } = useI18n();

const form = reactive({
  id: '',
  slug: '',
  display_name: '',
  issuer_url: '',
  client_id: '',
  client_secret: '',
  scopes: 'openid email profile',
  enabled: false,
  provisioning_mode: 'invitation_only',
  has_client_secret: false,
});
const error = ref('');
const successMessage = ref('');
const isSaving = ref(false);
const isTesting = ref(false);
const copiedCallbackURL = ref(false);
let copyResetTimer = null;
const modalContainer = ref(null);
const studioURL = ref('');

const provisioningOptions = computed(() => [
  { name: t('settings.provisioningInvitationOnly'), selectionValue: 'invitation_only' },
  { name: t('settings.provisioningJustInTime'), selectionValue: 'just_in_time' },
]);

const title = computed(() => form.id ? t('settings.editProvider') : t('settings.addProvider'));
const callbackURL = computed(() => {
  if (!studioURL.value) return '';
  const base = studioURL.value.replace(/\/+$/, '');
  const slug = form.slug.trim().toLowerCase();
  const pathSlug = slug ? encodeURIComponent(slug) : '<provider-slug>';
  return `${base}/auth/sso/${pathSlug}/callback`;
});
const clientSecretPlaceholder = computed(() => form.has_client_secret ? t('settings.keepExistingSecret') : '');
const isBusy = computed(() => isSaving.value || isTesting.value);
const canSubmit = computed(() => {
  return !isBusy.value
    && !!studioURL.value
    && !!form.display_name.trim()
    && !!form.slug.trim()
    && !!form.issuer_url.trim()
    && !!form.client_id.trim()
    && !!form.scopes.trim()
    && (!!form.id || !!form.client_secret);
});

const getAppIcon = (name) => iconStore.getAppIcon(name);

const closeModal = () => {
  if (isBusy.value) return;
  modals.closeAuthenticationProviderModal();
};

const copyCallbackURL = async () => {
  if (!callbackURL.value) return;
  try {
    await navigator.clipboard.writeText(callbackURL.value);
    copiedCallbackURL.value = true;
    if (copyResetTimer) clearTimeout(copyResetTimer);
    copyResetTimer = setTimeout(() => {
      copiedCallbackURL.value = false;
    }, 2000);
  } catch (copyError) {
    error.value = copyError.message || t('notifications.failedToCopy');
  }
};

const setProvisioningMode = (mode) => {
  form.provisioning_mode = mode;
};

const seedForm = () => {
  const provider = modals.authenticationProvider;
  if (!provider) return;
  Object.assign(form, provider, { client_secret: '' });
};

const saveProvider = async () => {
  if (!canSubmit.value) return;
  isSaving.value = true;
  error.value = '';
  successMessage.value = '';
  try {
    await StudioService.SaveStudioAuthenticationProvider(studioURL.value, form);
    modals.closeAuthenticationProviderModal(true);
  } catch (saveError) {
    error.value = saveError.message || String(saveError);
  } finally {
    isSaving.value = false;
  }
};

const testProvider = async () => {
  if (!form.id || isBusy.value) return;
  isTesting.value = true;
  error.value = '';
  successMessage.value = '';
  try {
    await StudioService.TestStudioAuthenticationProvider(studioURL.value, form.id);
    successMessage.value = t('settings.providerConnectionSuccessful');
  } catch (testError) {
    error.value = testError.message || String(testError);
  } finally {
    isTesting.value = false;
  }
};

const handleEnterKey = () => {
  if (canSubmit.value) saveProvider();
};

watchEffect(() => {
  if (modalContainer.value) menu.clickOutsideMask = modalContainer.value;
});

onMounted(async () => {
  seedForm();
  try {
    studioURL.value = await projectStore.resolveStudioUrl();
  } catch (resolveError) {
    error.value = resolveError.message || String(resolveError);
  }
});

onBeforeUnmount(() => {
  if (copyResetTimer) clearTimeout(copyResetTimer);
});
</script>

<style scoped>
@import "@/assets/desktop.css";
@import "@/assets/modals.css";

.general-container {
  flex: 1;
  min-height: 0;
  width: 100%;
  min-width: 0;
  max-width: none;
  gap: 0;
  padding: 0;
  overflow: hidden;
  min-width: 500px;
}

.provider-modal {
  justify-content: flex-start;
  width: 800px;
  min-width: 500px;
  max-width: 500px;
  /* max-width: calc(100vw - 2rem); */
  max-height: 80vh;
}

.provider-modal :deep(.page-header-area-container) {
  flex: 0 0 60px;
}

.provider-modal-container{
  overflow-x: hidden;
  overflow-y: auto;
  box-sizing: border-box;
  width: 100%;

}

.provider-modal-container :deep(.form-group) {
  margin-bottom: 0;
}

.provider-modal-container::-webkit-scrollbar {
  width: 4px;
}

.provider-modal-container::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.provider-modal-container::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
}

.provider-modal-body {
  display: flex;
  width: 100%;
  min-height: 0;
  min-height: min-content;
  flex: 1;
  flex-direction: column;
  gap: .75rem;
  padding: 1rem;
  box-sizing: border-box;
  scrollbar-gutter: stable;
}

.input-section {
  display: flex;
  width: 100%;
  flex-direction: column;
  gap: .5rem;
}

.input-label {
  color: var(--text);
  font-size: 14px;
  font-weight: 500;
}

.callback-url-row {
  display: flex;
  align-items: center;
  gap: .5rem;
}

.callback-url-input {
  flex: 1;
  min-width: 0;
}

.callback-copy-btn {
  flex-shrink: 0;
}

.status-banner {
  padding: .5rem .75rem;
  border-radius: var(--small-radius);
  font-size: .85rem;
}

.error-banner {
  background-color: rgba(255, 80, 80, .12);
  color: #ff6b6b;
}

.success-banner {
  background-color: color-mix(in oklch, var(--success) 15%, transparent);
  color: var(--success);
}

.provider-modal-footer {
  flex: 0 0 auto;
  margin: 0;
  padding: .75rem 1rem 1rem;
  background-color: var(--surface-1);
  box-sizing: border-box;
}
</style>
