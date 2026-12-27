<template>
	<div class="side-pane" :class="{ 'side-pane-expanded': isDashboardExpanded, 'side-pane-with-rail': showAccountRail }" ref="sidePane" :style="{ width: computedSidePaneWidth }">
		<nav v-if="showAccountRail" class="account-rail" :aria-label="$t('settings.navigation.account')">
			<button
				type="button"
				class="rail-item rail-home"
				:aria-label="$t('components.sidePane.dashboard')"
				v-tooltip="$t('components.sidePane.dashboard')"
				@click="goToDashboard"
			>
				<img class="extra-large-icons" :src="getAppIcon('bento')" alt="" />
			</button>

			<div class="rail-divider"></div>

			<div class="account-rail-items">
				<button
					v-for="account in cloudRailAccounts"
					:key="account.id"
					type="button"
					class="rail-item"
					:class="{ 'is-active': account.id === activeAccountId }"
					:disabled="stage.operationActive"
					:aria-label="accountTooltip(account)"
					v-tooltip="accountTooltip(account)"
					@click="selectRailAccount(account.id)"
				>
					<span class="rail-avatar" :style="{ backgroundColor: profileColor(account.id) }">
						<img v-if="account.photo" class="profile-img" :src="account.photo" alt="" />
						<img v-else class="profile-img" :src="generateAvatar(account.id)" alt="" />
					</span>
					<span v-if="unreadBadgeLabel(account.id)" class="rail-unread-badge" aria-hidden="true">{{ unreadBadgeLabel(account.id) }}</span>
				</button>

				<div v-if="cloudRailAccounts.length > 0 && studioRailGroups.length > 0" class="rail-divider"></div>

				<button
					v-for="group in studioRailGroups"
					:key="group.key"
					type="button"
					class="rail-item rail-item-studio"
					:class="{ 'is-active': group.isActive }"
					:disabled="stage.operationActive"
					:aria-label="studioGroupTooltip(group)"
					v-tooltip="studioGroupTooltip(group)"
					@click="selectRailAccount(group.primaryAccount.id)"
				>
					<span class="rail-avatar rail-avatar-studio">
						<img class="profile-img no-filter" :src="railStudioAvatar(group.primaryAccount)" alt="" />
					</span>
					<span v-if="formatUnreadBadge(group.unreadCount)" class="rail-unread-badge" aria-hidden="true">{{ formatUnreadBadge(group.unreadCount) }}</span>
				</button>

				<button
					type="button"
					class="rail-add-button"
					:aria-label="$t('components.sidePane.connectToStudio')"
					v-tooltip="$t('components.sidePane.connectToStudio')"
					@click="openConnectStudio"
				>
					<img class="small-icons" :src="getAppIcon('web-plus')" alt="" />
				</button>
			</div>
		</nav>

		<div class="side-pane-content">
			<div class="project-section">
				<div class="project-list-items" :class="{ 'project-list-items-expanded': isDashboardExpanded }">
				<header
					v-if="isDashboardExpanded"
					class="dashboard-sidebar-header"
					:class="{ 'is-clickable': !isPrivateStudioContext && Boolean(dashboardStore.previewStudio) }"
					@click="!isPrivateStudioContext && dashboardStore.previewStudio && goToDashboard()"
				>
					<div class="dashboard-header-main">
						<img v-if="!showAccountRail" class="small-icons dashboard-header-icon" :src="getAppIcon('bento')" alt="" />
						<div class="dashboard-header-title">{{ dashboardHeaderTitle }}</div>
					</div>
					<ActionButton
						v-if="isPrivateStudioContext && studioStore.isStudioAdmin && activePrivateStudio && activePrivateStudio.name !== 'Personal' && activePrivateStudio.hosting_mode !== 'shared_personal'"
						:icon="getAppIcon('cog')"
						:ariaLabel="$t('components.titleBar.studioSettings')"
						v-tooltip="$t('components.titleBar.studioSettings')"
						:buttonFunction="() => openStudioSettings(activePrivateStudio)"
					/>
				</header>
				<TabButton v-else-if="canAccessDashboard" :icon="getAppIcon('bento')" v-tooltip="$t('components.sidePane.dashboard')" @click="goToDashboard"
					:isActive="stage.activeStage === 'dashboard'" :showLabel="false" :fullWidth="false" :label="$t('components.sidePane.dashboard')"
						:buttonFunction="doNothing" />

				<TabButton v-if="canSeeProjects && !isDashboardExpanded" :icon="getAppIcon('four-squares')" v-tooltip="$t('components.sidePane.allProjects')" @click="goToProjects"
					:isActive="stage.activeStage === 'projects'" :showLabel="false" :fullWidth="false" :label="$t('components.sidePane.allProjects')"
						:buttonFunction="doNothing" />
				<TabButton v-if="canDiscoverTalent" :class="{ 'sidebar-nav-tab': isDashboardExpanded }" :icon="getAppIcon('person-search')" v-tooltip="$t('components.sidePane.discover')" @click="goToDiscover"
					:isActive="stage.activeStage === 'discover'" :showLabel="isDashboardExpanded" :fullWidth="isDashboardExpanded" :label="$t('components.sidePane.discover')"
						:buttonFunction="doNothing" />

					<!-- Private studio: show studio projects list -->
					<div v-if="isDashboardExpanded && isPrivateStudioContext" class="studios-sidebar-section">
						<div class="studios-section-header">
							<span>{{ $t('components.sidePane.projects') }}</span>
						</div>
						<div v-if="canCreateProject || studioProjects.length > 0 || (!showAccountRail && !accountStore.isOfflineMode)" class="studio-sidebar-actions">
							<ActionButton
								v-if="canCreateProject"
								:icon="getAppIcon('plus-circle')"
								:showLabel="true"
								:fullWidth="true"
								:label="$t('stages.newProject')"
								v-tooltip="$t('stages.newProject')"
								:buttonFunction="openCreateProject"
							/>
							<ActionButton
								v-if="!platformStore.isWeb && !showAccountRail && !accountStore.isOfflineMode"
								:icon="getAppIcon('web-plus')"
								:showLabel="true"
								:fullWidth="true"
								:label="$t('components.sidePane.connectToStudio')"
								v-tooltip="$t('components.sidePane.connectToStudio')"
								:buttonFunction="openConnectStudio"
							/>
							<ActionButton
								v-if="studioProjects.length > 0"
								:icon="getAppIcon('four-squares')"
								:showLabel="true"
								:fullWidth="true"
								:label="$t('components.sidePane.allProjects')"
								v-tooltip="$t('components.sidePane.allProjects')"
								:buttonFunction="goToProjects"
							/>
						</div>
						<div v-if="(canCreateProject || studioProjects.length > 0 || (!platformStore.isWeb && !showAccountRail && !accountStore.isOfflineMode)) && (studioProjects.length > 0 || !projectStore.projectsLoaded)" class="menu-divider studio-actions-divider"></div>
						<div v-if="studioProjects.length > 0" class="studios-sidebar-list app-scrollbar">
							<div
								v-for="project in studioProjects"
								:key="project.id || project.uri || project.name"
								class="studio-sidebar-row"
								@click="openPrivateProject(project)"
							>
								<DashboardProjectIcon class="sidebar-project-icon" :icon="project.icon" />
								<span class="studio-sidebar-name">{{ project.name }}</span>
							</div>
						</div>
						<div v-else-if="projectStore.projectsLoaded" class="sidebar-empty-hint">
							{{ $t('stages.noProjects') }}
						</div>
					</div>

					<!-- Clustta Cloud: show connected studios list -->
					<div v-else-if="isDashboardExpanded && (visibleStudios.length > 0 || canCreateStudio)" class="studios-sidebar-section">
						<div class="studios-section-header">
							<span>{{ $t('components.sidePane.studios') }}</span>
						</div>
						<div v-if="canCreateStudio || (!platformStore.isWeb && !showAccountRail && !accountStore.isOfflineMode)" class="studio-sidebar-actions">
							<ActionButton
								v-if="canCreateStudio"
								:icon="getAppIcon('plus-circle')"
								:showLabel="true"
								:fullWidth="true"
								:label="$t('components.sidePane.createStudio')"
								v-tooltip="$t('components.sidePane.createStudio')"
								:buttonFunction="openCreateStudio"
							/>
							<ActionButton
								v-if="!platformStore.isWeb && !showAccountRail && !accountStore.isOfflineMode"
								:icon="getAppIcon('web-plus')"
								:showLabel="true"
								:fullWidth="true"
								:label="$t('components.sidePane.connectToStudio')"
								v-tooltip="$t('components.sidePane.connectToStudio')"
								:buttonFunction="openConnectStudio"
							/>
						</div>
						<div v-if="visibleStudios.length > 0 && (canCreateStudio || (!platformStore.isWeb && !showAccountRail && !accountStore.isOfflineMode))" class="menu-divider studio-actions-divider"></div>
						<div v-if="visibleStudios.length > 0" class="studios-sidebar-list app-scrollbar">
							<div
								v-for="studio in visibleStudios"
								:key="studio.id || studio.name"
								class="studio-sidebar-row studio-sidebar-row-cloud"
								:class="{ 'is-selected': isPreviewStudio(studio) }"
							>
								<div class="studio-row-main" @click="previewStudioOnDashboard(studio)" @dblclick="openStudio(studio)">
									<span v-if="studio.hosting_mode === 'shared_personal'" class="studio-sidebar-avatar" :style="{ backgroundColor: profileColor(studio.owner_id) }" aria-hidden="true">
										<img class="profile-img" :src="generateAvatar(studio.owner_id || studio.id)" alt="" />
									</span>
									<span v-else class="studio-sidebar-icon" aria-hidden="true">{{ studio.name?.charAt(0).toUpperCase() }}</span>
									<span class="studio-sidebar-name" v-tooltip="studio.name">{{ studio.name }}</span>
								</div>
								<div class="studio-row-actions" v-stop-propagation>
									<ActionButton
										class="studio-row-action-hover"
										:icon="getAppIcon('short-arrow-right-up')"
										:ariaLabel="$t('components.sidePane.openStudio')"
										v-tooltip="$t('components.sidePane.openStudio')"
										:buttonFunction="() => openStudio(studio)"
									/>
									<ActionButton
										v-if="isAdminForStudio(studio)"
										:class="{ 'studio-row-action-hover': !isPreviewStudio(studio) }"
										:icon="getAppIcon('cog')"
										:ariaLabel="$t('components.titleBar.studioSettings')"
										v-tooltip="$t('components.titleBar.studioSettings')"
										:buttonFunction="() => openStudioSettings(studio)"
									/>
								</div>
							</div>
						</div>
					</div>

					<ProjectList v-if="canSeeProjects && !isDashboardStage" />
				</div>
			</div>
			<div class="pane-options" :class="{ 'pane-options-minimized': !isDashboardExpanded, 'pane-options-expanded': isDashboardExpanded }">
				<div class="menu-divider"></div>

				<DashboardAccountSwitcher v-if="isDashboardExpanded" :compactSwitcher="showAccountRail" />
				<div v-else v-stop-propagation @click="showUserAccountMenu" class="user-avatar" role="button" :aria-label="$t('settings.navigation.account')">
					<span v-tooltip="userFullName" class="single-action-button">
						<div class="profile-picture" :style="{ backgroundColor: profileColor(user?.id) }">
							<img v-if="userStore.user?.photo" class="profile-img" :src="userStore.user.photo">
							<img v-else-if="user?.id" class="profile-img" :src="generateAvatar(user.id)">
							<img v-else class="small-icons" :src="getAppIcon('person')" alt="">
						</div>
					</span>
				</div>

				<TabButton :class="{ 'sidebar-nav-tab': isDashboardExpanded }" :icon="getAppIcon('cog')" v-tooltip="$t('components.sidePane.settings')"
					@click="openSettings" :isActive="stage.activeStage === 'settings'"
					:showLabel="isDashboardExpanded" :fullWidth="isDashboardExpanded" :label="$t('components.sidePane.settings')" />
				<TabButton v-if="!userStore.getUserAuthentication" :class="{ 'sidebar-nav-tab': isDashboardExpanded }" :icon="getAppIcon('login')" v-tooltip="$t('components.sidePane.login')"
					:showLabel="isDashboardExpanded" :fullWidth="isDashboardExpanded" :label="$t('components.sidePane.login')" :buttonFunction="logUserIn" />
				<!-- <TabButton v-else :icon="getAppIcon('logout')" v-tooltip="'Logout'" :showLabel="sidePaneIsOpen"
					:fullWidth="sidePaneIsOpen" :buttonFunction="logUserOut" /> -->
			</div>
		</div>
	</div>
