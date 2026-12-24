<template>
  <div class="modal-container" v-stop-propagation v-esc="closeModal" v-return="handleEnterKey">
    <HeaderArea :title="title" :icon="headerIcon" />
    <div class="general-container">

      <!-- Cloud login -->
      <template v-if="loginMode === 'cloud'">
        <div class="login-form">
          <FormInput v-model="username" :placeholder="$t('placeholders.emailAddress')" needsValidation :error="emailError" :valid="isEmailValid" :showValidation="!!username" @input="validateEmail" />

          <FormInput v-model="password" :placeholder="$t('placeholders.password')" isSecret />
        </div>

        <div class="pop-up-actions">
          <GeneralButton :label="$t('common.cancel')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" />
          <GeneralButton :label="$t('common.logIn')" :fullWidth="true" @click="logUserIn(username, password)" :isActive="isLoginFormValid" :loading="isAwaitingResponse" />
        </div>

        <SSOLogin v-if="!isAwaitingResponse" mode="login" @success="handleSSOSuccess" @error="handleSSOError" />

        <div v-if="error" class="error-message">{{ error }}</div>

        <div v-if="!isAwaitingResponse" class="additional-actions">
          <div @click="setLoginMode('studio-connect')" class="studio-reveal-link">{{ $t('auth.login.connectToStudio') }}</div>
        </div>
      </template>

      <!-- Studio URL connect -->
      <template v-if="loginMode === 'studio-connect'">
        <div class="studio-info-text">
          <p>{{ $t('auth.login.connectToStudioDescription') }}</p>
        </div>

        <div class="login-form">
          <FormInput v-model="studioUrl" :placeholder="$t('placeholders.studioUrl')" needsValidation :error="studioUrlError" :valid="isStudioUrlValid" :showValidation="!!studioUrl" @input="validateStudioUrl" />
        </div>

        <div class="pop-up-actions">
          <GeneralButton :label="$t('common.cancel')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" />
          <GeneralButton :label="$t('auth.login.connectButton')" :fullWidth="true" @click="connectToServer" :isActive="isStudioUrlValid" :loading="isConnecting" />
        </div>

        <div v-if="connectionError" class="error-message">{{ connectionError }}</div>

        <div class="additional-actions">
          <div @click="setLoginMode('cloud')" class="studio-reveal-link">{{ $t('auth.login.loginToCloud') }}</div>
        </div>
      </template>

      <!-- Studio login (connected) -->
      <template v-if="loginMode === 'studio-login'">
        <div class="login-form">
          <div class="server-badge">
            <div class="server-badge-info">
              <div class="status-dot"></div>
              <div class="server-badge-details">
                <span class="server-badge-name">{{ connectedServerName }}</span>
                <span class="server-badge-url">{{ studioUrl }}</span>
              </div>
            </div>
            <div @click="disconnectServer" class="server-change-link">{{ $t('auth.login.changeServer') }}</div>
          </div>

          <template v-if="studioAuthentication.local_login_enabled && !isCheckingServer">
            <FormInput v-model="username" :placeholder="$t('placeholders.emailAddress')" needsValidation :error="emailError" :valid="isEmailValid" :showValidation="!!username" @input="validateEmail" />

            <FormInput v-model="password" :placeholder="$t('placeholders.password')" isSecret />
          </template>
        </div>

        <div v-if="isCheckingServer" class="server-check">
          <img class="server-check-icon small-icons" :src="iconStore.getAppIcon('loading')" alt="" aria-hidden="true" />
        </div>

        <div v-if="studioAuthentication.local_login_enabled && !isCheckingServer" class="pop-up-actions">
          <GeneralButton :label="$t('common.cancel')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" />
          <GeneralButton :label="$t('common.logIn')" :fullWidth="true" @click="logUserIn(username, password)" :isActive="isLoginFormValid" :loading="isAwaitingResponse" />
        </div>

        <SSOLogin
          v-if="!isAwaitingResponse && !isCheckingServer"
          :providers="studioAuthentication.providers"
          :authHost="studioUrl"
          authMode="studio"
          :studioId="connectedStudioId"
          :defaultProviderId="studioAuthentication.default_provider_id"
          @success="handleSSOSuccess"
          @error="handleSSOError"
        />

        <div v-if="error" class="error-message">{{ error }}</div>

        <div v-if="!isAwaitingResponse && !isCheckingServer" class="additional-actions">
          <div v-if="studioAuthentication.registration_enabled" @click="openStudioSignUp" class="studio-reveal-link">{{ $t('auth.login.signUpToStudio') }}</div>
          <div v-if="studioAuthentication.local_login_enabled" @click="openStudioInvite" class="studio-reveal-link">{{ $t('auth.login.haveStudioInvite') }}</div>
          <div @click="backToCloudLogin" class="studio-reveal-link">{{ $t('auth.login.loginToCloud') }}</div>
        </div>
      </template>

      <!-- Studio invite / sign up (connected) -->
      <template v-if="loginMode === 'studio-invite' || loginMode === 'studio-signup'">
        <div class="login-form">
          <div class="server-badge">
            <div class="server-badge-info">
              <div class="status-dot"></div>
              <div class="server-badge-details">
                <span class="server-badge-name">{{ connectedServerName }}</span>
                <span class="server-badge-url">{{ studioUrl }}</span>
              </div>
            </div>
            <div @click="disconnectServer" class="server-change-link">{{ $t('auth.login.changeServer') }}</div>
          </div>

          <template v-if="loginMode === 'studio-invite' && !inviteLoaded">
            <FormInput v-model="inviteToken" :placeholder="$t('auth.studioSetup.inviteTokenPlaceholder')" />
          </template>

          <template v-else>
            <div class="form-row">
              <FormInput v-model="registerForm.first_name" :placeholder="$t('auth.signUp.firstName')" />
              <FormInput v-model="registerForm.last_name" :placeholder="$t('auth.signUp.lastName')" />
            </div>

            <FormInput v-model="registerForm.username" :placeholder="$t('auth.signUp.username')" />

            <FormInput
              v-model="registerForm.email"
              :placeholder="$t('auth.signUp.emailAddress')"
              :disabled="loginMode === 'studio-invite'"
              needsValidation
              :error="registerEmailError"
              :valid="isRegisterEmailValid"
              :showValidation="Boolean(registerForm.email) && loginMode === 'studio-signup'"
            />

            <FormInput
              v-model="registerForm.password"
              :placeholder="$t('auth.signUp.password')"
              isSecret
              needsValidation
              :error="passwordValidation || ''"
              :valid="Boolean(registerForm.password) && !passwordValidation"
              :showValidation="Boolean(registerForm.password)"
            />

            <FormInput
              v-model="registerForm.confirm_password"
              :placeholder="$t('auth.signUp.confirmPassword')"
              isSecret
              needsValidation
              :error="confirmPasswordError"
              :valid="Boolean(registerForm.confirm_password) && passwordsMatch"
              :showValidation="Boolean(registerForm.confirm_password)"
            />
          </template>
        </div>

        <div v-if="loginMode === 'studio-invite' && !inviteLoaded" class="pop-up-actions">
          <GeneralButton :label="$t('common.cancel')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" />
          <GeneralButton :label="$t('auth.studioSetup.loadInviteButton')" :fullWidth="true" @click="loadInviteDetails" :isActive="Boolean(inviteToken.trim())" :loading="isLoadingInvite" />
        </div>

        <div v-else class="pop-up-actions">
          <GeneralButton :label="$t('common.cancel')" :fullWidth="true" :buttonFunction="closeModal" :colored="false" />
          <GeneralButton :label="$t('auth.studioSetup.createAccountButton')" :fullWidth="true" @click="handleStudioRegister" :isActive="isStudioRegisterFormValid" :loading="isAwaitingResponse" />
        </div>

        <div v-if="error" class="error-message">{{ error }}</div>

        <div v-if="!isAwaitingResponse && !isLoadingInvite" class="additional-actions">
          <div @click="returnToStudioLogin" class="studio-reveal-link">{{ $t('auth.studioSetup.haveStudioAccount') }} {{ $t('auth.studioSetup.signInLink') }}</div>
          <div v-if="loginMode === 'studio-signup' && studioAuthentication.local_login_enabled" @click="openStudioInvite" class="studio-reveal-link">{{ $t('auth.login.haveStudioInvite') }}</div>
        </div>
      </template>

    </div>
  </div>
