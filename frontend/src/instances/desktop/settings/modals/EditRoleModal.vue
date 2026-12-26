<template>

  <div class="modal-container" v-esc="escape" @keydown.enter="handleEnterKey">
    <HeaderArea :title="title" :icon="'scale'" :showSearch="showSearch" />

    <div class="general-container">

      <div class="input-section">
        <input v-model="roleParameters.name" class="input-short" type="text" :placeholder="$t('placeholders.roleName')" v-focus />
      </div>

      <div ref="collectionMenu" class="role-config" v-stop-propagation>

        <div v-for="(permissions, groupName) in groupedPermissions" :key="groupName" class="role-config-group">

          <div class="role-config-group-meta">
            <div class="role-config-group-name">
              {{ formatLabel(groupName) }}
            </div>
            <span class="active-count">
              {{ $t('modals.permissionCount', { count: activePermissionsCount[groupName] }) }}
            </span>
          </div>
          <div class="menu-divider"></div>

          <span v-for="permission in permissions" :key="permission" class="role-item" @click="toggleField(permission)">
            <!-- <img class="small-icons" :src="getStatusIcon(status)"> -->
            <div class="horizontal-flex">
              <div> {{ formatLabel(permission) }}</div>
              <ToggleSwitch :switchValueProp="roleParameters[permission]" />
            </div>
          </span>

        </div>

      </div>

      <div class="pop-up-actions">
        <GeneralButton :label="$t('common.close')" :fullWidth="true" :buttonFunction="closeModal" :isActive="!isAwaitingResponse" :colored="false" />
        <GeneralButton :label="$t('common.update')" :fullWidth="true" @click="updateRole" :isActive="isValueChanged"
          :loading="isAwaitingResponse" />
      </div>

    </div>
  </div>
</template>


<script setup>
// imports
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { DURABLE_TRASH, PROJECT_ROLE_SCOPE } from '@/lib/apiCapabilities';
import { formatLabel, permissionGroups } from '@/lib/permissions';

// components
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';

// services
import { UserService } from '@/services';

// stores
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useUserStore } from '@/stores/users';

const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const userStore = useUserStore();

const { t } = useI18n();

// refs
const collectionMenu = ref(null);
const isAwaitingResponse = ref(false);

// constants
const initialSettings = ref({ ...userStore.selectedRole });

const roleParameters = ref({ ...userStore.selectedRole });
const showSearch = false;
const title = t('modals.editRole');

const isSupportedPermission = (permission) => {
  if (permission === 'project_wide_scope') {
    return projectStore.supportsCapability(PROJECT_ROLE_SCOPE);
  }
  if (permission === 'purge_trash') {
    return projectStore.supportsCapability(DURABLE_TRASH);
  }
  return true;
};

// computed
// Computes active permissions count per group.
const activePermissionsCount = computed(() => {
  const counts = {};
  Object.entries(permissionGroups).forEach(([groupName, permissions]) => {
    counts[groupName] = permissions.filter(isSupportedPermission).reduce((count, permission) => {
      return roleParameters.value[permission] === true ? count + 1 : count;
    }, 0);
  });
  return counts;
});

// Groups permissions by category.
const groupedPermissions = computed(() => {
  const groups = {};
  Object.entries(permissionGroups).forEach(([groupName, permissions]) => {
    const supportedPermissions = permissions.filter(permission =>
      typeof roleParameters.value[permission] === 'boolean'
      && permission !== 'synced'
      && isSupportedPermission(permission)
    );
    if (supportedPermissions.length > 0) {
      groups[groupName] = supportedPermissions;
    }
  });
  return groups;
});

// Checks if any changes have been made.
const isValueChanged = computed(() => {
  return Object.keys(roleParameters.value).some(key => {
    return roleParameters.value[key] !== initialSettings.value[key];
  });
});

// methods
// Closes the modal.
const closeModal = () => {
  modals.setModalVisibility("editRoleModal", false);
};

// Closes the modal on escape key.
const escape = () => {
  modals.setModalVisibility('editRoleModal', false);
};

// Handles enter key press to trigger update role.
const handleEnterKey = (event) => {
  if (event.key === 'Enter') {
    updateRole();
  }
};

// Toggles a permission field.
const toggleField = (key) => {
  roleParameters.value[key] = !roleParameters.value[key];
};

// Updates the role with current parameters.
const updateRole = async () => {
  let parameters = roleParameters.value;
  await UserService.UpdateRole(projectStore.activeProject.uri, parameters.id, parameters.name, parameters)
    .then((response) => {
      notificationStore.addNotification(t('notifications.roleUpdated'), "", "success");
      const index = userStore.roles.findIndex(role => role.id === parameters.id);
      userStore.roles[index] = response;
      void projectStore.refreshUnsyncedState();
      closeModal();
    })
    .catch((error) => {
      console.log(error);
      notificationStore.errorNotification(t('notifications.errorUpdatingRole'), error);
    });
};
</script>

<style scoped>



.general-container{
  min-width: 500px;
}

.horizontal-flex {
  font-weight: 400;
}

.input-short {
  flex: 1;
  width: 100%;
}

.role-config {
  display: flex;
  flex-direction: column;
  color: var(--text);
  align-items: center;
  gap: .3rem;
  padding: .6rem;
  box-sizing: border-box;
  width: 100%;
  height: max-content;
  max-height: 50vh;
  border-radius: var(--normal-radius);
  overflow: hidden;
  overflow-y: scroll;
}

.role-config::-webkit-scrollbar {
  width: 4px;
}

.role-config::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: var(--surface-4);
}

.role-config::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
}

.role-config-group {
  display: flex;
  flex-direction: column;
  color: var(--text);
  align-items: center;
  gap: .3rem;
  padding: .6rem;
  box-sizing: border-box;
  width: 100%;
  height: min-content;
  border-radius: var(--normal-radius);
  background-color: var(--surface-2);
}

.role-config-group-meta {
  display: flex;
  color: var(--text);
  align-items: center;
  gap: .5rem;
  padding: .6rem;
  box-sizing: border-box;
  width: 100%;
  height: min-content;
  justify-content: space-between;
}

.role-config-group-name {
  font-size: large;
  font-weight: 300;
  display: flex;
  color: var(--text);
  align-items: flex-start;
  gap: .3rem;
  box-sizing: border-box;
  width: max-content;
  height: min-content;
}

.role-item {
  overflow: hidden;
  background-color: transparent;
  text-align: center;
  font-size: 14px;
  line-height: 14px;
  color: var(--text);
  position: relative;
  border-radius: var(--small-radius);
  box-sizing: border-box;
  cursor: pointer;
  display: flex;
  gap: 10px;
  align-items: center;
  padding: .3rem;
  min-width: max-content;
  min-height: max-content;
  width: 100%;
  transition: all 0.3s ease;
}

.role-item:hover {
  background-color: rgba(255, 255, 255, 0.05);
}

[data-theme="dark"] .horizontal-flex {
  font-weight: 200;
}
</style>