</template>

<script setup>
import { computed, reactive, ref, watch, onMounted, onBeforeUnmount } from 'vue';
import { generateAvatar, generateStudioAvatar } from '@/lib/avatar';

// services
import { AuthService, SettingsService, StudioService } from "@/services";
import { openDashboardProject } from '@/lib/dashboardProjectNavigation';
import { useAccountActions } from '@/composables/useAccountActions';
import { useStudioCreation } from '@/composables/useStudioCreation';

// stores
import { useProjectStore } from '@/stores/projects';
import { useDashboardStore } from '@/stores/dashboard';
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';
import { useIconStore } from '@/stores/icons';
import { useStageStore } from '@/stores/stages';
import { usePaneStore } from '@/stores/panes';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useNotificationStore } from '@/stores/notifications';
import { useMenu } from '@/stores/menu';
import { usePlatformStore } from '@/stores/platform';
import { useEntitlementStore } from '@/stores/entitlements';
import { useAccountStore } from '@/stores/accounts';
import { useStudioStore } from '@/stores/studio';
import { useStudioLogosStore } from '@/stores/studioLogos';

// imports
const stage = useStageStore();
const panes = usePaneStore();
const trayStates = useTrayStates();
const projectStore = useProjectStore();
const dashboardStore = useDashboardStore();
const userStore = useUserStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const iconStore = useIconStore();
const menu = useMenu();
const platformStore = usePlatformStore();
const entitlementStore = useEntitlementStore();
const accountStore = useAccountStore();
const studioStore = useStudioStore();
const studioLogosStore = useStudioLogosStore();
const { switchToAccount } = useAccountActions();

