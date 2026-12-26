<template>

  <div class="modal-container" ref="modalContainer" v-stop-propagation v-esc="closeModal">
    <HeaderArea :title="title" :icon="'person-plus'" :showSearch="showSearch" />

    <div class="general-container">

      <div class="horizontal-flex">
        <CollaboratorSuggestions :allowMultipleEntries="true" :placeholder="placeholder" :selectedItems="selectedUsers" :allItems="studioUsers"
          @tagAdded="addUser" @tagRemoved="removeUser" />
      </div>

      <div v-if="!isPersonalRemote" class="horizontal-flex">
        <DropDownBox :items="userStore.getRolesNames" :onSelect="selectRole"
          :selectedItem="collaboratorRole" :placeHolder="$t('common.none')" :fullWidth="true" />
      </div>

      <!-- Notification section for non-studio users -->
      <div class="notification-area">
      <div v-if="personalCollaboratorLimitReached" class="horizontal-flex">
        <NotificationBox
          type="warning"
          :icon="getAppIcon('alert')"
          :iconAlt="$t('common.alert')"
          :title="$t('settings.collaborators')"
          :message="collaboratorUsageLabel"
        />
      </div>
      <div v-if="!isCloudHosted && nonStudioUsers.length > 0" class="horizontal-flex">
        <NotificationBox 
          type="warning"
          :icon="getAppIcon('alert')"
          :iconAlt="$t('common.alert')"
          :title="$t('modals.studioAdditionRequired')"
          :message="$t('modals.studioAdditionMessage', nonStudioUsers.length)"
        />
      </div>

      <!-- Notification section for new users -->
      <div v-if="newUsers.length > 0" class="horizontal-flex">
        <NotificationBox 
          type="invitation"
          :icon="getAppIcon('mail')"
          :iconAlt="$t('common.invitation')"
          :title="$t('modals.invitationRequired')"
          :message="$t('modals.invitationMessage', newUsers.length)"
        />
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
import CollaboratorSuggestions from '@/instances/common/components/CollaboratorSuggestions.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import NotificationBox from '@/instances/common/components/NotificationBox.vue';

// services
import { AuthService, CollaboratorService, ProjectService, StudioService } from "@/services";

// stores
const iconStore = useIconStore();
const menu = useMenu();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const entitlementStore = useEntitlementStore();
const studioStore = useStudioStore();
const trayStates = useTrayStates();
const userStore = useUserStore();

const { t } = useI18n();

import { useDesktopModalStore } from '@/stores/desktopModals';
import { useEntitlementStore } from '@/stores/entitlements';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useStudioStore } from '@/stores/studio';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';

// emits
const emit = defineEmits(['addedCollaborator']);

// constants
const PERSONAL_COLLABORATOR_ROLE = 'artist';
const placeholder = t('placeholders.nameOrEmailSeparated');
const showSearch = false;
const title = t('modals.manageCollaborators');

// refs
const allProjectCollaborators = ref([]);
const collaboratorRole = ref(
  projectStore.isPersonalRemote
    ? PERSONAL_COLLABORATOR_ROLE
    : userStore.getRolesNames[userStore.getRolesNames.length - 1]
);
const isAwaitingResponse = ref(false);
const modalContainer = ref(null);
const selectedUserEmails = ref([]);
const unregisteredUserEmails = ref([]);

// computed
// Whether the active project is a cloud-hosted remote project.
const isCloudHosted = computed(() => projectStore.isCloudHosted);
const isPersonalRemote = computed(() => projectStore.isPersonalRemote);

// Whether the active project is a studio project (cloud or private).
const isStudioProject = computed(() => {
  return projectStore.selectedStudio && projectStore.selectedStudio.name !== 'Personal';
});

const personalCollaboratorLimit = computed(() => {
  if (!isCloudHosted.value || isStudioProject.value) return -1;
  return entitlementStore.activeLimits.max_collaborators;
});

const personalCollaboratorCount = computed(() => {
  return userStore.getProjectCollaborators.filter(user => user.id !== userStore.user?.id).length;
});

const remainingPersonalCollaborators = computed(() => {
  if (personalCollaboratorLimit.value === -1) return -1;
  return Math.max(personalCollaboratorLimit.value - personalCollaboratorCount.value, 0);
});

const personalCollaboratorLimitReached = computed(() => {
  return remainingPersonalCollaborators.value === 0;
});

