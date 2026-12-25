<template>
  <div class="settings-component-root">
    <div class="settings-component-container">

        <div class="asset-header">
			<div class="create-menu">
				<ActionButton :isDisabled="studioInactive || studioCollaboratorLimitReached" :icon="getAppIcon('person-plus')" :label="$t('settings.addCollaborator')" :showLabel="true"
					@click="addCollaborator" v-tooltip="addCollaboratorTooltip" />
				<ActionButton :icon="getAppIcon('refresh')" :label="$t('common.refresh')" v-tooltip="$t('common.refresh')"
					:buttonFunction="refresh" />
			</div>
			<div v-if="studioCollaborators.length || searchQuery" class="search-bar">
				<SearchBar v-model="searchQuery" :placeholder="$t('panes.searchByNameOrEmail')" @clear="clearSearch" />
			</div>
		</div>


      <AssetListSkeleton v-if="isLoading" />

        <div v-else-if="filteredStudioCollaborators.length" class="project-list-container" ref="openProjectsContainer">
            <div class="project-list" >
                <CollaboratorItem v-for="collaborator, index in filteredStudioCollaborators" :key="collaborator.id"
                    :collaborator="collaborator"
                    :index="index"
                    :roles="studioRoles"
                    :canEdit="canEditCollaborator(collaborator)"
                    :canDelete="canDeleteCollaborator(collaborator)"
                    :onResetPassword="isPrivateStudio ? resetCollaboratorPassword : null"
                    :style="{ animationDelay: index < 12 ? `${(index - 1) * 0.03}s` : '0s' }" />
            </div>

            <div v-if="isPrivateStudio && pendingInvitationItems.length" class="invitations-section">
              <SettingsCard
                :title="$t('settings.pendingInvitations')"
                :description="$t('settings.pendingInvitationsDescription')"
                :items="pendingInvitationItems"
              >
                <template #action="{ item }">
                  <ActionButton
                    :icon="getAppIcon('refresh')"
                    :label="$t('settings.resendInvite')"
                    :showLabel="false"
                    v-tooltip="$t('settings.resendInvite')"
                    :buttonFunction="() => resendInvitation(item.id)"
                  />
                  <ActionButton
                    :icon="getAppIcon('trash')"
                    :label="$t('settings.revokeInvite')"
                    :showLabel="false"
                    v-tooltip="$t('settings.revokeInvite')"
                    useDanger
                    useOutline
                    :buttonFunction="() => revokeInvitation(item.id)"
                  />
                </template>
              </SettingsCard>
            </div>
        </div>
        <PageState v-else :message="message()" :illustration="illustration()" />


    </div>
  </div>
</template>

<script setup>

// imports
import { ref, computed, onMounted, watch } from 'vue';
import { useStudioStore } from '@/stores/studio';
import { useEntitlementStore } from '@/stores/entitlements';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useUserStore } from '@/stores/users';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useI18n } from 'vue-i18n';
import { ClipboardService, StudioService } from '@/services';

// store imports
import { useProjectStore } from '@/stores/projects';

// components
import CollaboratorItem from '@/instances/desktop/components/CollaboratorItem.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue'
import AssetListSkeleton from '@/instances/desktop/components/AssetListSkeleton.vue'
import SearchBar from '@/instances/desktop/components/SearchBar.vue';
import PageState from '@/instances/common/components/PageState.vue';
import SettingsCard from '@/instances/desktop/settings/components/SettingsCard.vue';


// states
const studioStore = useStudioStore();
const projectStore = useProjectStore();
const entitlementStore = useEntitlementStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const userStore = useUserStore();
const modals = useDesktopModalStore();
const isLoading = ref(true);

const { t } = useI18n();