// props
const props = defineProps({
	isWideScreen: Boolean,
});

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import DashboardAccountSwitcher from '@/instances/desktop/components/DashboardAccountSwitcher.vue';
import DashboardProjectIcon from '@/instances/desktop/components/DashboardProjectIcon.vue';
import TabButton from '@/instances/desktop/components/TabButton.vue';
import ProjectList from '@/instances/desktop/components/ProjectList.vue'

// refs
const sidePane = ref(null);
const sidePaneIsOpen = ref(false);
const sidePaneIsPinned = ref(false);
const projectListClosed = ref(false);
const projectListPinned = ref(false);

const fullWidth = '240px';
const expandedWithRailWidth = '292px';
const collapsedWidth = '50px';

const sidePaneWidth = ref(collapsedWidth);
const studioAdminByKey = reactive({});

// computed properties
const user = computed(() => { return userStore.user });
const isDashboardStage = computed(() => stage.activeStage === 'dashboard');
const isDashboardExpanded = computed(() => isDashboardStage.value);
const isPrivateStudioContext = computed(() => accountStore.isStudioAuth);
const activeAccountId = computed(() => accountStore.currentAccount?.id || accountStore.activeAccount?.user?.id || userStore.user?.id || '');
const railAccounts = computed(() => accountStore.accounts.filter((account) => account.id !== 'offline-user'));
const cloudRailAccounts = computed(() => railAccounts.value.filter((account) => account.auth_mode !== 'studio'));
const studioRailAccounts = computed(() => railAccounts.value.filter((account) => account.auth_mode === 'studio'));
const studioAccountGroupKey = (account) => {
	if (account.studio_id) return account.studio_id;
	const host = (account.auth_host || '').trim().replace(/\/+$/, '').toLowerCase();
	return host || account.id;
};
const studioRailGroups = computed(() => {
	const groups = new Map();
	for (const account of studioRailAccounts.value) {
		const key = studioAccountGroupKey(account);
		if (!groups.has(key)) {
			groups.set(key, { key, accounts: [] });
		}
		groups.get(key).accounts.push(account);
	}
	return [...groups.values()].map((group) => {
		const activeMember = group.accounts.find((account) => account.id === activeAccountId.value);
		const unreadCount = group.accounts.reduce(
			(sum, account) => sum + dashboardStore.unreadCountForAccount(account.id),
			0,
		);
		return {
			key: group.key,
			accounts: group.accounts,
			primaryAccount: activeMember || group.accounts[0],
			isActive: Boolean(activeMember),
			unreadCount,
		};
	});
});
const showAccountRail = computed(() => (
	isDashboardExpanded.value
	&& platformStore.isDesktop
	&& (cloudRailAccounts.value.length + studioRailGroups.value.length) >= 2
));
const computedSidePaneWidth = computed(() => {
	if (!isDashboardExpanded.value) return sidePaneWidth.value;
	return showAccountRail.value ? expandedWithRailWidth : fullWidth;
});
const canAccessDashboard = computed(() => !platformStore.isWeb || projectStore.hasWebDashboardAccess);
const canSeeProjects = computed(() => !platformStore.isWeb || projectStore.hasWebAccessibleStudios);
const canCreateStudio = computed(() => (
	userStore.user
	&& !accountStore.isOfflineMode
	&& !accountStore.isStudioAuth
	&& canAccessDashboard.value
));
const canCreateProject = computed(() => studioStore.isStudioAdmin && entitlementStore.isStudioActive);
const openCreateStudio = useStudioCreation();
const openConnectStudio = () => {
	menu.disableAllMenus();
	accountStore.isAdditionalAccount = !accountStore.isOfflineMode && Boolean(userStore.user);
	modals.openLoginModal('studio-connect');
};
const openCreateProject = () => {
	if (!canCreateProject.value) return;
	goToProjects();
	modals.setModalVisibility('addProjectModal', true);
};
const canDiscoverTalent = computed(() => platformStore.isWeb && entitlementStore.hasEffectiveFeature('talent_discovery'));
const visibleStudios = computed(() => (
	platformStore.isWeb ? projectStore.webAccessibleStudios : projectStore.studios
));
const activePrivateStudio = computed(() => {
	if (!isPrivateStudioContext.value) return null;
	return projectStore.selectedStudio || visibleStudios.value[0] || null;
});
const studioProjects = computed(() => {
	if (!isPrivateStudioContext.value) return [];
	return Array.isArray(projectStore.projects) ? projectStore.projects : [];
});
const dashboardHeaderTitle = computed(() => {
	if (isPrivateStudioContext.value) {
		return activePrivateStudio.value?.name || accountStore.currentAccount?.studio_name || 'Dashboard';
	}
	return 'Dashboard';
});

