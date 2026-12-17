<template>
  <div class="modal-container" v-stop-propagation v-esc="closeModal" v-return="handleEnterKey">
    <HeaderArea :title="modalTitle" :icon="getAppIcon(channelIcon)" :showSearch="false" />

    <div class="general-container">
      <div v-if="errorMessage" class="error-banner">{{ errorMessage }}</div>

      <p class="card-help">{{ helpText }}</p>

      <div v-if="!codeSent && botStudios.length > 1" class="input-section">
        <label class="field-label">{{ $t('settings.selectStudio') }}</label>
        <DropDownBox
          :items="botStudioNames"
          :selectedItem="selectedStudioName"
          :onSelect="onSelectStudio"
          :useFilter="false"
          :fullWidth="true"
        />
      </div>

      <div v-if="!codeSent" class="input-section">
        <FormInput
          v-model="handleInput"
          :label="handleLabel"
          :placeholder="handlePlaceholder"
          :labelTop="true"
          @input="errorMessage = ''"
        />
      </div>

      <div v-else class="verification-step">
        <div class="token-input-container">
          <input
            v-for="(digit, index) in tokenDigits"
            :key="index"
            :ref="el => tokenInputs[index] = el"
            class="token-digit-input"
            type="text"
            inputmode="numeric"
            pattern="[0-9]*"
            maxlength="1"
            v-model="tokenDigits[index]"
            @input="handleDigitInput(index, $event)"
            @keydown="handleKeyDown(index, $event)"
            @paste="handlePaste($event)"
          />
        </div>
        <button
          type="button"
          class="resend-link"
          :disabled="isSending"
          @click="sendCode"
        >
          {{ $t('settings.resendCode') }}
        </button>
      </div>

      <div class="pop-up-actions">
        <GeneralButton
          :label="$t('common.close')"
          :fullWidth="true"
          :buttonFunction="closeModal"
          :colored="false"
          :isActive="!isBusy"
        />
        <GeneralButton
          v-if="!codeSent"
          :label="$t('settings.sendVerificationCode')"
          :fullWidth="true"
          :buttonFunction="sendCode"
          :isActive="!!handleInput.trim() && !isBusy"
          :loading="isSending"
        />
        <GeneralButton
          v-else
          :label="$t('settings.confirmCode')"
          :fullWidth="true"
          :buttonFunction="confirmCode"
          :isActive="isCodeComplete && !isBusy"
          :loading="isConfirming"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import emitter from '@/lib/mitt';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import FormInput from '@/instances/desktop/components/FormInput.vue';
import { DashboardService } from '@/services';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';

const modals = useDesktopModalStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const { t } = useI18n();

const handleInput = ref('');
const selectedStudioId = ref('');
const codeSent = ref(false);
const isSending = ref(false);
const isConfirming = ref(false);
const errorMessage = ref('');
const tokenDigits = ref(['', '', '', '', '', '']);
const tokenInputs = ref([]);

const channelContext = computed(() => modals.notificationChannel || {});
const channelId = computed(() => channelContext.value.id || 'discord');
const channelIcon = computed(() => (channelId.value === 'slack' ? 'bell' : 'megaphone'));

const botStudios = computed(() =>
  (projectStore.studios || []).filter((s) => s.name !== 'Personal' && s.id),
);
const botStudioNames = computed(() => botStudios.value.map((s) => s.name));
const selectedStudioName = computed(() => (
  botStudios.value.find((s) => s.id === selectedStudioId.value)?.name || botStudios.value[0]?.name || ''
));

const modalTitle = computed(() => {
  const name = channelId.value === 'slack'
    ? t('settings.slackIntegrationName')
    : t('settings.discordIntegrationName');
  return t('settings.linkChannelModalTitle', { channel: name });
});

const helpText = computed(() => {
  if (codeSent.value) {
    return t('settings.verificationCodeSent');
  }
  return channelId.value === 'slack'
    ? t('settings.linkSlackHelp')
    : t('settings.linkDiscordHelp');
});

const handleLabel = computed(() => (
  channelId.value === 'slack'
    ? t('settings.slackIntegrationName')
    : t('settings.discordIntegrationName')
));

const handlePlaceholder = computed(() => (
  t('settings.channelUserIdPlaceholder', { channel: handleLabel.value })
));

const fullCode = computed(() => tokenDigits.value.join(''));
const isCodeComplete = computed(() => tokenDigits.value.every((d) => /^\d$/.test(d)));
const isBusy = computed(() => isSending.value || isConfirming.value);

const getAppIcon = (name) => iconStore.getAppIcon(name);

const onSelectStudio = (studioName) => {
  const match = botStudios.value.find((s) => s.name === studioName);
  if (match) selectedStudioId.value = match.id;
};