</template>

<script setup>
// imports
import { computed, onMounted, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';

// components
import FormInput from '@/instances/desktop/components/FormInput.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import SSOLogin from '@/instances/desktop/components/SSOLogin.vue';

// services
import { AuthService, SettingsService, StudioService } from '@/services';

// stores
import { useAccountStore } from '@/stores/accounts';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useThemeStore } from '@/stores/theme';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';

const accountStore = useAccountStore();
const { t } = useI18n();
const iconStore = useIconStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const stageStore = useStageStore();
const themeStore = useThemeStore();
const trayStates = useTrayStates();
const userStore = useUserStore();

// refs
const connectedServerName = ref('');
const connectedStudioId = ref('');
const connectionError = ref('');
const emailError = ref('');
const error = ref('');
const isAwaitingResponse = ref(false);
const isCheckingServer = ref(false);
const isConnecting = ref(false);
const isLoadingInvite = ref(false);
const inviteLoaded = ref(false);
const inviteToken = ref('');
const loginMode = ref(modals.loginModalInitialMode || 'cloud');
const password = ref('');
const projectDirectoryExists = ref(false);
const registerForm = reactive({
  first_name: '',
  last_name: '',
  username: '',
  email: '',
  password: '',
  confirm_password: '',
});
const studioUrl = ref('');
const studioUrlError = ref('');
const studioAuthentication = ref({
  local_login_enabled: true,
  registration_enabled: true,
  providers: [],
});
const username = ref('');