const sidePaneActive = computed(() => { return sidePaneIsOpen.value || sidePaneIsPinned.value || isDashboardExpanded.value });

// TODO
stage.sidePaneActive = computed(() => { return sidePaneActive.value });

const showPin = computed(() => { return !projectListClosed.value && projectListPinned.value });

// methods
const getAppIcon = (iconName) => {
	const icon = iconStore.getAppIcon(iconName);
	return icon
};

const profileColor = (uuid) => {
	if (!uuid) {
		return 'var(--surface-3)';
	}
	const parts = uuid.split('-');
	return '#' + parts[0];
};

const formatUnreadBadge = (count) => {
	if (!count || count <= 0) return '';
	return count > 9 ? '9+' : String(count);
};

const unreadBadgeLabel = (accountId) => {
	return formatUnreadBadge(dashboardStore.unreadCountForAccount(accountId));
};

const accountTooltip = (account) => {
	const fullName = `${account.first_name || ''} ${account.last_name || ''}`.trim() || account.username || 'Account';
	if (account.auth_mode === 'studio') {
		const studioName = (account.id === activeAccountId.value ? activePrivateStudio.value?.name : '') || account.studio_name || '';
		return studioName ? `${studioName} - ${fullName}` : fullName;
	}
	return account.email ? `${fullName} - ${account.email}` : fullName;
};

const studioGroupTooltip = (group) => {
	const account = group.primaryAccount;
	const fullName = `${account.first_name || ''} ${account.last_name || ''}`.trim() || account.username || 'Account';
	const studioName = (group.isActive ? activePrivateStudio.value?.name : '')
		|| group.accounts.find((member) => member.studio_name)?.studio_name
		|| '';
	if (!studioName) return fullName;
	const extraCount = group.accounts.length - 1;
	return extraCount > 0 ? `${studioName} - ${fullName} (+${extraCount})` : `${studioName} - ${fullName}`;
};

