<template>
  <div class="page-root reset-password-page-root">

    <!-- responsive root -->
    <div class="auth-root">

      <!-- header -->
      <div class="header-container">
        <ClusttaLogo :colored="true" :inverted="true" />
        <div class="auth-header">
          {{ $t('auth.resetPassword.title') }}
        </div>
        <div class="auth-subheader">
          {{ isTokenStep ? $t('auth.resetPassword.tokenModeSubheader') : $t('auth.resetPassword.subheader') }}
        </div>
      </div>

      <div class="auth-container">

        <!-- form container -->
        <div class="auth-form-container">

          <!-- Step 1: Request reset email (Cloud or Studio with SMTP configured) -->
          <form v-if="!isTokenStep" @submit.prevent="handleResetPassword" class="auth-form">
            <FormInput
              v-model="resetForm.email"
              :placeholder="$t('auth.resetPassword.emailPlaceholder')"
              needsValidation
              :error="errors.email"
              :valid="emailValid"
              :showValidation="!!resetForm.email"
              @input="validateEmail"
            />

            <button type="submit" class="submit-button display-font" :class="{ 'button-inactive': !isResetFormFilled }">
              <div v-if="!isAwaitingResponse">
                {{ $t('auth.resetPassword.resetButton') }}
              </div>
              <ActionButton
                v-else
                :icon="getAppIcon('loading')"
                :isLoading="true"
                :showLabel="false"
                :isInactive="true"
                :noFilter="true"
              />
            </button>
          </form>

          <!-- Step 2: Complete private studio password reset with token or link -->
          <form v-else @submit.prevent="handleCompleteStudioReset" class="auth-form" autocomplete="off">
            <FormInput
              v-model="tokenForm.token"
              :placeholder="$t('auth.resetPassword.tokenPlaceholder')"
            />

            <FormInput
              v-model="tokenForm.new_password"
              :placeholder="$t('auth.resetPassword.newPasswordPlaceholder')"
              isSecret
            />

            <FormInput
              v-model="tokenForm.confirm_password"
              :placeholder="$t('auth.resetPassword.confirmNewPasswordPlaceholder')"
              isSecret
              :error="confirmPasswordError"
            />

            <button type="submit" class="submit-button display-font" :class="{ 'button-inactive': !isTokenFormFilled }">
              <div v-if="!isAwaitingResponse">
                {{ $t('auth.resetPassword.completeResetButton') }}
              </div>
              <ActionButton
                v-else
                :icon="getAppIcon('loading')"
                :isLoading="true"
                :showLabel="false"
                :isInactive="true"
                :noFilter="true"
              />
            </button>
          </form>

          <!-- form error -->
          <div v-if="error" class="error-message">
            {{ error }}
          </div>

        </div>

        <div v-if="isStudioMode && mailConfigured" @click="isTokenStep = !isTokenStep" class="toggle-container">
          <div class="bold">
            {{ isTokenStep ? $t('auth.resetPassword.requestNewResetLink') : $t('auth.resetPassword.haveResetToken') }}
          </div>
        </div>

        <!-- toggle -->
        <div @click="backToLogin" class="toggle-container">
          <div class="bold">
            {{ $t('auth.resetPassword.backToLogin') }}
          </div>
        </div>

      </div>

    </div>
  </div>
</template>