const emailRegex = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

// constants
const title = computed(() => {
  if (loginMode.value === 'studio-connect' || loginMode.value === 'studio-invite') {
    return t('components.sidePane.connectToStudio');
  }
  if (loginMode.value === 'studio-signup') {
    return t('auth.signUp.title');
  }
  return t('modals.loginTitle');
});
const headerIcon = computed(() => {
  if (loginMode.value === 'studio-connect' || loginMode.value === 'studio-invite') {
    return 'website-link';
  }
  if (loginMode.value === 'studio-signup') {
    return 'person-plus';
  }
  return 'login';
});

// computed
// Returns whether the email is valid.
const isEmailValid = computed(() => {
  if (!username.value) return false;
  return emailRegex.test(username.value);
});

const isRegisterEmailValid = computed(() => {
  if (!registerForm.email) return false;
  return emailRegex.test(registerForm.email.trim());
});

const registerEmailError = computed(() => {
  if (!registerForm.email || loginMode.value !== 'studio-signup') return '';
  return isRegisterEmailValid.value ? '' : 'Please enter a valid email address';
});

const passwordValidation = computed(() => {
  const pwd = registerForm.password;
  if (!pwd) return null;

  const lowerPassword = pwd.toLowerCase();
  const patterns = [
    { value: registerForm.username.toLowerCase(), errorMessage: t('auth.signUp.passwordContainsEmailOrUsername') },
    { value: registerForm.email.toLowerCase().split('@')[0], errorMessage: t('auth.signUp.passwordContainsEmailOrUsername') },
    { value: registerForm.first_name.toLowerCase(), errorMessage: t('auth.signUp.passwordContainsFirstName') },
    { value: registerForm.last_name.toLowerCase(), errorMessage: t('auth.signUp.passwordContainsLastName') },
  ];

  for (const pattern of patterns) {
    if (!pattern.value) continue;
    const escaped = pattern.value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    if (new RegExp(escaped, 'i').test(lowerPassword)) return pattern.errorMessage;
  }

  const rules = [
    { regex: /.{8,}/, errorMessage: t('auth.signUp.passwordMinLength') },
    { regex: /[A-Z]/, errorMessage: t('auth.signUp.passwordUppercase') },
    { regex: /[a-z]/, errorMessage: t('auth.signUp.passwordLowercase') },
    { regex: /\d/, errorMessage: t('auth.signUp.passwordNumber') },
    { regex: /[@$!%*?&]/, errorMessage: t('auth.signUp.passwordSpecialChar') },
  ];

  for (const rule of rules) {
    if (!rule.regex.test(pwd)) return rule.errorMessage;
  }

  return null;
});

const passwordsMatch = computed(() => registerForm.password === registerForm.confirm_password);