const railStudioAvatar = (account) => {
	const isActive = account.id === activeAccountId.value;
	const activeStudio = isActive ? activePrivateStudio.value : null;
	if (activeStudio) {
		return studioLogosStore.resolveStudioAvatar(activeStudio) || generateAvatar(account.id);
	}
	const seed = account.studio_id || account.studio_name || account.id;
	return generateStudioAvatar(seed) || generateAvatar(account.id);
};

const selectRailAccount = async (accountId) => {
	if (!accountId || accountId === activeAccountId.value || stage.operationActive) return;
	menu.disableAllMenus();
	await switchToAccount(accountId);
};

const openPrivateProject = async (project) => {
	if (!project) return;
	menu.disableAllMenus();
	const studio = activePrivateStudio.value;
	await openDashboardProject({
		id: project.id,
		name: project.name,
		icon: project.icon,
		uri: project.uri,
		studio_id: studio?.id || '',
		studio_name: studio?.name || '',
		has_remote: project.has_remote,
	});
};

const userFullName = computed(() => {
	let accountUser = user.value;
	if (!accountUser) {
		return 'No User'
	} else {
		return `${accountUser.first_name} ${accountUser.last_name}`;
	}
});

const doNothing = () => {
	// console.log('nothing');
};

const openSettings = () => {
	menu.disableAllMenus();
	stage.setStageVisibility('settings', true);
};

const goToDashboard = () => {
	menu.disableAllMenus();
	dashboardStore.closeStudioPreview();
	projectStore.activeProject = null;
	stage.setStageVisibility(canAccessDashboard.value ? 'dashboard' : 'account', true);
};

const goToDiscover = () => {
	menu.disableAllMenus();
	stage.setStageVisibility('discover', true);
};

const isPreviewStudio = (studio) => {
	const preview = dashboardStore.previewStudio;
	if (!preview || !studio) return false;
	return Boolean((studio.id && preview.id === studio.id) || preview.name === studio.name);
};

const previewStudioOnDashboard = (studio) => {
	menu.disableAllMenus();
	dashboardStore.openStudioPreview(studio);
	const needsSwitch = Boolean(studio && projectStore.selectedStudio?.name !== studio.name);
	if (needsSwitch) {
		projectStore.projectsLoaded = false;
		projectStore.selectStudio(studio).catch((error) => {
			console.error('Error switching studio:', error);
		});
		return;
	}
	if (studio && studio.name !== 'Personal' && studio.hosting_mode !== 'shared_personal' && studioStore.studioUsers.length === 0) {
		studioStore.getStudioUsers().catch((error) => {
			console.error('Error loading studio permissions:', error);
		});
	}
};

const openStudio = (studio) => {
	menu.disableAllMenus();
	dashboardStore.closeStudioPreview();
	const needsSwitch = Boolean(studio && projectStore.selectedStudio?.name !== studio.name);
	if (needsSwitch) {
		projectStore.projectsLoaded = false;
	}
	goToProjects();
	if (needsSwitch) {
		projectStore.selectStudio(studio).catch((error) => {
			console.error('Error switching studio:', error);
		});
	}
};

const isAdminForStudio = (studio) => {
	if (!studio || studio.name === 'Personal' || studio.hosting_mode === 'shared_personal') return false;
	if (!userStore.user || !userStore.isUserAuthenticated) return false;
	const isSelected = (studio.id && projectStore.selectedStudio?.id === studio.id)
		|| projectStore.selectedStudio?.name === studio.name;
	if (isSelected && studioStore.studioUsers.length > 0) return studioStore.isStudioAdmin;
	if (studio.owner_id && studio.owner_id === userStore.user.id) return true;
	return Boolean(studioAdminByKey[`${userStore.user.id}:${studio.id}`]);
};

const refreshStudioAdminRoles = async () => {
	if (isPrivateStudioContext.value || !isDashboardExpanded.value || !userStore.isUserAuthenticated) return;
	const userId = userStore.user?.id;
	if (!userId) return;
	const pendingStudios = visibleStudios.value.filter((studio) => {
		if (!studio?.id || studio.name === 'Personal' || studio.hosting_mode === 'shared_personal') return false;
		return !(`${userId}:${studio.id}` in studioAdminByKey);
	});
	if (pendingStudios.length === 0) return;
	const results = await Promise.allSettled(
		pendingStudios.map((studio) => StudioService.GetStudioUsers(studio.id)),
	);
	results.forEach((result, index) => {
		const studio = pendingStudios[index];
		const key = `${userId}:${studio.id}`;
		if (result.status !== 'fulfilled') {
			console.error(`Failed to load studio users for ${studio.id}:`, result.reason);
			return;
		}
		const users = Array.isArray(result.value) ? result.value : [];
		studioAdminByKey[key] = users.some((member) => member.id === userId && member.role_name === 'admin');
	});
};

const openStudioSettings = async (studio) => {
	menu.disableAllMenus();
	if (studio && projectStore.selectedStudio?.name !== studio.name) {
		await projectStore.selectStudio(studio);
	}
	stage.setStageVisibility('studioSettings', true);
};

watch(
	[isDashboardExpanded, visibleStudios, () => userStore.user?.id],
	() => {
		refreshStudioAdminRoles();
	},
	{ immediate: true },
);