const collaboratorUsageLabel = computed(() => {
  return t('settings.collaboratorsOf', {
    used: personalCollaboratorCount.value,
    limit: personalCollaboratorLimit.value,
  });
});

const canAddCollaborators = computed(() => {
  if (!selectedUsers.value.length) return false;
  if (remainingPersonalCollaborators.value === -1) return true;
  return selectedUsers.value.length <= remainingPersonalCollaborators.value;
});

const newUsers = computed(() => {
  return selectedUsers.value.filter(user => user.userType === 'new');
});

const nonStudioUsers = computed(() => {
  return selectedUsers.value.filter(user => user.userType === 'user');
});

const selectedUsers = computed(() => {
  if (isCloudHosted.value && !isStudioProject.value) {
    const registeredUsers = selectedUserEmails.value.map(email => ({
      id: email,
      email: email,
      full_name: email,
      avatarColor: generateAvatarColor(email),
      userType: 'user'
    }));

    const unregisteredUsers = unregisteredUserEmails.value.map(email => ({
      id: email,
      email: email,
      full_name: email,
      avatarColor: generateAvatarColor(email),
      userType: 'new'
    }));

    return [...registeredUsers, ...unregisteredUsers];
  }

  const studioUsersList = studioStore.studioUsers
    .map(user => ({
      ...user,
      full_name: `${user.first_name} ${user.last_name}`,
      avatarColor: userStore.userProfileColor(user.id),
      userType: 'studio'
    }))
    .filter((user) => selectedUserEmails.value.includes(user.email));

  const registeredUsers = selectedUserEmails.value
    .filter(id => !studioStore.studioUsers.some(user => (user.email) === id))
    .map(email => ({
      id: email,
      email: email,
      full_name: email,
      avatarColor: generateAvatarColor(email),
      userType: 'user'
    }));

  const unregisteredUsers = unregisteredUserEmails.value
    .filter(id => !studioStore.studioUsers.some(user => (user.email) === id))
    .map(email => ({
      id: email,
      email: email,
      full_name: email,
      avatarColor: generateAvatarColor(email),
      userType: 'new'
    }));

  return [...studioUsersList, ...registeredUsers, ...unregisteredUsers];
});

const studioUsers = computed(() => {
  const projectUserEmails = userStore.getProjectCollaborators.map((user) => user.email);
  const availableUsers = studioStore.studioUsers
    .map(user => ({
      ...user,
      full_name: `${user.first_name} ${user.last_name}`,
      avatarColor: userStore.userProfileColor(user.id)
    }))
    .filter((user) => !selectedUserEmails.value.includes(user.email) && !projectUserEmails.includes(user.email));
  return availableUsers;
});

// methods

// Adds collaborators to the project, handling studio users, global users, and new invites.
const addCollaborators = async () => {
  if (!canAddCollaborators.value) {
    notificationStore.addNotification(collaboratorUsageLabel.value, "", "error");
    return;
  }
  isAwaitingResponse.value = true;

  try {
    if (isStudioProject.value) {
      await addStudioProjectCollaborators();
    } else if (isCloudHosted.value) {
      await addPersonalRemoteCollaborators();
    } else {
      await addLocalCollaborators();
    }
  } catch (error) {
    console.error('Error in addCollaborators:', error);
    notificationStore.errorNotification(t('notifications.errorAddingUsers'), error);
  } finally {
    if (isStudioProject.value) {
      await studioStore.getStudioUsers();
    }
    isAwaitingResponse.value = false;
    closeModal();
    await trayStates.refreshData();
  }
};