const confirmPasswordError = computed(() => {
  if (!registerForm.confirm_password || passwordsMatch.value) return '';
  return t('auth.signUp.passwordsDoNotMatch');
});

const isStudioRegisterFormValid = computed(() => {
  return Boolean(
    registerForm.first_name.trim()
    && registerForm.username.trim()
    && isRegisterEmailValid.value
    && registerForm.password
    && !passwordValidation.value
    && passwordsMatch.value
  );
});

// Returns whether the login form has valid values.
const isLoginFormValid = computed(() => {
  return isEmailValid.value && password.value !== '';
});

// Returns whether the studio URL is valid.
const isStudioUrlValid = computed(() => {
  if (!studioUrl.value) return false;
  const trimmed = studioUrl.value.trim();
  if (trimmed.toLowerCase().startsWith('clustta://invite')) {
    return true;
  }
  const urlRegex = /^https?:\/\/[a-zA-Z0-9][-a-zA-Z0-9]*(\.[a-zA-Z0-9][-a-zA-Z0-9]*)+(:\d+)?(\/.*)?$/;
  return urlRegex.test(trimmed);
});

// methods

const resetStudioRegistrationState = () => {
  inviteLoaded.value = false;
  inviteToken.value = '';
  registerForm.first_name = '';
  registerForm.last_name = '';
  registerForm.username = '';
  registerForm.email = '';
  registerForm.password = '';
  registerForm.confirm_password = '';
};

const parseInviteLink = (rawInput) => {
  try {
    const parsed = new URL(rawInput.trim());
    const token = parsed.searchParams.get('token');
    if (!token) return null;
    if (parsed.protocol === 'clustta:' && parsed.hostname === 'invite') {
      const serverUrl = parsed.searchParams.get('server') || '';
      return serverUrl ? { serverUrl, token } : null;
    }
    if ((parsed.protocol === 'http:' || parsed.protocol === 'https:') && parsed.pathname.endsWith('/invite')) {
      const serverUrl = parsed.origin + parsed.pathname.slice(0, -'/invite'.length);
      return { serverUrl, token };
    }
  } catch {
    return null;
  }
  return null;
};

// Navigates back to cloud login, clearing studio state.
const backToCloudLogin = () => {
  loginMode.value = 'cloud';
  studioUrl.value = '';
  studioUrlError.value = '';
  connectedServerName.value = '';
  connectedStudioId.value = '';
  studioAuthentication.value = { local_login_enabled: true, registration_enabled: true, providers: [] };
  connectionError.value = '';
  error.value = '';
  resetStudioRegistrationState();
};

// Closes the modal.
const closeModal = () => {
  modals.disableAllModals();
};

// Applies the studio's live identity and authentication policy.
const applyStudioInfo = (info, url) => {
  connectedServerName.value = info.name || url;
  connectedStudioId.value = info.id || '';
  const auth = info.capabilities?.authentication;
  const providers = Array.isArray(auth?.providers) ? auth.providers : [];
  studioAuthentication.value = {
    local_login_enabled: providers.length === 0 ? true : (auth?.local_login_enabled ?? true),
    registration_enabled: auth?.registration_enabled ?? true,
    default_provider_id: auth?.default_provider_id || '',
    providers,
  };
  studioUrl.value = url;
};

// Connects to the studio server and retrieves its info.
const connectToServer = async () => {
  if (!isStudioUrlValid.value || isConnecting.value) return;

  isConnecting.value = true;
  connectionError.value = '';
  error.value = '';

  const invite = parseInviteLink(studioUrl.value);
  const normalizedUrl = normalizeStudioUrl(invite ? invite.serverUrl : studioUrl.value);

  try {
    const info = await StudioService.GetStudioInfo(normalizedUrl);
    applyStudioInfo(info, normalizedUrl);
    if (invite) {
      resetStudioRegistrationState();
      inviteToken.value = invite.token;
      loginMode.value = 'studio-invite';
      await loadInviteDetails();
      return;
    }
    loginMode.value = 'studio-login';
  } catch (err) {
    console.log(err);
    connectionError.value = t('auth.login.connectionFailed');
  } finally {
    isConnecting.value = false;
  }
};