<script setup>
import { ref, reactive, computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import { AuthService } from "@/services";
import { useNotificationStore } from '@/stores/notifications';
import { useIconStore } from '@/stores/icons';

import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import ClusttaLogo from '@/instances/common/components/ClusttaLogo.vue';
import FormInput from '@/instances/desktop/components/FormInput.vue';

const route = useRoute();
const router = useRouter();
const { t } = useI18n();
const notificationStore = useNotificationStore();
const iconStore = useIconStore();

const isStudioMode = computed(() => route.query.mode === 'studio');
const studioUrl = computed(() => String(route.query.studioUrl || ''));
const studioName = computed(() => String(route.query.name || ''));
const mailConfigured = computed(() => route.query.mailConfigured === '1');

// refs
const error = ref('');
const isAwaitingResponse = ref(false);
const emailValid = ref(false);
const isTokenStep = ref(
  isStudioMode.value && (!mailConfigured.value || !!route.query.token)
);

// vars
const resetForm = reactive({
  email: '',
});

const tokenForm = reactive({
  token: String(route.query.token || ''),
  new_password: '',
  confirm_password: '',
});

const errors = reactive({
  email: '',
});

// computed props
const isResetFormFilled = computed(() => {
  return resetForm.email && emailValid.value && !errors.email;
});

const confirmPasswordError = computed(() => {
  if (!tokenForm.confirm_password) return '';
  return tokenForm.new_password === tokenForm.confirm_password ? '' : t('auth.signUp.passwordsDoNotMatch');
});

const isTokenFormFilled = computed(() => {
  return !!tokenForm.token.trim()
    && !!tokenForm.new_password
    && tokenForm.new_password === tokenForm.confirm_password;
});

// methods
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

const validateEmail = () => {
  const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;
  emailValid.value = emailRegex.test(resetForm.email);

  if (resetForm.email && !emailValid.value) {
    errors.email = t('auth.resetPassword.invalidEmail');
  } else {
    errors.email = '';
  }
};

const backToLogin = () => {
  if (isStudioMode.value && studioUrl.value) {
    router.push({
      path: '/auth/login',
      query: { studioUrl: studioUrl.value, name: studioName.value }
    });
    return;
  }
  router.push('/auth/login');
};

const handleResetPassword = async () => {
  if (!emailValid.value) {
    error.value = t('auth.resetPassword.invalidEmail');
    return;
  }

  isAwaitingResponse.value = true;
  error.value = '';

  try {
    if (isStudioMode.value) {
      await AuthService.RequestStudioPasswordReset(studioUrl.value, resetForm.email);
      notificationStore.addNotification(
        t('auth.resetPassword.passwordResetSent'),
        t('auth.resetPassword.checkEmailForInstructions'),
        "success"
      );
      isTokenStep.value = true;
      return;
    }

    await AuthService.ResetPassword(resetForm.email);
    notificationStore.addNotification(
      t('auth.resetPassword.passwordResetSent'),
      t('auth.resetPassword.checkEmailForInstructions'),
      "success"
    );
    resetForm.email = '';
    emailValid.value = false;
    setTimeout(() => {
      backToLogin();
    }, 1500);
  } catch (err) {
    const errorMessage = err?.message || String(err);
    notificationStore.errorNotification(t('auth.resetPassword.errorTitle'), errorMessage || t('auth.resetPassword.resetFailed'));
    error.value = errorMessage || t('auth.resetPassword.resetFailed');
  } finally {
    isAwaitingResponse.value = false;
  }
};

const handleCompleteStudioReset = async () => {
  if (!isTokenFormFilled.value || isAwaitingResponse.value) return;

  isAwaitingResponse.value = true;
  error.value = '';
  let targetStudioUrl = studioUrl.value;
  let targetToken = tokenForm.token.trim();
  try {
    const parsed = new URL(targetToken);
    const parsedServer = parsed.searchParams.get('server');
    const parsedToken = parsed.searchParams.get('token');
    if (parsedServer) {
      targetStudioUrl = parsedServer;
    } else if ((parsed.protocol === 'http:' || parsed.protocol === 'https:') && parsed.pathname.endsWith('/reset-password')) {
      targetStudioUrl = parsed.origin + parsed.pathname.slice(0, -'/reset-password'.length);
    }
    if (parsedToken) targetToken = parsedToken;
  } catch {
    // Plain short code without scheme
  }
  try {
    await AuthService.CompleteStudioPasswordReset(
      targetStudioUrl,
      targetToken,
      tokenForm.new_password,
      tokenForm.confirm_password
    );
    notificationStore.addNotification(
      t('auth.resetPassword.passwordResetCompleted'),
      t('auth.resetPassword.passwordResetCompletedMessage'),
      "success"
    );
    backToLogin();
  } catch (err) {
    const errorMessage = err?.message || String(err);
    notificationStore.errorNotification(t('auth.resetPassword.errorTitle'), errorMessage);
    error.value = errorMessage;
  } finally {
    isAwaitingResponse.value = false;
  }
};
</script>


<style scoped>
@import "@/assets/desktop.css";

.auth-subheader {
  color: var(--text-muted);
  font-size: 14px;
  text-align: center;
  margin-top: 0.5rem;
  opacity: 0.8;
}
</style>