// Adds collaborators to a personal remote project via the Clustta server.
const addPersonalRemoteCollaborators = async () => {
  const remoteUrl = projectStore.activeProject.remote;
  const projectUri = projectStore.activeProject.uri;
  const registeredEmails = [];
  const resolvedUserIds = [];
  const newUsersList = [];

  for (const user of selectedUsers.value) {
    try {
      const userData = await CollaboratorService.FetchUserByEmail(user.email);
      if (userData?.id) {
        resolvedUserIds.push(userData.id);
        registeredEmails.push(user.email);
      } else {
        newUsersList.push(user);
      }
    } catch (error) {
      newUsersList.push(user);
    }
  }

  if (resolvedUserIds.length > 0) {
    await CollaboratorService.AddCollaborators(remoteUrl, resolvedUserIds, PERSONAL_COLLABORATOR_ROLE);

    for (const email of registeredEmails) {
      try {
        await ProjectService.AddUserSynced(projectUri, email, PERSONAL_COLLABORATOR_ROLE);
      } catch (error) {
        console.error('Error adding user to project:', error);
      }
    }

    notificationStore.addNotification(t('notifications.usersAddedSuccessfully', { count: resolvedUserIds.length }), "", "success");
  }

  // Send invitation emails to all added users
  const allInvitees = [...registeredEmails.map(email => ({ email })), ...newUsersList];
  for (const user of allInvitees) {
    try {
      await AuthService.SendInvitationEmail(user.email, 'Clustta', projectStore.activeProject.name || 'Project');
    } catch (error) {
      console.error('Error sending invitation:', error);
      notificationStore.errorNotification(t('notifications.errorSendingInvitation'), error);
    }
  }

  if (allInvitees.length > 0) {
    notificationStore.addNotification(t('notifications.invitationsSent', { count: allInvitees.length }), "", "info");
  }

  await userStore.reloadUsers();
};