// Disconnects from the connected server and returns to URL input.
const disconnectServer = () => {
  loginMode.value = 'studio-connect';
  connectedServerName.value = '';
  connectedStudioId.value = '';
  studioAuthentication.value = { local_login_enabled: true, registration_enabled: true, providers: [] };
  connectionError.value = '';
  error.value = '';
  resetStudioRegistrationState();
};

const openStudioInvite = () => {
  resetStudioRegistrationState();
  error.value = '';
  loginMode.value = 'studio-invite';
};

const openStudioSignUp = () => {
  resetStudioRegistrationState();
  error.value = '';
  loginMode.value = 'studio-signup';
};

const returnToStudioLogin = () => {
  resetStudioRegistrationState();
  error.value = '';
  loginMode.value = 'studio-login';
};

const extractErrorMessage = (err, fallback = '') => {
  const raw = String(err?.message || err?.response?.data?.message || err || '').trim();
  if (!raw) return fallback;
  try {
    const parsed = JSON.parse(raw);
    const extracted = parsed?.message || parsed?.error || parsed?.detail;
    if (typeof extracted === 'string' && extracted.trim()) {
      return extracted.trim();
    }
  } catch {
    // Plain text error message
  }
  return raw;
};

const loadInviteDetails = async () => {
  if (!inviteToken.value.trim() || isLoadingInvite.value) return;
  isLoadingInvite.value = true;
  error.value = '';
  let rawToken = inviteToken.value.trim();
  const parsedInvite = parseInviteLink(rawToken);
  if (parsedInvite) {
    studioUrl.value = parsedInvite.serverUrl;
    rawToken = parsedInvite.token;
    inviteToken.value = parsedInvite.token;
  }
  const normalizedUrl = normalizeStudioUrl(studioUrl.value);
  try {
    const details = await AuthService.GetStudioInvite(normalizedUrl, rawToken);
    if (!details.local_login_enabled) {
      error.value = t('auth.login.localLoginDisabled');
      return;
    }
    if (details.studio_name) {
      connectedServerName.value = details.studio_name;
    }
    registerForm.email = details.email || '';
    inviteLoaded.value = true;
  } catch (err) {
    error.value = extractErrorMessage(err, t('auth.login.connectionFailed'));
  } finally {
    isLoadingInvite.value = false;
  }
};

const handleStudioRegister = async () => {
  if (!isStudioRegisterFormValid.value || isAwaitingResponse.value) return;

  isAwaitingResponse.value = true;
  error.value = '';
  const normalizedUrl = normalizeStudioUrl(studioUrl.value);

  try {
    if (loginMode.value === 'studio-invite') {
      await AuthService.AcceptStudioInvite(
        normalizedUrl,
        inviteToken.value.trim(),
        registerForm.first_name,
        registerForm.last_name,
        registerForm.username,
        registerForm.password,
        registerForm.confirm_password
      );
      notificationStore.addNotification(
        t('auth.signUp.registrationSuccessful'),
        t('auth.studioSetup.inviteAccountCreated', { url: normalizedUrl }),
        'success'
      );
    } else {
      await AuthService.RegisterWithHost(
        registerForm.first_name,
        registerForm.last_name,
        registerForm.username,
        registerForm.email,
        registerForm.password,
        registerForm.confirm_password,
        normalizedUrl
      );
      notificationStore.addNotification(
        t('auth.signUp.registrationSuccessful'),
        t('auth.signUp.studioAccountCreated', { url: normalizedUrl }),
        'success'
      );
    }

    username.value = registerForm.email;
    password.value = '';
    resetStudioRegistrationState();
    loginMode.value = 'studio-login';
  } catch (err) {
    console.log(err);
    const errorMessage = extractErrorMessage(err, t('auth.signUp.registrationFailedDefault'));
    error.value = errorMessage;
    notificationStore.errorNotification(t('auth.signUp.registrationFailed'), errorMessage);
  } finally {
    isAwaitingResponse.value = false;
  }
};

// Handles enter key press to submit login.
const handleEnterKey = (event) => {
  if (event.key !== 'Enter' || isCheckingServer.value) return;
  if (loginMode.value === 'studio-connect') {
    connectToServer();
  } else if (loginMode.value === 'studio-invite') {
    if (!inviteLoaded.value) {
      loadInviteDetails();
    } else {
      handleStudioRegister();
    }
  } else if (loginMode.value === 'studio-signup') {
    handleStudioRegister();
  } else {
    logUserIn(username.value, password.value);
  }
};