const searchQuery = ref('');
const pendingInvitations = ref([]);
const isPrivateStudio = computed(() => {
  const studio = projectStore.selectedStudio;
  return !!studio && studio.name !== 'Personal' && !projectStore.isCloudHosted;
});
const pendingInvitationItems = computed(() => {
  return pendingInvitations.value.map((invite) => ({
    id: invite.id,
    icon: getAppIcon('mail'),
    label: invite.email,
    description: invite.expired ? `${invite.role_name} - ${t('settings.inviteExpired')}` : invite.role_name,
  }));
});

const studioInactive = computed(() => !entitlementStore.isStudioActive);
const studioCollaboratorLimit = computed(() => {
  const studio = projectStore.selectedStudio;
  if (!studio?.id || (studio.hosting_mode && studio.hosting_mode !== 'cloud')) return -1;
  return entitlementStore.studioEntitlements[studio.id]?.limits?.max_collaborators ?? -1;
});
const studioCollaboratorLimitReached = computed(() => {
  const limit = studioCollaboratorLimit.value;
  return limit !== -1 && studioStore.studioUsers.length >= limit;
});
const addCollaboratorTooltip = computed(() => {
  if (studioInactive.value) return t('notifications.studioInactive');
  if (studioCollaboratorLimitReached.value) {
    return t('settings.collaboratorsOf', {
      used: studioStore.studioUsers.length,
      limit: studioCollaboratorLimit.value,
    });
  }
  return t('settings.addCollaborator');
});

// Studio roles
const studioRoles = computed(() => ['Admin', 'User', 'Guest']);

// Check if current user can edit/delete collaborators
const canEditCollaborator = (collaborator) => {
  // Can't edit your own role
  if (collaborator.id === userStore.user?.id) return false;
  return true;
};

const canDeleteCollaborator = (collaborator) => {
  // Can't delete yourself
  if (collaborator.id === userStore.user?.id) return false;
  return true;
};

const addCollaborator = () => {
  if (studioInactive.value) {
    notificationStore.addNotification(t('notifications.studioInactive'), "", "error");
    return;
  }
  if (studioCollaboratorLimitReached.value) return;
  modals.setModalVisibility('addCollaboratorModal', true);
};

const loadPendingInvitations = async () => {
  if (!isPrivateStudio.value) {
    pendingInvitations.value = [];
    return;
  }
  try {
    const studioURL = await projectStore.resolveStudioUrl();
    const list = await StudioService.ListStudioInvitations(studioURL);
    pendingInvitations.value = Array.isArray(list) ? list : [];
  } catch (error) {
    console.warn('Failed to load pending invitations:', error);
  }
};

const resendInvitation = async (inviteId) => {
  try {
    const studioURL = await projectStore.resolveStudioUrl();
    const res = await StudioService.ResendStudioInvitation(studioURL, inviteId);
    const link = res?.invite_url || res?.token || '';
    if (link) {
      await ClipboardService.WriteText(link);
    }
    notificationStore.addNotification(t('settings.inviteResent'), '', 'success');
    await loadPendingInvitations();
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorAddingUsers'), error?.message || error);
  }
};

const revokeInvitation = async (inviteId) => {
  try {
    const studioURL = await projectStore.resolveStudioUrl();
    await StudioService.RevokeStudioInvitation(studioURL, inviteId);
    pendingInvitations.value = pendingInvitations.value.filter((item) => item.id !== inviteId);
    notificationStore.addNotification(t('settings.inviteRevoked'), '', 'success');
  } catch (error) {
    notificationStore.errorNotification(t('notifications.errorAddingUsers'), error?.message || error);
  }
};

const resetCollaboratorPassword = async (collaborator) => {
  try {
    const studioURL = await projectStore.resolveStudioUrl();
    const res = await StudioService.AdminResetUserPassword(studioURL, collaborator.id);
    const link = res?.reset_url || res?.token || '';
    if (link) {
      await ClipboardService.WriteText(link);
    }
    const msg = res?.email_sent ? t('notifications.resetLinkEmailedAndCopied') : t('notifications.resetLinkCopied');
    notificationStore.addNotification(msg, '', 'success');
  } catch (error) {
    notificationStore.errorNotification(t('components.collaboratorItem.errorResettingPassword'), error?.message || error);
  }
};