watch(
	[() => accountStore.currentAccount?.id, isPrivateStudioContext],
	() => {
		dashboardStore.closeStudioPreview();
	},
);

const goToProjects = () => {
	stage.setStageVisibility('projects', true);
	stage.markedItems = [];
	stage.selectedItems = [];
	stage.markedCollections = [];
	stage.firstSelectedItemId = '';
	stage.lastSelectedItemId = '';
	stage.selectedItem = null;
	stage.cutItems = [];
	stage.copiedItems = [];
	panes.setPaneVisibility('projectDetails', true);
};

const showUserAccountMenu = (event) => {
	menu.showContextMenu(event, 'accountMenu', true, { anchor: true, position: 'right' });
	if(userStore.getUserAuthentication){
	}
};

const collapseSidePane = () => {
	sidePaneWidth.value = collapsedWidth;
	sidePaneIsOpen.value = !sidePaneIsOpen.value;
	sidePaneIsPinned.value = false;
}

const handleClickOutside = (event) => {
	if (!props.isWideScreen) {
		if (sidePaneIsOpen.value && event.target.closest('.active-project')) {
			collapseSidePane();
		};
	}
};

const logUserOut = async () => {
	await AuthService.Logout()
		.then((data) => {
			userStore.$reset()
			projectStore.$reset();
			trayStates.$reset();
			console.log('user logged out');
		}
		)
		.catch((error) => {
			notificationStore.errorNotification("Logout Failed", error)
		});
}

const logUserIn = () => {
	modals.setModalVisibility('loginModal', true);
};

onMounted(() => {
	if (!accountStore.isLoaded) {
		accountStore.initialize();
	}
	document.addEventListener('click', handleClickOutside);
});

onBeforeUnmount(() => {
	document.removeEventListener('click', handleClickOutside);
});
</script>

<style scoped>

.menu-divider{
	height: 5px;
	margin-top: 10px;
}

.sidebar-tabs {
	overflow: hidden;
	background-color: transparent;
	text-align: center;
	font-size: 14px;
	line-height: 14px;
	background-color: transparent;
	color: var(--text);
	position: relative;
	border-radius: var(--small-radius);
	box-sizing: border-box;
	cursor: pointer;
	display: flex;
	gap: 10px;
	align-items: center;
	padding: .3rem;
	height: max-content;
	width: max-content;
	transition: all 0.3s ease;
	/* background-color: red; */
	opacity: .4;

}

.sidebar-tabs:hover {
	background-color: rgb(121, 121, 121);
	background-color: #ffffff15;
}

.sidebar-tabs:active {
	background-color: rgb(70, 70, 70);
	background-color: #00000013;
}

.sidebar-tabs-pressed {
	box-sizing: border-box;
	background-color: rgba(0, 0, 0, 0.216);
	outline: solid 1px var(--border-strong);
	outline-offset: -1px;
}

.sidebar-tabs-active {
	opacity: 1;
}

.side-pane-open {
	transform: rotate(-180deg);
}

.project-list-header-closed {
	transform: rotate(90deg);
}

.side-pane {
	/* border-right: var(--transparent-line); */
	color: var(--text);
	display: flex;
	flex-direction: column;
	justify-content: space-between;
	box-sizing: border-box;
	overflow: hidden;
	padding: .1rem;
	align-items: center;
	width: 100%;
	min-width: 50px;
	max-width: 240px;
	height: 100%;
	transition: all 0.1s cubic-bezier(0.6, 0.05, 0.01, 0.99);
	background-color: var(--surface-1);
	/* background-color: forestgreen; */
}

.side-pane.side-pane-with-rail {
	flex-direction: row;
	align-items: stretch;
	max-width: 292px;
	padding: 0;
	background-color: var(--surface-1);
}

.account-rail {
	width: 52px;
	height: 100%;
	flex-shrink: 0;
	display: flex;
	flex-direction: column;
	align-items: center;
	padding: .75rem 0 .5rem;
	gap: .85rem;
	box-sizing: border-box;
	background-color: var(--surface-1);
}

.account-rail-items {
	display: flex;
	flex-direction: column;
	align-items: center;
	gap: .85rem;
	width: 100%;
	flex: 1;
	min-height: 0;
	overflow-y: auto;
	overflow-x: hidden;
	scrollbar-width: none;
	padding-bottom: .25rem;
}

.account-rail-items::-webkit-scrollbar {
	display: none;
}

.rail-divider {
	width: 24px;
	height: 1px;
	background-color: var(--surface-3);
	flex-shrink: 0;
	margin: .2rem 0;
}

.rail-item {
	position: relative;
	width: 34px;
	height: 34px;
	border: 0;
	padding: 0;
	background: transparent;
	border-radius: 50%;
	display: grid;
	place-items: center;
	cursor: pointer;
	flex-shrink: 0;
	color: var(--text);
}

.rail-item::before {
	content: "";
	position: absolute;
	left: -9px;
	width: 3px;
	height: 0;
	border-radius: 0 3px 3px 0;
	background-color: var(--text);
	transition: height var(--motion-duration-fast) ease;
}

.rail-item:hover::before {
	height: 10px;
}

.rail-item.is-active::before {
	height: 22px;
}

.rail-item:disabled {
	opacity: .5;
	cursor: not-allowed;
}

