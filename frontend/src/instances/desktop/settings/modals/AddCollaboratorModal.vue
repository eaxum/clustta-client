<template>
  <div class="modal-container" ref="modalContainer" v-stop-propagation v-esc="closeModal">
    <HeaderArea :title="$t('modals.addStudioCollaborator')" :icon="getAppIcon('person-plus')" :showSearch="false" />
    <div class="general-container">

      <div class="horizontal-flex">
        <CollaboratorSuggestions :allowMultipleEntries="true" :placeholder="placeholder" :selectedItems="selectedUsers"
          @tagAdded="addUser" @tagRemoved="removeUser" />
      </div>

      <div class="horizontal-flex">
        <DropDownBox :items="studioRoles" :onSelect="selectRole"
          :selectedItem="studioCollaboratorRole" :placeHolder="$t('common.none')" :fullWidth="true" />
      </div>

      <!-- Notification section for non-studio users -->
      <div class="notification-area">
        <div v-if="!isPrivateStudio && newUsers.length > 0" class="horizontal-flex">
          <NotificationBox
            type="invitation"
            :icon="getAppIcon('mail')"
            :iconAlt="$t('common.invitation')"
            :title="$t('modals.invitationRequired')"
            :message="$t('modals.invitationMessage', newUsers.length)"
          />
        </div>

        <div v-if="createdInvites.length > 0" class="invite-results">
          <div class="invite-results-title">{{ $t('modals.createdInviteLinks') }}</div>
          <div v-for="invite in createdInvites" :key="invite.email" class="invite-result-row">
            <div class="invite-result-copy">
              <div class="invite-result-email">{{ invite.email }}</div>
              <div class="invite-result-meta">
                {{ invite.email_sent ? $t('modals.inviteEmailed') : (invite.email_error || $t('modals.inviteLinkReady')) }}
              </div>
              <div v-if="invite.token" class="invite-result-code" @click="copyInviteCode(invite)" :title="$t('modals.copyInviteLink')">
                <span>{{ invite.token }}</span>
                <img class="mini-copy-icon" :src="getAppIcon(copiedInviteCode === invite.email ? 'circle-check' : 'copy')" alt="">
              </div>
              <div class="invite-result-url">{{ invite.invite_url }}</div>
            </div>
            <ActionButton
              :icon="getAppIcon(copiedInviteEmail === invite.email ? 'circle-check' : 'copy')"
              :label="$t('modals.copyInviteLink')"
              :showLabel="false"
              :buttonFunction="() => copyInviteLink(invite)"
            />
          </div>
        </div>
      </div>

      <div class="pop-up-actions">
        <GeneralButton :label="$t('common.close')" :buttonFunction="closeModal" :isActive="!isAwaitingResponse" :colored="false" />
        <GeneralButton :label="$t('common.add')" :buttonFunction="addCollaborators" :isActive="canAddCollaborators"
          :loading="isAwaitingResponse" />
      </div>

    </div>
  </div>
</template>

<script setup>
// imports
import { computed, onMounted, ref, watchEffect } from 'vue';
import { useI18n } from 'vue-i18n';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import CollaboratorSuggestions from '@/instances/common/components/CollaboratorSuggestions.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import NotificationBox from '@/instances/common/components/NotificationBox.vue';

// services
import { AuthService, ClipboardService, StudioService } from "@/services";

// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useEntitlementStore } from '@/stores/entitlements';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useStudioStore } from '@/stores/studio';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';

const entitlementStore = useEntitlementStore();
const iconStore = useIconStore();
const menu = useMenu();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const studioStore = useStudioStore();
const trayStates = useTrayStates();
const userStore = useUserStore();

const { t } = useI18n();

// refs
const isAwaitingResponse = ref(false);
const modalContainer = ref(null);
const selectedUserEmails = ref([]);
const studioCollaboratorRole = ref('admin');
const studioRoles = ref(["admin", "user"]);
const unregisteredUserEmails = ref([]);
const createdInvites = ref([]);
const copiedInviteEmail = ref('');
const copiedInviteCode = ref('');

// constants
const placeholder = t('placeholders.enterNamesOrEmails');

// computed
const isPrivateStudio = computed(() => {
  const studio = projectStore.selectedStudio;
  return !!studio && studio.name !== 'Personal' && !projectStore.isCloudHosted;
});

// Tracks new users who need invitation emails.
const newUsers = computed(() => {
  return selectedUsers.value.filter(user => user.userType === 'new');
});

const studioCollaboratorLimit = computed(() => {
  const studio = projectStore.selectedStudio;
  if (!studio?.id || (studio.hosting_mode && studio.hosting_mode !== 'cloud')) return -1;
  return entitlementStore.studioEntitlements[studio.id]?.limits?.max_collaborators ?? -1;
});
const remainingStudioCollaborators = computed(() => {
  if (studioCollaboratorLimit.value === -1) return -1;
  return Math.max(studioCollaboratorLimit.value - studioStore.studioUsers.length, 0);
});
const studioCollaboratorUsageLabel = computed(() => {
  return t('settings.collaboratorsOf', {
    used: studioStore.studioUsers.length,
    limit: studioCollaboratorLimit.value,
  });
});
const canAddCollaborators = computed(() => {
  if (!selectedUsers.value.length || !entitlementStore.isStudioActive) return false;
  if (remainingStudioCollaborators.value === -1) return true;
  return selectedUsers.value.length <= remainingStudioCollaborators.value;
});

