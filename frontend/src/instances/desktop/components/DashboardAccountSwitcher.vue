<template>
  <div class="dashboard-account-switcher">
    <div
      ref="triggerRef"
      class="dashboard-account-trigger"
      :class="{ 'is-hidden-by-popover': isExpanded }"
      role="button"
      tabindex="0"
      :aria-expanded="isExpanded"
      :aria-label="$t('settings.navigation.account')"
      @click="togglePopover"
      @keydown.enter.prevent="togglePopover"
      @keydown.space.prevent="togglePopover"
    >
      <div class="account-item">
        <div class="account-avatar">
          <div class="profile-picture" :class="{ 'is-studio-avatar': isStudioAccount(currentAccount, true) }" :style="{ backgroundColor: profileColor(currentAccount?.id) }">
            <img v-if="currentAccount?.photo" class="profile-img" :src="currentAccount.photo" />
            <img v-else-if="currentAccount?.id" class="profile-img" :src="generateAvatar(currentAccount.id)" />
            <img v-else class="small-icons" :src="getAppIcon('person')" alt="" />
          </div>
        </div>
        <div class="account-info">
          <div class="account-name">{{ displayName }}</div>
          <div v-if="!isOfflineMode && getAccountSubtitle(currentAccount, true)" class="account-email">{{ getAccountSubtitle(currentAccount, true) }}</div>
        </div>
        <div class="account-status">
          <span v-if="isOfflineMode" class="status-indicator offline" v-tooltip="$t('menus.offlineModeTooltip')">●</span>
          <span v-else class="status-indicator active">●</span>
        </div>
      </div>

      <div v-if="!isOfflineMode" v-stop-propagation class="account-actions-reveal" @click.stop>
        <ActionButton
          :icon="getAppIcon('cog')"
          :showLabel="false"
          :fullWidth="false"
          v-tooltip="$t('menus.accountSettings')"
          :buttonFunction="openAccountSettings"
        />
        <ActionButton
          :icon="getAppIcon('logout')"
          :showLabel="false"
          :fullWidth="false"
          v-tooltip="$t('common.signOut')"
          :buttonFunction="signOutCurrentAccount"
        />
      </div>
    </div>

    <Teleport to="#app">
      <div
        v-if="isExpanded"
        ref="popoverRef"
        v-stop-propagation
        class="dashboard-account-popover"
        :style="popoverStyle"
      >
        <div class="account-actions">
          <ActionButton
            v-if="!isOfflineMode"
            :icon="getAppIcon('person-plus')"
            :showLabel="true"
            :fullWidth="true"
            :label="$t('menus.addAccount')"
            :buttonFunction="addAccount"
          />
          <ActionButton
            v-else
            :icon="getAppIcon('login')"
            :showLabel="true"
            :fullWidth="true"
            :label="$t('common.signIn')"
            :buttonFunction="signInFromOffline"
          />
        </div>

        <span v-if="visibleAdditionalAccounts.length > 0" class="menu-divider"></span>

        <div v-if="visibleAdditionalAccounts.length > 0" class="additional-accounts-section app-scrollbar">
          <div
            v-for="account in visibleAdditionalAccounts"
            :key="account.id"
            class="account-item-container"
          >
            <div class="account-item clickable-account" @click="switchToAccount(account.id)">
              <div class="account-avatar">
                <div class="profile-picture" :class="{ 'is-studio-avatar': isStudioAccount(account) }" :style="{ backgroundColor: profileColor(account.id) }">
                  <img v-if="account.photo" class="profile-img" :src="account.photo" />
                  <img v-else class="profile-img" :src="generateAvatar(account.id)" />
                </div>
              </div>
              <div class="account-info">
                <div class="account-name">{{ account.first_name }} {{ account.last_name }}</div>
                <div v-if="getAccountSubtitle(account)" class="account-email">{{ getAccountSubtitle(account) }}</div>
              </div>
            </div>
            <div v-stop-propagation class="account-actions-reveal" @click.stop>
              <ActionButton
                :icon="getAppIcon('logout')"
                :showLabel="false"
                :fullWidth="false"
                v-tooltip="$t('menus.removeAccount')"
                :buttonFunction="() => removeAccountFromList(account.id)"
              />
            </div>
          </div>
        </div>

        <span class="menu-divider"></span>

        <div class="current-account-section">
          <div class="account-item-container current-account-container">
            <div class="account-item current-account" @click="closePopover">
              <div class="account-avatar">
                <div class="profile-picture" :class="{ 'is-studio-avatar': isStudioAccount(currentAccount, true) }" :style="{ backgroundColor: profileColor(currentAccount?.id) }">
                  <img v-if="currentAccount?.photo" class="profile-img" :src="currentAccount.photo" />
                  <img v-else-if="currentAccount?.id" class="profile-img" :src="generateAvatar(currentAccount.id)" />
                  <img v-else class="small-icons" :src="getAppIcon('person')" alt="" />
                </div>
              </div>
              <div class="account-info">
                <div class="account-name">{{ displayName }}</div>
                <div v-if="!isOfflineMode && getAccountSubtitle(currentAccount, true)" class="account-email">{{ getAccountSubtitle(currentAccount, true) }}</div>
              </div>
              <div class="account-status">
                <span v-if="isOfflineMode" class="status-indicator offline" v-tooltip="$t('menus.offlineModeTooltip')">●</span>
                <span v-else class="status-indicator active">●</span>
              </div>
            </div>
            <div v-if="!isOfflineMode" v-stop-propagation class="account-actions-reveal" @click.stop>
              <ActionButton
                :icon="getAppIcon('cog')"
                :showLabel="false"
                :fullWidth="false"
                v-tooltip="$t('menus.accountSettings')"
                :buttonFunction="openAccountSettings"
              />
              <ActionButton
                :icon="getAppIcon('logout')"
                :showLabel="false"
                :fullWidth="false"
                v-tooltip="$t('common.signOut')"
                :buttonFunction="signOutCurrentAccount"
              />
            </div>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';
