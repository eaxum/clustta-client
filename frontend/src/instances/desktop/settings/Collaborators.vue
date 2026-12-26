<template>
  <div class="settings-component-root">
    <div class="settings-component-container">
      <div class="asset-header">
        <div class="create-menu">
          <ActionButton v-if="canAddUser" :isDisabled="studioInactive || personalCollaboratorLimitReached" :icon="getAppIcon('person-plus')" :label="$t('settings.addCollaborator')" :showLabel="true"
            @click="addCollaborator" v-tooltip="addCollaboratorTooltip" />
          <ActionButton :icon="getAppIcon('refresh')" :label="$t('common.refresh')" v-tooltip="$t('common.refresh')"
            :buttonFunction="refresh" />
        </div>
        <div v-if="projectCollaborators.length || searchQuery" class="search-bar">
          <SearchBar v-model="searchQuery" :placeholder="$t('panes.searchByNameOrEmail')" @clear="clearSearch" />
        </div>
      </div>

      <div v-if="filteredProjectCollaborators.length" class="collaborators-list-wrapper">
        <div class="collaborators-list">
          <CollaboratorItem 
            v-for="(collaborator, index) in filteredProjectCollaborators" 
            :key="collaborator.id"
            :collaborator="collaborator"
            :index="index"
            :roles="availableRoles"
            :onRoleChange="changeCollaboratorRole"
            :onDelete="deleteCollaborator"
            :canEdit="collaborator.can_edit"
            :canDelete="collaborator.can_delete"
          />
        </div>
      </div>
      <PageState v-else :message="message()" :illustration="illustration()" />

    </div>
  </div>
</template>

<script setup>

// imports
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { CollaboratorService, ProjectService } from "@/services";
import utils from '@/services/utils';

// store imports
import { useAssetStore } from '@/stores/assets';
import { useEntitlementStore } from '@/stores/entitlements';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useTrayStates } from '@/stores/TrayStates';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import CollaboratorItem from '@/instances/desktop/components/CollaboratorItem.vue';
import SearchBar from '@/instances/desktop/components/SearchBar.vue';
import PageState from '@/instances/common/components/PageState.vue';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useUserStore } from '@/stores/users';


// stores
const assetStore = useAssetStore();
const entitlementStore = useEntitlementStore();
const iconStore = useIconStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const trayStates = useTrayStates();
const userStore = useUserStore();

const { t } = useI18n();

const studioInactive = computed(() => !entitlementStore.isStudioActive);
const personalCollaboratorLimit = computed(() => entitlementStore.activeLimits.max_collaborators);
const personalCollaboratorCount = computed(() => {
  return userStore.getProjectCollaborators.filter(user => user.id !== userStore.user?.id).length;
});
const personalCollaboratorLimitReached = computed(() => {
  const limit = personalCollaboratorLimit.value;
  return projectStore.isPersonalRemote && limit !== -1 && personalCollaboratorCount.value >= limit;
});
const addCollaboratorTooltip = computed(() => {
  if (studioInactive.value) return t('notifications.studioInactive');
  if (personalCollaboratorLimitReached.value) {
    return t('settings.collaboratorsOf', {
      used: personalCollaboratorCount.value,
      limit: personalCollaboratorLimit.value,
    });
  }
  return t('settings.addCollaborator');
});

const addCollaborator = () => {
  if (studioInactive.value) {
    notificationStore.addNotification(t('notifications.studioInactive'), "", "error");
    return;
  }
  if (personalCollaboratorLimitReached.value) return;
  modals.setModalVisibility('manageCollaboratorModal', true);
};

// Returns the app icon for the given icon name.
const getAppIcon = (iconName) => {
  return iconStore.getAppIcon(iconName);
};

// Refreshes the project collaborators list.
const refresh = async () => {
  await userStore.reloadUsers();
};

// refs
const searchQuery = ref('');

// Whether the active project is a studio project (cloud or private).
const isStudioProject = computed(() => {
  return projectStore.selectedStudio && projectStore.selectedStudio.name !== 'Personal';
});

const isSharedPersonalStudio = computed(() => projectStore.selectedStudio?.hosting_mode === 'shared_personal');

const isLastAdmin = computed(() => {
  const projectUsers = userStore.getProjectCollaborators;
  const projectRoles = projectUsers.map((user) => (user.role?.name || '').toLowerCase());
  return projectRoles.filter(roleName => roleName === 'admin').length < 2;
});

const activeUserId = computed(() => {
  return userStore.user?.id;
});

const canAddUser = computed(() => !isSharedPersonalStudio.value && userStore.canDo('add_user'));
const canRemoveUser = computed(() => !isSharedPersonalStudio.value && userStore.canDo('remove_user'));
const canChangeRole = computed(() => !isSharedPersonalStudio.value && !projectStore.isPersonalRemote && userStore.canDo('change_role'));

const availableRoles = computed(() => {
  if (projectStore.isPersonalRemote) return ['artist'];
  return userStore.getRolesNames;
});