// Aggregates selected users from different sources.
const selectedUsers = computed(() => {
  const studioUsers = studioStore.studioUsers
    .map(user => ({
      ...user,
      full_name: `${user.first_name} ${user.last_name}`,
      avatarColor: userStore.userProfileColor(user.id),
      userType: 'studio'
    }))
    .filter((user) => selectedUserEmails.value.includes(user.email));

  const registeredUsers = selectedUserEmails.value
    .filter(id => !studioStore.studioUsers.some(user => (user.email) === id))
    .map(email => {
      return {
        id: email,
        email: email,
        full_name: email,
        avatarColor: generateAvatarColor(email),
        userType: 'user'
      };
    });

  const unregisteredUsers = unregisteredUserEmails.value
    .filter(id => !studioStore.studioUsers.some(user => (user.email) === id))
    .map(email => {
      return {
        id: email,
        email: email,
        full_name: email,
        avatarColor: generateAvatarColor(email),
        userType: 'new'
      };
    });

  return [...studioUsers, ...registeredUsers, ...unregisteredUsers];
});

// methods
// Adds all selected collaborators to the studio.
const addCollaborators = async () => {
  if (!entitlementStore.isStudioActive) {
    notificationStore.addNotification(t('notifications.studioInactive'), "", "error");
    return;
  }
  if (!canAddCollaborators.value) {
    notificationStore.addNotification(studioCollaboratorUsageLabel.value, "", "error");
    return;
  }

  isAwaitingResponse.value = true;

  let successCount = 0;
  let reactivatedCount = 0;
  let failCount = 0;
  let invitationCount = 0;
  let invitationFailCount = 0;
  let lastError = null;

  try {
    if (isPrivateStudio.value) {
      createdInvites.value = [];
      for (const user of selectedUsers.value) {
        if (user.userType === 'studio') continue;
        try {
          const result = await StudioService.AddCollaborator(user.email, projectStore.selectedStudio.id, studioCollaboratorRole.value);
          if (result?.status === 'reactivated') {
            reactivatedCount++;
          } else if (result?.status === 'invited') {
            createdInvites.value.push({
              email: user.email,
              token: result.token || '',
              invite_url: result.invite_url || result.token || '',
              email_sent: !!result.email_sent,
              email_error: result.email_error || '',
            });
            if (result.email_sent) {
              invitationCount++;
            }
          } else {
            successCount++;
          }
        } catch (error) {
          console.error('Error adding private studio user:', error);
          failCount++;
          lastError = error;
        }
      }

      if (reactivatedCount > 0) {
        notificationStore.addNotification(t('notifications.userReactivatedToStudio'), '', 'success');
      }
      if (successCount > 0) {
        notificationStore.addNotification(t('notifications.usersAddedToStudioSuccessfully', { count: successCount }), '', 'success');
      }
      if (invitationCount > 0) {
        notificationStore.addNotification(t('notifications.invitationsSent', { count: invitationCount }), '', 'info');
      }
      if (failCount > 0) {
        notificationStore.errorNotification(t('notifications.errorAddingUsers'), lastError);
      }

      if (createdInvites.value.length > 0) {
        selectedUserEmails.value = [];
        unregisteredUserEmails.value = [];
      }
      return;
    }

    const globalUsers = [];
    const newUsersList = [];

    for (const user of selectedUsers.value) {
      if (user.userType === 'studio') {
        continue;
      } else {
        try {
          const emailExists = await AuthService.CheckEmailExists(user.email);
          if (emailExists) {
            globalUsers.push(user);
          } else {
            newUsersList.push(user);
          }
        } catch (error) {
          console.error('Error checking email:', error);
          newUsersList.push(user);
        }
      }
    }

    for (const user of globalUsers) {
      try {
        await StudioService.AddCollaborator(user.email, projectStore.selectedStudio.id, studioCollaboratorRole.value);
        successCount++;
      } catch (error) {
        console.error('Error adding global user to studio:', error);
        failCount++;
        lastError = error;
      }
    }

    for (const user of newUsersList) {
      try {
        await AuthService.SendInvitationEmail(
          user.email,
          projectStore.selectedStudio.name || 'Clustta Studio',
          ''
        );
        invitationCount++;
      } catch (error) {
        console.error('Error sending invitation:', error);
        invitationFailCount++;
        lastError = error;
      }
    }

    if (successCount > 0) {
      notificationStore.addNotification(t('notifications.usersAddedToStudioSuccessfully', { count: successCount }), "", "success");
    }
    if (invitationCount > 0) {
      notificationStore.addNotification(t('notifications.invitationsSent', { count: invitationCount }), "", "info");
    }
    if (failCount > 0 || invitationFailCount > 0) {
      notificationStore.errorNotification(t('notifications.errorAddingUsers'), lastError);
    }

  } catch (error) {
    console.error('Error in addCollaborators:', error);
    notificationStore.errorNotification(t('notifications.errorAddingUsers'), error);
  } finally {
    await studioStore.getStudioUsers();
    isAwaitingResponse.value = false;
    if (createdInvites.value.length === 0) {
      closeModal();
    }
    await trayStates.refreshData();
  }
};