// Handles SSO error from the SSOLogin component.
const handleSSOError = (message) => {
  error.value = message;
};

const shouldResetWorkspace = (authenticatedUser) => {
  return accountStore.isAdditionalAccount || userStore.user?.id !== authenticatedUser.id;
};

// Handles SSO success from the SSOLogin component.
const handleSSOSuccess = async (data) => {
  error.value = '';
  isAwaitingResponse.value = true;

  try {
    if (shouldResetWorkspace(data.user)) {
      userStore.$reset();
      projectStore.$reset();
      trayStates.$reset();
    }
    modals.setModalVisibility('loginModal', false);
    userStore.user = data.user;
    userStore.isUserAuthenticated = true;
    await accountStore.refreshAccounts();
    projectDirectoryExists.value = await SettingsService.GetProjectDirectory();

    if (accountStore.isAdditionalAccount) {
      await accountStore.switchToAccount(data.user.id, {
        userStore,
        projectStore,
        trayStates,
        themeStore,
        notificationStore,
        stageStore
      });
      if (!projectDirectoryExists.value) {
        setDirectories();
      }
    } else {
      await themeStore.initializeTheme();
      await projectStore.loadStudios();
      if (projectDirectoryExists.value) {
        await loadProjects();
        modals.setModalVisibility('loginModal', false);
      } else {
        setDirectories();
      }
    }
  } catch (err) {
    console.log(err);
    isAwaitingResponse.value = false;
    error.value = 'Failed to initialize after sign-in. Please try again.';
  }
};

// Loads projects for the user.
const loadProjects = async () => {
  await projectStore.loadProjects();
  trayStates.refreshData();
};

// Logs the user in with provided credentials.
const logUserIn = async (usernameValue, passwordValue) => {
  isAwaitingResponse.value = true;
  error.value = '';
  const isStudioLogin = loginMode.value === 'studio-login';
  const normalizedStudioUrl = isStudioLogin ? normalizeStudioUrl(studioUrl.value) : '';
  const loginPromise = isStudioLogin
    ? AuthService.LoginWithHost(usernameValue, passwordValue, normalizedStudioUrl, 'studio', '')
    : AuthService.Login(usernameValue, passwordValue);

  await loginPromise
    .then(async (data) => {
      if (shouldResetWorkspace(data.user)) {
        userStore.$reset();
        projectStore.$reset();
        trayStates.$reset();
      }
      modals.setModalVisibility('loginModal', false);
      userStore.user = data.user;
      userStore.isUserAuthenticated = true;
      await accountStore.refreshAccounts();
      projectDirectoryExists.value = await SettingsService.GetProjectDirectory();

      if (accountStore.isAdditionalAccount) {
        await accountStore.switchToAccount(data.user.id, {
          userStore,
          projectStore,
          trayStates,
          themeStore,
          notificationStore,
          stageStore
        });
        if (!projectDirectoryExists.value) {
          setDirectories();
        }
      } else {
        await themeStore.initializeTheme();
        await projectStore.loadStudios();
        if (projectDirectoryExists.value) {
          await loadProjects();
          trayStates.refreshData();
          modals.setModalVisibility('loginModal', false);
        } else {
          setDirectories();
        }
      }
    })
    .catch((err) => {
      console.log(err);
      isAwaitingResponse.value = false;
      const errorMessage = extractErrorMessage(err, t('auth.login.checkCredentials'));
      error.value = errorMessage;
      notificationStore.errorNotification(t('notifications.errorLoggingIn'), errorMessage);
    });
};

// Normalizes studio URL to ensure proper format.
const normalizeStudioUrl = (url) => {
  if (!url) return '';
  let normalized = url.trim().replace(/\/+$/, '');
  if (!normalized.startsWith('http://') && !normalized.startsWith('https://')) {
    normalized = 'https://' + normalized;
  }
  try {
    const parsed = new URL(normalized);
    if (parsed.hostname === '0.0.0.0' || parsed.hostname === '[::]' || parsed.hostname === '::') {
      parsed.hostname = '127.0.0.1';
    }
    return parsed.toString().replace(/\/+$/, '');
  } catch {
    return normalized;
  }
};