import { generateAvatar } from '@/lib/avatar';
import { useAccountActions } from '@/composables/useAccountActions';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useAccountStore } from '@/stores/accounts';
import { useIconStore } from '@/stores/icons';

const POPOVER_PAD_X = 6;
const POPOVER_PAD_Y = 6;
const VIEWPORT_MARGIN = 8;
const MIN_POPOVER_MAX_HEIGHT = 160;

const props = defineProps({
  compactSwitcher: { type: Boolean, default: false }
});

const accountStore = useAccountStore();
const iconStore = useIconStore();

const triggerRef = ref(null);
const popoverRef = ref(null);
const isExpanded = ref(false);
const popoverRect = ref({
  left: VIEWPORT_MARGIN,
  bottom: VIEWPORT_MARGIN,
  width: 224,
  maxHeight: 360
});

const closePopover = () => {
  isExpanded.value = false;
};

const {
  additionalAccounts,
  currentAccount,
  isOfflineMode,
  profileColor,
  isStudioAccount,
  getAccountSubtitle,
  ensureAccountsLoaded,
  addAccount,
  openAccountSettings,
  removeAccountFromList,
  signInFromOffline,
  signOutCurrentAccount,
  switchToAccount
} = useAccountActions({
  onClose: closePopover
});

const displayName = computed(() => {
  if (!currentAccount.value) return 'No User';
  return `${currentAccount.value.first_name || ''} ${currentAccount.value.last_name || ''}`.trim() || 'No User';
});

const studioGroupKey = (account) => {
  if (!account) return '';
  if (account.studio_id) return account.studio_id;
  return (account.auth_host || '').trim().replace(/\/+$/, '').toLowerCase();
};

const visibleAdditionalAccounts = computed(() => {
  if (!props.compactSwitcher) return additionalAccounts.value;
  if (!isStudioAccount(currentAccount.value, true)) return [];
  const activeKey = studioGroupKey({
    studio_id: accountStore.currentAccount?.studio_id || currentAccount.value?.studio_id || '',
    auth_host: accountStore.authHost || accountStore.currentAccount?.auth_host || currentAccount.value?.auth_host || '',
  });
  if (!activeKey) return [];
  return additionalAccounts.value.filter(
    (account) => account.auth_mode === 'studio' && studioGroupKey(account) === activeKey,
  );
});

const popoverStyle = computed(() => ({
  left: `${popoverRect.value.left}px`,
  bottom: `${popoverRect.value.bottom}px`,
  width: `${popoverRect.value.width}px`,
  maxHeight: `${popoverRect.value.maxHeight}px`
}));

const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

const updatePopoverPosition = () => {
  if (!triggerRef.value) return;
  const rect = triggerRef.value.getBoundingClientRect();
  const left = Math.max(VIEWPORT_MARGIN, rect.left - POPOVER_PAD_X);
  const right = rect.right + POPOVER_PAD_X;
  const width = Math.max(rect.width, right - left);
  const bottom = Math.max(VIEWPORT_MARGIN, window.innerHeight - rect.bottom - POPOVER_PAD_Y);
  const maxHeight = Math.max(MIN_POPOVER_MAX_HEIGHT, rect.bottom - VIEWPORT_MARGIN);

  popoverRect.value = { left, bottom, width, maxHeight };
};