// Adds a user to the selected list.
const addUser = (user) => {
  const userEmail = user.email.toLowerCase();
  const studioUserEmails = studioStore.studioUsers.map((user) => user.email);
  if (selectedUserEmails.value.includes(userEmail)) {
    return;
  }
  if (studioUserEmails.includes(userEmail)) {
    notificationStore.addNotification(t('notifications.userAlreadyInStudio'), "", "success");
    return;
  }
  if (remainingStudioCollaborators.value !== -1 && selectedUsers.value.length >= remainingStudioCollaborators.value) {
    notificationStore.addNotification(studioCollaboratorUsageLabel.value, "", "error");
    return;
  } else {
    if (!user.userType) {
      selectedUserEmails.value.push(userEmail);
    }

    if (!studioStore.canManageProject) return;

    if (user.userType !== 'new') {
      selectedUserEmails.value.push(userEmail);
    } else {
      unregisteredUserEmails.value.push(userEmail);
    }
  }
};

// Closes the modal.
const closeModal = () => {
  createdInvites.value = [];
  copiedInviteEmail.value = '';
  copiedInviteCode.value = '';
  modals.setModalVisibility('addCollaboratorModal', false);
};

const copyInviteLink = async (invite) => {
  try {
    await ClipboardService.WriteText(invite.invite_url);
    copiedInviteEmail.value = invite.email;
    notificationStore.addNotification(t('notifications.inviteLinkCopied'), '', 'success');
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorAddingUsers'), error?.message || error);
  }
};

const copyInviteCode = async (invite) => {
  try {
    await ClipboardService.WriteText(invite.token);
    copiedInviteCode.value = invite.email;
    notificationStore.addNotification(t('notifications.inviteLinkCopied'), '', 'success');
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorAddingUsers'), error?.message || error);
  }
};

// Generates a color for avatar based on email.
const generateAvatarColor = (email) => {
  const colors = ['#FF6B6B', '#4ECDC4', '#45B7D1', '#96CEB4', '#FFEAA7', '#DDA0DD', '#98D8C8', '#F7DC6F'];
  let hash = 0;
  for (let i = 0; i < email.length; i++) {
    hash = email.charCodeAt(i) + ((hash << 5) - hash);
  }
  return colors[Math.abs(hash) % colors.length];
};

// Returns the app icon path for the given icon name.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Removes a user from the selected list.
const removeUser = (user) => {
  const userEmail = user.email;
  if (user.userType !== 'new') {
    selectedUserEmails.value = selectedUserEmails.value.filter(t => t !== userEmail);
  } else {
    unregisteredUserEmails.value = unregisteredUserEmails.value.filter(t => t !== userEmail);
  }
};

// Selects a role from dropdown.
const selectRole = (role) => {
  studioCollaboratorRole.value = role;
};

// watchers
watchEffect(() => {
  if (modalContainer.value) {
    menu.clickOutsideMask = modalContainer.value;
  }
});

// lifecycle
onMounted(() => {
  trayStates.tagSearchQuery = '';
});
</script>

<style scoped>
@import "@/assets/desktop.css";

.horizontal-flex {
  padding: 0 .4rem;
}

.notification-area {
  width: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  gap: .5rem;
}

.invite-results {
  display: flex;
  flex-direction: column;
  gap: .5rem;
  padding: .5rem .4rem;
}

.invite-results-title {
  font-size: var(--font-size-compact);
  font-weight: 600;
  color: var(--text);
}

.invite-result-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .75rem;
  padding: .6rem .75rem;
  background-color: var(--surface-2);
  border-radius: var(--small-radius);
}

.invite-result-copy {
  display: flex;
  flex-direction: column;
  gap: .2rem;
  min-width: 0;
  flex: 1;
}

.invite-result-email {
  font-size: var(--font-size-compact);
  font-weight: 500;
  color: var(--text);
}

.invite-result-meta {
  font-size: 11px;
  color: var(--text-muted);
}

.invite-result-url {
  font-size: 11px;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.invite-result-code {
  display: inline-flex;
  align-items: center;
  gap: .4rem;
  width: fit-content;
  margin-top: .2rem;
  padding: .25rem .5rem;
  border-radius: var(--small-radius);
  background-color: var(--surface-3);
  font-family: monospace;
  font-size: 12px;
  font-weight: 600;
  color: var(--text);
  cursor: pointer;
}

.mini-copy-icon {
  width: 12px;
  height: 12px;
  opacity: .75;
}
</style>