const closeModal = () => {
  modals.closeNotificationChannelModal();
};

const focusDigit = (idx) => {
  nextTick(() => {
    const el = tokenInputs.value[idx];
    if (el) el.focus();
  });
};

const sendCode = async () => {
  const handle = handleInput.value.trim();
  if (!handle || isBusy.value) return;
  errorMessage.value = '';
  isSending.value = true;
  try {
    await DashboardService.RequestChannelVerification(
      channelId.value,
      handle,
      selectedStudioId.value || '',
    );
    codeSent.value = true;
    tokenDigits.value = ['', '', '', '', '', ''];
    focusDigit(0);
  } catch (error) {
    errorMessage.value = error?.message || String(error);
  } finally {
    isSending.value = false;
  }
};

const confirmCode = async () => {
  if (!isCodeComplete.value || isBusy.value) return;
  errorMessage.value = '';
  isConfirming.value = true;
  try {
    await DashboardService.ConfirmChannelVerification(channelId.value, fullCode.value);
    notificationStore.addNotification(t('common.success'), t('settings.channelVerifiedToast'), 'success');
    emitter.emit('notification-channels-updated');
    closeModal();
  } catch (error) {
    errorMessage.value = error?.message || String(error);
  } finally {
    isConfirming.value = false;
  }
};

const handleDigitInput = (index, event) => {
  const raw = event.target.value || '';
  const digits = raw.replace(/\D/g, '');
  if (!digits) {
    event.target.value = '';
    tokenDigits.value[index] = '';
    return;
  }
  const ch = digits.slice(-1);
  tokenDigits.value[index] = ch;
  event.target.value = ch;
  if (index < 5) {
    focusDigit(index + 1);
  } else if (isCodeComplete.value) {
    setTimeout(() => confirmCode(), 80);
  }
};

const handleKeyDown = (index, event) => {
  if (event.key === 'Backspace' && !tokenDigits.value[index] && index > 0) {
    focusDigit(index - 1);
  }
};

const handlePaste = (event) => {
  event.preventDefault();
  const pasted = (event.clipboardData || window.clipboardData).getData('text') || '';
  const digits = pasted.replace(/\D/g, '').slice(0, 6).split('');
  for (let i = 0; i < 6; i++) {
    tokenDigits.value[i] = digits[i] || '';
  }
  if (digits.length === 6) {
    focusDigit(5);
    setTimeout(() => confirmCode(), 80);
  } else if (digits.length > 0) {
    focusDigit(Math.min(digits.length, 5));
  }
};

const handleEnterKey = () => {
  if (!codeSent.value) {
    if (handleInput.value.trim() && !isBusy.value) sendCode();
    return;
  }
  if (isCodeComplete.value && !isBusy.value) confirmCode();
};

onMounted(() => {
  if (!selectedStudioId.value && botStudios.value.length > 0) {
    selectedStudioId.value = projectStore.selectedStudio?.id || botStudios.value[0].id;
  }
  if (channelContext.value.external_handle && !/^\d{15,22}$/.test(channelContext.value.external_handle)) {
    handleInput.value = channelContext.value.external_handle;
  }
});
</script>

<style scoped>
@import "@/assets/desktop.css";

.card-help {
  margin: 0;
  font-size: var(--font-size-compact);
  line-height: 1.45;
  color: var(--text-muted);
  padding-bottom: .35rem;
}

.error-banner {
  background-color: rgba(255, 80, 80, 0.12);
  color: #ff6b6b;
  border-radius: var(--small-radius);
  padding: .5rem .75rem;
  font-size: var(--font-size-compact);
}

.input-section {
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: .35rem;
}

.field-label {
  font-size: var(--font-size-compact);
  color: var(--text-muted);
  font-weight: 500;
}

.verification-step {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: .75rem;
  width: 100%;
  padding: .25rem 0;
}

.token-input-container {
  display: flex;
  gap: .5rem;
  justify-content: space-between;
  align-items: center;
  width: 100%;
  box-sizing: border-box;
}

.token-digit-input {
  width: 100%;
  height: 54px;
  text-align: center;
  font-size: 1.35rem;
  font-weight: 600;
  border: 2px solid var(--surface-4);
  border-radius: var(--normal-radius);
  background-color: var(--bg);
  color: var(--text);
  outline: none;
  transition: border-color var(--motion-duration-fast) ease, background-color var(--motion-duration-fast) ease;
}

.token-digit-input:focus {
  border-color: var(--accent);
  background-color: var(--surface-2);
}

.resend-link {
  background: none;
  border: none;
  padding: .25rem .5rem;
  color: var(--accent);
  font-size: var(--font-size-compact);
  font-weight: 500;
  cursor: pointer;
}

.resend-link:hover:not(:disabled) {
  text-decoration: underline;
}

.resend-link:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