.rail-home {
	border-radius: var(--normal-radius);
	background-color: var(--surface-2-5);
}

.rail-home::before {
	display: none;
}

.rail-avatar {
	width: 32px;
	height: 32px;
	border-radius: 50%;
	overflow: hidden;
	display: flex;
	align-items: center;
	justify-content: center;
}

.rail-avatar-studio {
	border-radius: var(--small-radius);
}

.rail-unread-badge {
	position: absolute;
	top: -2px;
	right: -2px;
	min-width: 15px;
	height: 15px;
	padding: 0 4px;
	box-sizing: border-box;
	border-radius: var(--pill-radius);
	background-color: var(--danger);
	border: 2px solid var(--surface-1);
	color: #fff;
	font-size: 9px;
	font-weight: 700;
	line-height: 1;
	display: grid;
	place-items: center;
}

.rail-add-button {
	width: 32px;
	height: 32px;
	border-radius: 50%;
	border: 1px dashed var(--surface-4);
	background: transparent;
	color: var(--text-muted);
	display: grid;
	place-items: center;
	cursor: pointer;
	flex-shrink: 0;
	padding: 0;
	transition: background-color var(--motion-duration-fast) ease, border-color var(--motion-duration-fast) ease;
}

.rail-add-button:hover {
	border-style: solid;
	border-color: var(--surface-5);
	background-color: var(--hover);
}

.sidebar-project-icon {
	--project-icon-size: 18px;
}

.sidebar-empty-hint {
	padding: .45rem .65rem;
	font-size: var(--font-size-compact);
	color: var(--text-muted);
}

.side-pane-content {
	/* background-color: greenyellow; */
	display: flex;
	flex-direction: column;
	justify-content: space-between;
	box-sizing: border-box;
	overflow: hidden;
	/* padding: 1rem .1rem; */
	/* padding-bottom: 1rem; */
	flex: 1;
	min-width: 0;
	width: 100%;
	height: 100%;
	transition: all 0.1s cubic-bezier(0.6, 0.05, 0.01, 0.99);
	/* flex: 1 1 100%; */
}

.side-pane.side-pane-with-rail .side-pane-content {
	background-color: var(--surface-2);
	border-top-left-radius: var(--large-radius);
}

.side-pane-with-rail .studio-sidebar-row:hover,
.side-pane-with-rail .sidebar-nav-tab:hover,
.side-pane-with-rail :deep(.dashboard-account-trigger:hover) {
	background-color: var(--surface-2-5);
}

.pane-options {
	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	flex-direction: column;
	gap: 1rem;
	align-items: flex-start;
	justify-content: flex-start;
	/* padding: .2rem; */
	padding: 1rem 0;
	padding-top: .5rem;
	width: 100%;
	height: max-content;
	min-height: max-content;
	overflow: hidden;
	/* background-color: darkorange; */
}

.pane-options-minimized {
	justify-content: center;
	align-items: center;
	/* background-color: rebeccapurple; */
	/* justify-content: flex-start; */
	align-items: center;
}

.pane-options.pane-options-expanded {
	gap: .25rem;
	padding: .25rem .5rem .75rem;
	align-items: stretch;
}

.pane-options.pane-options-expanded .menu-divider {
	width: 100%;
	margin-top: 0;
	margin-bottom: .35rem;
}

.project-section-header {
	color: var(--text);
	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	flex-direction: row;
	gap: .4rem;
	align-items: center;
	justify-content: space-between;
	/* padding: .2rem; */
	width: 100%;
	height: max-content;
	/* background-color: darkslategrey; */
}

.hide-project-section-header {
	/* visibility: hidden; */
	justify-content: center;
	/* background-color: forestgreen; */
}

.project-section {
	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	flex-direction: column;
	/* align-items: flex-start;
	justify-content: flex-start; */
	width: 100%;
	height: max-content;
	/* background-color: blue; */
	flex: 1;
}

.project-list-items {

	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	flex-direction: column;
	gap: .65rem;
	align-items: center;
	justify-content: flex-start;
	width: 100%;
	height: max-content;
	flex: 1;
	padding-top: .5rem;
	/* background-color: hotpink; */
}

.project-list-items-expanded {
	align-items: stretch;
	gap: .25rem;
	padding: .75rem .5rem 0;
}

.dashboard-sidebar-header {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: .45rem;
	min-height: 28px;
	margin: 0 .2rem .05rem;
	padding: 0 .45rem;
	box-sizing: border-box;
	user-select: none;
}

.dashboard-sidebar-header.is-clickable {
	cursor: pointer;
	border-radius: var(--normal-radius);
	transition: background-color var(--motion-duration-fast) ease;
}

.dashboard-sidebar-header.is-clickable:hover {
	background-color: var(--surface-2-5);
}

.dashboard-header-main {
	display: flex;
	align-items: center;
	gap: .45rem;
	min-width: 0;
	flex: 1;
}

.dashboard-header-icon {
	flex-shrink: 0;
	opacity: .85;
}