// Adds collaborators to a studio project via the server collaborator endpoint.
// Works for both cloud and private studios - the server handles writing to the .clst file.
const addStudioProjectCollaborators = async () => {
  const remoteUrl = projectStore.getActiveProjectUrl;
  const studioUsersList = [];
  const globalUsers = [];
  const newUsersList = [];

  for (const user of selectedUsers.value) {
    if (user.userType === 'studio') {
      studioUsersList.push(user);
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

  // Resolve user IDs for studio users (already have IDs) and global users
  const resolvedUserIds = studioUsersList.map(user => user.id);

  for (const user of globalUsers) {
    try {
      // Add to studio first, then to project
      await StudioService.AddCollaborator(user.email, projectStore.selectedStudio.id, 'user');
      await studioStore.getStudioUsers();
      const studioUser = studioStore.studioUsers.find(u => u.email === user.email);
      if (studioUser) {
        resolvedUserIds.push(studioUser.id);
      }
    } catch (error) {
      console.error('Error adding global user to studio:', error);
      notificationStore.errorNotification(t('notifications.errorAddingGlobalUser'), error);
    }
  }

  // Add all resolved users to the project via server endpoint
  if (resolvedUserIds.length > 0) {
    await CollaboratorService.AddCollaboratorsWithRole(remoteUrl, resolvedUserIds, collaboratorRole.value).then((result)=>{
      console.log(result)
    });

    // Sync to local .clst for immediate availability
    const projectUri = projectStore.activeProject?.uri;
    if (projectUri) {
      for (const user of [...studioUsersList, ...globalUsers]) {
        try {
          await ProjectService.AddUserSynced(projectUri, user.email, collaboratorRole.value).then((result)=>{
            console.log(result)
          });
        } catch (e) {
          console.error('Error syncing user locally:', e);
        }
      }
    }

    notificationStore.addNotification(t('notifications.usersAddedSuccessfully', { count: resolvedUserIds.length }), "", "success");
  }

  // Send invitation emails only for cloud studios; private studios manage invites locally.
  const allInvitees = [...studioUsersList, ...globalUsers, ...newUsersList];
  if (projectStore.isCloudHosted) {
    for (const user of allInvitees) {
      try {
        await AuthService.SendInvitationEmail(
          user.email,
          projectStore.selectedStudio.name || 'Clustta Studio',
          projectStore.activeProject.name || 'Project'
        );
      } catch (error) {
        console.error('Error sending invitation:', error);
        notificationStore.errorNotification(t('notifications.errorSendingInvitation'), error);
      }
    }

    if (allInvitees.length > 0) {
      notificationStore.addNotification(t('notifications.invitationsSent', { count: allInvitees.length }), "", "info");
    }
  }

  await userStore.reloadUsers();
};

// Adds collaborators to a local project (no remote or non-studio project).
const addLocalCollaborators = async () => {
  const studioUsersList = [];
  const globalUsers = [];
  const newUsersList = [];

  for (const user of selectedUsers.value) {
    if (user.userType === 'studio') {
      studioUsersList.push(user);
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

  for (const user of studioUsersList) {
    try {
      await ProjectService.AddUser(projectStore.activeProject.uri, user.email, collaboratorRole.value);
      void projectStore.refreshUnsyncedState();
    } catch (error) {
      console.error('Error adding studio user:', error);
      notificationStore.errorNotification(t('notifications.errorAddingStudioUser'), error);
    }
  }

  for (const user of globalUsers) {
    try {
      await StudioService.AddCollaborator(user.email, projectStore.selectedStudio.id, 'user');
      await ProjectService.AddUser(projectStore.activeProject.uri, user.email, collaboratorRole.value);
      void projectStore.refreshUnsyncedState();
    } catch (error) {
      console.error('Error adding global user:', error);
      notificationStore.errorNotification(t('notifications.errorAddingGlobalUser'), error);
    }
  }

  // Send invitation emails to all added users (registered and new)
  const allInvitees = [...studioUsersList, ...globalUsers, ...newUsersList];
  for (const user of allInvitees) {
    try {
      await AuthService.SendInvitationEmail(
        user.email,
        projectStore.selectedStudio.name || 'Clustta Studio',
        projectStore.activeProject.name || 'Project'
      );
    } catch (error) {
      console.error('Error sending invitation:', error);
      notificationStore.errorNotification(t('notifications.errorSendingInvitation'), error);
    }
  }

  const successCount = studioUsersList.length + globalUsers.length;

  if (successCount > 0) {
    notificationStore.addNotification(t('notifications.usersAddedSuccessfully', { count: successCount }), "", "success");
  }
  
  if (allInvitees.length > 0) {
    notificationStore.addNotification(t('notifications.invitationsSent', { count: allInvitees.length }), "", "info");
  }
};

// Adds a user to the selection list for collaboration.
const addUser = async (user) => {
  const userEmail = user.email.toLowerCase();
  const projectUserEmails = userStore.getProjectCollaborators.map((user) => user.email);
  
  if (selectedUserEmails.value.includes(userEmail) || unregisteredUserEmails.value.includes(userEmail)) {
    return;
  }
  
  if (projectUserEmails.includes(userEmail)) {
    notificationStore.addNotification(t('notifications.userAlreadyInProject'), "", "success");
    return;
  }

  if (remainingPersonalCollaborators.value !== -1 && selectedUsers.value.length >= remainingPersonalCollaborators.value) {
    notificationStore.addNotification(collaboratorUsageLabel.value, "", "error");
    return;
  }

  if (isCloudHosted.value && !isStudioProject.value) {
    try {
      const emailExists = await AuthService.CheckEmailExists(userEmail);
      if (emailExists) {
        selectedUserEmails.value.push(userEmail);
      } else {
        unregisteredUserEmails.value.push(userEmail);
      }
    } catch (error) {
      unregisteredUserEmails.value.push(userEmail);
    }
    return;
  }

  if (!user.userType) {
    selectedUserEmails.value.push(userEmail);
  }
  
  if (!studioStore.canManageProject) return;

  if (user.userType !== 'new') {
    selectedUserEmails.value.push(userEmail);
  } else {
    unregisteredUserEmails.value.push(userEmail);
  }
};

// Closes the manage collaborator modal.
const closeModal = () => {
  modals.setModalVisibility('manageCollaboratorModal', false);
};

// Generates a consistent avatar color based on email hash.
const generateAvatarColor = (email) => {
  const colors = ['#FF6B6B', '#4ECDC4', '#45B7D1', '#96CEB4', '#FFEAA7', '#DDA0DD', '#98D8C8', '#F7DC6F'];
  let hash = 0;
  for (let i = 0; i < email.length; i++) {
    hash = email.charCodeAt(i) + ((hash << 5) - hash);
  }
  return colors[Math.abs(hash) % colors.length];
};

// Returns the app icon for the given icon name.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Removes a user from the selection list.
const removeUser = (user) => {
  const userEmail = user.email;
  if (user.userType !== 'new') {
    selectedUserEmails.value = selectedUserEmails.value.filter(t => t !== userEmail);
  } else {
    unregisteredUserEmails.value = unregisteredUserEmails.value.filter(t => t !== userEmail);
  }
};

// Selects a role for the collaborators being added.
const selectRole = (role) => {
  collaboratorRole.value = role;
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
  allProjectCollaborators.value = userStore.getProjectCollaborators.map(person => person.email);
});
</script>

<style scoped>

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
</style>