// The stored studio policy may be stale, so always re-check the server before showing login options.
onMounted(async () => {
  if (modals.loginModalInitialMode === 'studio-connect') return;
  if (!accountStore.isStudioAuth || !accountStore.authHost) return;

  const url = normalizeStudioUrl(accountStore.authHost);
  studioUrl.value = url;
  connectedServerName.value = url;
  loginMode.value = 'studio-login';
  isCheckingServer.value = true;

  try {
    const info = await StudioService.GetStudioInfo(url);
    applyStudioInfo(info, url);
  } catch (err) {
    console.log(err);
    loginMode.value = 'studio-connect';
    connectionError.value = t('auth.login.connectionFailed');
  } finally {
    isCheckingServer.value = false;
  }
});

// Opens the directory onboarding modal.
const setDirectories = async () => {
  modals.setModalVisibility('dirOnboardModal', true);
};

// Sets the login mode and resets errors.
const setLoginMode = (mode) => {
  loginMode.value = mode;
  error.value = '';
  connectionError.value = '';
};

// Validates the email format.
const validateEmail = () => {
  if (!username.value) {
    emailError.value = '';
    return;
  }
  emailError.value = isEmailValid.value ? '' : 'Please enter a valid email address';
};

// Validates the studio URL format.
const validateStudioUrl = () => {
  if (!studioUrl.value) {
    studioUrlError.value = '';
    return;
  }
  studioUrlError.value = isStudioUrlValid.value ? '' : 'Please enter a valid URL';
};
</script>


<style scoped>

.server-check {
  display: flex;
  justify-content: center;
  width: 100%;
  padding: 1rem 0;
}

.server-check-icon {
  width: 24px;
  height: 24px;
  animation: loadingRotate .5s linear infinite;
}

@keyframes loadingRotate {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.modal-container {
  justify-content: flex-start;
  align-items: flex-start;
  max-height: 90vh;
}

.general-container {
  padding-top: 1rem;
}

.studio-info-text {
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  color: var(--text);
  font-size: 14px;
  padding: 0 0 0.25rem;
  box-sizing: border-box;
  opacity: 0.8;
}

.studio-info-text p {
  margin: 0;
}

.form-row {
  display: flex;
  gap: 0.5rem;
  width: 100%;
}

.login-form {
  display: flex;
  box-sizing: border-box;
  height: max-content;
  width: 100%;
  flex-direction: column;
  align-items: center;
  justify-content: space-around;
  overflow: hidden;
}

.additional-actions {
  display: flex;
  box-sizing: border-box;
  padding: 0.25rem 0 0;
  flex-direction: column;
  align-items: center;
  gap: 0.5rem;
  width: 100%;
  font-weight: 300;
  font-size: 13px;
  justify-content: center;
}

.error-message {
  text-align: center;
  font-size: 0.8rem;
  color: var(--error-red, #ef4444);
  padding: 0.3rem 0.5rem;
}

.server-badge {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 0.6rem 1rem;
  margin-bottom: 0.5rem;
  border-radius: var(--large-radius);
  background-color: var(--bg);
  outline: var(--transparent-line);
  outline-offset: -1px;
  gap: 1rem;
  width: 100%;
  box-sizing: border-box;
  transition: border-radius 0.2s;
}

.server-badge:hover {
  border-radius: var(--normal-radius);
}

.server-badge-info {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}

.server-badge-details {
  display: flex;
  flex-direction: column;
  gap: 0.1rem;
}

.server-badge-name {
  font-size: 0.85rem;
  font-weight: 500;
  color: var(--text);
  opacity: 0.9;
}

.server-badge-url {
  font-size: 0.7rem;
  color: var(--text);
  opacity: 0.4;
  font-weight: 300;
}

.server-change-link {
  font-size: 0.75rem;
  color: var(--text);
  opacity: 0.5;
  cursor: pointer;
  transition: opacity 0.2s;
}

.server-change-link:hover {
  opacity: 1;
}

.status-dot {
  position: relative;
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background-color: #22c55e;
}

.studio-reveal-link {
  font-size: 0.8rem;
  color: var(--text);
  opacity: 0.5;
  cursor: pointer;
  transition: opacity 0.2s;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.studio-reveal-link:hover {
  opacity: 0.9;
}
</style>