.dashboard-header-title {
	min-width: 0;
	margin: 0;
	overflow: hidden;
	color: var(--text);
	font-size: var(--font-size-emphasis);
	font-weight: 400;
	line-height: 1.2;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.studios-sidebar-section {
	display: flex;
	flex-direction: column;
	gap: .25rem;
	margin-top: 0;
	width: 100%;
	max-width: 100%;
	box-sizing: border-box;
	min-height: 0;
	flex: 1 1 auto;
	overflow: hidden;
}

.studios-section-header {
	display: flex;
	align-items: center;
	justify-content: space-between;
	min-height: 32px;
	color: var(--text-muted);
	font-family: inherit;
	font-size: calc(var(--font-size-interface) - 2px);
	font-weight: 600;
	text-transform: uppercase;
	letter-spacing: 0.05em;
	padding: .2rem .65rem;
	border-radius: var(--small-radius);
	user-select: none;
}

.studios-sidebar-list {
	display: flex;
	flex-direction: column;
	gap: 0;
	width: 100%;
	max-width: 100%;
	box-sizing: border-box;
	overflow-x: hidden;
	overflow-y: auto;
	min-height: 0;
	padding-right: .2rem;
}

.studio-sidebar-row {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: .35rem;
	padding: .1rem .35rem .1rem .65rem;
	min-height: 34px;
	box-sizing: border-box;
	border-radius: var(--normal-radius);
	font-family: inherit;
	color: var(--text);
	cursor: pointer;
	user-select: none;
	transition: background-color var(--motion-duration-fast) ease;
}

.studio-sidebar-row-cloud {
	cursor: default;
	position: relative;
}

.studio-sidebar-row-cloud.is-selected {
	background-color: var(--surface-3);
	outline: 1px solid var(--border-strong);
	outline-offset: -1px;
}

.studio-sidebar-row-cloud.is-selected::before {
	content: "";
	position: absolute;
	left: 0;
	top: 6px;
	bottom: 6px;
	width: 3px;
	border-radius: 0 3px 3px 0;
	background-color: var(--text);
}

.side-pane-with-rail .studio-sidebar-row-cloud.is-selected:hover {
	background-color: var(--surface-3);
}

.studio-row-main {
	flex: 1;
	min-width: 0;
	min-height: 30px;
	display: flex;
	align-items: center;
	gap: .35rem;
	cursor: pointer;
}

.studio-sidebar-icon {
	display: grid;
	place-items: center;
	width: 20px;
	height: 20px;
	flex-shrink: 0;
	border-radius: var(--small-radius);
	background: var(--surface-3);
	font-size: calc(var(--font-size-interface) - 2px);
}

.studio-sidebar-avatar {
	display: flex;
	align-items: center;
	justify-content: center;
	width: 20px;
	height: 20px;
	flex-shrink: 0;
	border-radius: 50%;
	overflow: hidden;
}

.studio-actions-divider {
	width: auto;
	margin: .25rem .45rem;
}

.studio-sidebar-actions {
	display: flex;
	flex-direction: column;
	gap: .1rem;
	width: 100%;
	min-width: 0;
	box-sizing: border-box;
}

.studio-sidebar-row:hover {
	background-color: var(--surface-2);
}

.studio-sidebar-name {
	flex: 1;
	min-width: 0;
	font-family: inherit;
	font-size: var(--font-size-compact);
	line-height: 1.3;
	color: var(--text);
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;
}

.studio-row-actions {
	display: flex;
	align-items: center;
	gap: .25rem;
	flex-shrink: 0;
}

.studio-sidebar-row .studio-row-action-hover {
	display: none;
}

.studio-sidebar-row:hover .studio-row-action-hover,
.studio-sidebar-row:focus-within .studio-row-action-hover {
	display: flex;
}

.side-pane-expanded .sidebar-nav-tab {
	width: 100%;
	min-width: 0;
	min-height: 38px;
	padding: .4rem .65rem;
	gap: .65rem;
	border-radius: var(--normal-radius);
	justify-content: flex-start;
	align-items: center;
	font-family: inherit;
	font-size: var(--font-size-compact);
	line-height: 1.3;
	opacity: .78;
	transition: background-color var(--motion-duration-fast) ease, opacity var(--motion-duration-fast) ease;
}

.side-pane-expanded .sidebar-nav-tab :deep(.extra-large-icons) {
	width: 24px;
	height: 24px;
	min-width: 24px;
	min-height: 24px;
	flex-shrink: 0;
}

.side-pane-expanded .sidebar-nav-tab:hover {
	background-color: var(--surface-2);
	opacity: 1;
}

.side-pane-expanded .sidebar-nav-tab.active-button {
	background-color: var(--surface-2-5);
	opacity: 1;
}

.chevron-container {
	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	/* flex-direction: column; */
	gap: .4rem;
	align-items: center;
	justify-content: center;
	/* padding: .2rem; */
	width: 100%;
	height: max-content;
	height: 44px;
	/* background-color: darkorange; */
	/* transition: all 0.3s cubic-bezier(0.6, 0.05, 0.01, 0.99); */
}

.chevron-icon {
	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	width: min-content;
	height: min-content;
	/* background-color: teal; */
	align-items: center;
	justify-content: center;
	/* transition: all 0.3s ease; */
}

.user-avatar {
	overflow: hidden;
	/* background-color: firebrick; */
	color: var(--text);
	position: relative;
	border-radius: var(--small-radius);
	box-sizing: border-box;
	cursor: pointer;
	display: flex;
	aspect-ratio: 1;
	width: 100%;
	align-items: center;
	justify-content: center;
}
</style>