const refresh = async () => {
  isLoading.value = true;
  try {
    await studioStore.getStudioUsers();
    await loadPendingInvitations();
  } finally {
    isLoading.value = false;
  }
};

const getAppIcon = (iconName) => {
	const icon = iconStore.getAppIcon(iconName);
	return icon
};

// computed props
const studioCollaborators = computed(() => {
  return studioStore.studioUsers.map(user => ({
    ...user,
    name: `${user.first_name || ''} ${user.last_name || ''}`.trim(),
  }));
});

const filteredStudioCollaborators = computed(() => {
  return filterCollaborators(studioCollaborators.value, searchQuery.value);
});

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

onMounted(async () => {
  const studio = projectStore.selectedStudio;
  try {
    await studioStore.getStudioUsers();
    await loadPendingInvitations();
    if (studio?.id && (!studio.hosting_mode || studio.hosting_mode === 'cloud')) {
      await entitlementStore.getStudioEntitlements(studio.id);
    }
  } finally {
    isLoading.value = false;
  }
});

watch(
  () => modals.modalStates.addCollaboratorModal,
  (isVisible) => {
    if (!isVisible) {
      loadPendingInvitations();
    }
  },
);

</script>

<style scoped>
.input-short {
  flex: 1;
  width: 100%;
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
  color: var(--text);
  /* justify-content: space-between; */
  padding: 1rem;
  background-color: var(--surface-1);
}

.project-list {
	box-sizing: border-box;
	height: max-content;
	display: grid;
	grid-template-columns: repeat(auto-fill, minmax(800px, 1fr));
	gap: 10px;
	width: 100%;
}

.project-list-root {
	/* z-index: 5; */
	position: relative;
	padding: .5rem;
	overflow: hidden;
	/* overflow-y: scroll; */
	height: 100%;
	background-color: tomato;
	border-radius: var(--large-radius);
	background-color: var(--surface-1);
	width: 100%;
	box-sizing: border-box;
	min-width: 300px;
}

.project-list-root::-webkit-scrollbar {
	width: 8px;
}

.project-list-root::-webkit-scrollbar-thumb {
	border-radius: var(--small-radius);
	background-color: var(--surface-2);
}

.project-list-root::-webkit-scrollbar-track {
	border-radius: var(--small-radius);
}

.project-list-root {
	z-index: 1;
	position: relative;
	display: flex;
	flex-direction: column;
	/* background-color: firebrick; */
	color: white;
	width: 100%;
	/* min-width: max-content; */
	/* max-width: 300px; */
	height: 100%;
	box-sizing: border-box;
	overflow: hidden;
	padding: .4rem;
	gap: .4rem;
	/* flex: 1 1 50%; */
}

.project-list-container {
	z-index: 1;
	position: relative;
	display: flex;
	flex-direction: column;
	/* background-color: firebrick; */
	color: white;
	width: 100%;
	/* height: 100%; */
	box-sizing: border-box;
	overflow: hidden;
	padding: .4rem;
	gap: .4rem;
	overflow: hidden;
	overflow-y: scroll;
}

.project-list-container::-webkit-scrollbar {
	width: 8px;
}

.project-list-container::-webkit-scrollbar-thumb {
	border-radius: var(--small-radius);
	background-color: var(--surface-2);
}

.project-list-container::-webkit-scrollbar-track {
	border-radius: var(--small-radius);
}

.asset-header {
	position: relative;
	display: flex;
	width: 100%;
	align-items: center;
	height: max-content;
	gap: 1rem;
	justify-content: space-between;
	/* background-color: khaki; */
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
	/* background-color: black; */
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
	/* background-color: black; */
}

.view-options {
	display: flex;
	gap: .4rem;
	align-items: center;
	padding: .2rem;
	width: max-content;
	height: max-content;
	/* background-color: darkorange; */
}

.invitations-section {
	margin-top: 1.25rem;
	width: 100%;
}

</style>