const togglePopover = async () => {
  if (isExpanded.value) {
    closePopover();
    return;
  }
  updatePopoverPosition();
  isExpanded.value = true;
  await nextTick();
  updatePopoverPosition();
};

const handleDocumentPointerDown = (event) => {
  if (!isExpanded.value) return;
  if (triggerRef.value?.contains(event.target)) return;
  if (popoverRef.value?.contains(event.target)) return;
  closePopover();
};

const handleDocumentKeydown = (event) => {
  if (isExpanded.value && event.key === 'Escape') {
    closePopover();
  }
};

const handleWindowResize = () => {
  if (!isExpanded.value) return;
  updatePopoverPosition();
};

onMounted(() => {
  ensureAccountsLoaded();
  document.addEventListener('pointerdown', handleDocumentPointerDown, true);
  document.addEventListener('keydown', handleDocumentKeydown);
  window.addEventListener('resize', handleWindowResize);
});

onBeforeUnmount(() => {
  document.removeEventListener('pointerdown', handleDocumentPointerDown, true);
  document.removeEventListener('keydown', handleDocumentKeydown);
  window.removeEventListener('resize', handleWindowResize);
});
</script>

<style scoped>

.dashboard-account-switcher {
  width: 100%;
  box-sizing: border-box;
}

.dashboard-account-trigger {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  width: 100%;
  box-sizing: border-box;
  border-radius: var(--large-radius);
  cursor: pointer;
  transition: background-color var(--motion-duration-fast) ease;
}

.dashboard-account-trigger:hover,
.dashboard-account-trigger:focus-visible {
  background-color: var(--surface-2);
  outline: none;
}

.dashboard-account-trigger.is-hidden-by-popover {
  visibility: hidden;
  pointer-events: none;
}

.dashboard-account-popover {
  position: fixed;
  z-index: 100000;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  padding: 6px;
  border-radius: var(--large-radius);
  background-color: var(--surface-2);
  outline: var(--transparent-line);
  outline-offset: -1px;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.35);
  overflow: hidden;
  --motion-entry-offset: 10px;
  --motion-entry-scale: 0.96;
  --motion-overshoot-scale: 1.018;
  transform-origin: bottom center;
  animation: var(--motion-surface-animation) var(--motion-duration-standard) var(--motion-easing-bounce) both;
  will-change: transform, opacity;
}

.account-actions {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  flex-shrink: 0;
}

.additional-accounts-section {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-height: 0;
  overflow-y: auto;
}

.current-account-section {
  flex-shrink: 0;
}

.account-item-container {
  display: flex;
  align-items: center;
  gap: 0.35rem;
  width: 100%;
  box-sizing: border-box;
}

.current-account-container {
  margin-bottom: 0;
}

.account-item {
  display: flex;
  align-items: center;
  gap: 0.65rem;
  padding: 0.45rem 0.55rem;
  border-radius: var(--normal-radius);
  transition: background-color var(--motion-duration-fast) ease;
  flex: 1;
  min-width: 0;
  overflow: hidden;
}

.current-account {
  cursor: pointer;
  background-color: var(--dark-glass);
  border: 1px solid var(--surface-3);
}

.clickable-account {
  cursor: pointer;
}

.clickable-account:hover {
  background-color: var(--dark-glass);
  outline: 1px solid var(--surface-3);
}

.account-actions-reveal {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  flex-shrink: 0;
  max-width: 0;
  opacity: 0;
  overflow: hidden;
  transition: max-width var(--motion-duration-fast) ease, opacity var(--motion-duration-fast) ease;
}

.dashboard-account-trigger:hover .account-actions-reveal,
.dashboard-account-trigger:focus-within .account-actions-reveal,
.account-item-container:hover .account-actions-reveal,
.account-item-container:focus-within .account-actions-reveal {
  max-width: 80px;
  opacity: 1;
}

.account-avatar {
  flex-shrink: 0;
}

.profile-picture {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
}

.profile-picture.is-studio-avatar {
  border-radius: var(--small-radius);
}

.profile-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.account-info {
  flex: 1;
  min-width: 0;
}

.account-name {
  font-weight: 500;
  font-size: 0.875rem;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.account-email {
  font-size: 0.75rem;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.account-status {
  flex-shrink: 0;
}

.status-indicator {
  font-size: 0.75rem;
}

.status-indicator.active {
  color: #22c55e;
}

.status-indicator.offline {
  color: #f59e0b;
}

.menu-divider {
  display: block;
  height: 1px;
  background-color: var(--surface-3);
  margin: 0.4rem 0;
  border: none;
  flex-shrink: 0;
}
</style>