const projectCollaborators = computed(() => {

  let projectUsers = userStore.getProjectCollaborators;
  let assignedUserIds = [];
  let assets = assetStore.assets;

  for (const asset of assets) {
    let assetAssigneeId = asset.assignee_id;
    if (!assignedUserIds.includes(assetAssigneeId)) {
      assignedUserIds.push(assetAssigneeId)
    }
  }

  const users = projectUsers.map(user => {
    const userRoleName = user.role?.name || "";
    const matchedRole = userStore.getRolesNames.find(
      role => role.toLowerCase() === userRoleName.toLowerCase()
    ) || userRoleName;

    return {
      ...user,
      name: `${user.first_name} ${user.last_name}` || user,
      profile: user.photo || "",
      role_name: matchedRole,
      id: user.id,
      avatarColor: userStore.userProfileColor(user.id),
      can_edit: user.id !== activeUserId.value && canChangeRole.value,
      can_delete: !assignedUserIds.includes(user.id) && user.id !== activeUserId.value && ((user.role?.name || '').toLowerCase() !== 'admin' || !isLastAdmin.value) && canRemoveUser.value,
    };
  });
  return utils.sortAlphabetically(users);
});

const filteredProjectCollaborators = computed(() => {
  return filterCollaborators(projectCollaborators.value, searchQuery.value);
});

const changeCollaboratorRole = async (userId, newRole) => {
  await ProjectService.ChangeRole(projectStore.activeProject.uri, userId, newRole)
    .then(async () => {
      notificationStore.addNotification(t('notifications.userUpdated'), "", "success");
      await trayStates.refreshData();
      void projectStore.refreshUnsyncedState();
    })
    .catch((error) => {
      notificationStore.errorNotification(t('notifications.errorUpdatingUser'), error);
    });
};


const deleteCollaborator = async (userId) => {
  let allCollaborators = userStore.getProjectCollaborators;
  let collaborator = allCollaborators.find(item => item.id === userId);

  try {
    if (isStudioProject.value || projectStore.isCloudHosted) {
      const remoteUrl = projectStore.getActiveProjectUrl;
      await CollaboratorService.RemoveCollaborator(remoteUrl, collaborator.id);
      await ProjectService.RemoveUserSynced(projectStore.activeProject.uri, collaborator.id);
    } else {
      await ProjectService.RemoveUser(projectStore.activeProject.uri, collaborator.id);
    }
    await userStore.reloadUsers();
    void projectStore.refreshUnsyncedState();
    notificationStore.addNotification(t('notifications.userRemoved'), "", "success");
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorRemovingUser'), error);
  }
};

const clearSearch = () => {
  searchQuery.value = '';
};

const filterCollaborators = (collaborators, query) => {
  const normalizedQuery = query.trim().toLowerCase();
  if (!normalizedQuery) return collaborators;

  return collaborators.filter((collaborator) => {
    const values = [
      collaborator.name,
      `${collaborator.first_name || ''} ${collaborator.last_name || ''}`,
      collaborator.email,
      collaborator.role_name,
      collaborator.role?.name,
    ];

    return values.some((value) => String(value || '').toLowerCase().includes(normalizedQuery));
  });
};

const illustration = () => {
  return searchQuery.value ? '/page-states/user.png' : '/page-states/users.png';
};

const message = () => {
  if (searchQuery.value) {
    return t('notifications.noCollaboratorsMatch');
  }
  return t('notifications.noCollaboratorsOnProject');
};

</script>

<style scoped>
.input-short {
  flex: 1;
  width: 100%;
}

.asset-header {
  position: relative;
  display: flex;
  width: 100%;
  align-items: center;
  height: max-content;
  gap: 1rem;
  justify-content: space-between;
  padding: .2rem;
  box-sizing: border-box;
  min-width: max-content;
}

.create-menu {
  position: relative;
  display: flex;
  align-items: center;
  gap: .4rem;
  width: max-content;
  height: max-content;
  padding: .2rem;
}

.search-bar {
  position: relative;
  display: flex;
  align-items: center;
  flex: 1;
  max-width: 40%;
  min-width: 240px;
  height: max-content;
  padding: .2rem;
}

.collaborators-list-wrapper {
  width: 100%;
  min-height: 0;
  flex: 1;
  overflow-y: auto;
}

.collaborators-list-wrapper::-webkit-scrollbar {
  width: 4px;
}

.collaborators-list-wrapper::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.collaborators-list-wrapper::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
}

.collaborators-list {
  display: flex;
  flex-direction: column;
  gap: .5rem;
  width: 100%;
  box-sizing: border-box;
}

.settings-component-root {
  width: 100%;
  height: 100%;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 5px;
  box-sizing: border-box;
  align-items: center;
  justify-content: center;
}

.settings-component-container {
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  height: 100%;
  overflow: hidden;
  box-sizing: border-box;
  width: 96%;
  gap: .5rem;
  align-items: center;
  color: white;
  justify-content: space-between;
  border-radius: var(--large-radius);
  padding: 1rem;
  background-color: crimson;
  background-color: var(--surface-1);
  border-radius: var(--very-large-radius);
}
</style>


