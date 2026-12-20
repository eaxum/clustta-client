<template>
	<div class="side-pane" :class="{ 'side-pane-expanded': isDashboardExpanded }" ref="sidePane" :style="{ width: computedSidePaneWidth }">
		<div class="side-pane-content">
			<div class="project-section">
				<div class="project-list-items" :class="{ 'project-list-items-expanded': isDashboardExpanded }">
				<header v-if="isDashboardExpanded" class="dashboard-sidebar-header">
					<img class="small-icons dashboard-header-icon" :src="getAppIcon('home')" alt="" />
					<div class="dashboard-header-title">{{ $t('components.sidePane.dashboard') }}</div>
				</header>
				<TabButton v-else :icon="getAppIcon('home')" v-tooltip="$t('components.sidePane.dashboard')" @click="goToDashboard"
					:isActive="stage.activeStage === 'dashboard'" :showLabel="false" :fullWidth="false" :label="$t('components.sidePane.dashboard')"
						:buttonFunction="doNothing" />
				<TabButton v-if="canSeeProjects" :class="{ 'sidebar-nav-tab': isDashboardExpanded }" :icon="getAppIcon('four-squares')" v-tooltip="$t('components.sidePane.allProjects')" @click="goToProjects"
					:isActive="stage.activeStage === 'projects'" :showLabel="isDashboardExpanded" :fullWidth="isDashboardExpanded" :label="$t('components.sidePane.allProjects')"
						:buttonFunction="doNothing" />
				<TabButton v-if="canDiscoverTalent" :class="{ 'sidebar-nav-tab': isDashboardExpanded }" :icon="getAppIcon('person-search')" v-tooltip="$t('components.sidePane.discover')" @click="goToDiscover"
					:isActive="stage.activeStage === 'discover'" :showLabel="isDashboardExpanded" :fullWidth="isDashboardExpanded" :label="$t('components.sidePane.discover')"
						:buttonFunction="doNothing" />

					<div v-if="isDashboardExpanded && (visibleStudios.length > 0 || canCreateStudio)" class="studios-sidebar-section" :class="{ 'is-expanded': expandedSidebarSection === 'studios' }">
						<div class="studios-section-header" role="button" tabindex="0"
							:aria-expanded="expandedSidebarSection === 'studios'"
							@click="toggleSidebarSection('studios')"
							@keydown.enter.self.prevent="toggleSidebarSection('studios')"
							@keydown.space.self.prevent="toggleSidebarSection('studios')">
							<span>{{ $t('components.sidePane.studios') }}</span>
							<div class="sidebar-section-actions" v-stop-propagation>
								<ActionButton v-if="canCreateStudio" :icon="getAppIcon('plus-circle')" :ariaLabel="$t('components.titleBar.newStudio')" v-tooltip="$t('components.titleBar.newStudio')" :buttonFunction="openCreateStudio" />
								<ActionButton class="sidebar-section-chevron" :icon="getAppIcon('chevron-right')" :ariaLabel="$t('components.sidePane.studios')" :aria-expanded="expandedSidebarSection === 'studios'" :allowDeactivate="true" :buttonFunction="() => toggleSidebarSection('studios')" />
							</div>
						</div>
						<div :inert="expandedSidebarSection !== 'studios'" class="studios-sidebar-list app-scrollbar">
							<div
								v-for="studio in visibleStudios"
								:key="studio.id || studio.name"
								class="studio-sidebar-row"
								@click="openStudio(studio)"
							>
								<span class="studio-sidebar-icon" aria-hidden="true">{{ studio.name?.charAt(0).toUpperCase() }}</span>
								<span class="studio-sidebar-name">{{ studio.name }}</span>
								<div class="studio-row-actions" v-stop-propagation>
									<ActionButton
										:icon="getAppIcon('short-arrow-right-up')"
										:ariaLabel="$t('components.sidePane.openStudio')"
										v-tooltip="$t('components.sidePane.openStudio')"
										:buttonFunction="() => openStudio(studio)"
									/>
								</div>
							</div>
						</div>
					</div>

					<div v-if="isDashboardExpanded && (dashboardStore.pinnedProjects.length > 0 || canSeeProjects)" class="studios-sidebar-section" :class="{ 'is-expanded': expandedSidebarSection === 'projects' }">
						<div class="studios-section-header" role="button" tabindex="0"
							:aria-expanded="expandedSidebarSection === 'projects'"
							@click="toggleSidebarSection('projects')"
							@keydown.enter.self.prevent="toggleSidebarSection('projects')"
							@keydown.space.self.prevent="toggleSidebarSection('projects')">
							<span>{{ $t('components.sidePane.projects') }}</span>
							<div class="sidebar-section-actions" v-stop-propagation>
								<ActionButton v-if="canSeeProjects" :icon="getAppIcon('plus-circle')" :isDisabled="!canCreateProject" :ariaLabel="$t('stages.newProject')"
									v-tooltip="$t(entitlementStore.isStudioActive ? 'stages.newProject' : 'notifications.studioInactive')" :buttonFunction="openCreateProject" />
								<ActionButton class="sidebar-section-chevron" :icon="getAppIcon('chevron-right')" :ariaLabel="$t('components.sidePane.projects')" :aria-expanded="expandedSidebarSection === 'projects'" :allowDeactivate="true" :buttonFunction="() => toggleSidebarSection('projects')" />
							</div>
						</div>
						<div :inert="expandedSidebarSection !== 'projects'" class="studios-sidebar-list app-scrollbar">
							<div
								v-for="entry in dashboardStore.pinnedProjects"
								:key="`${entry.studio_name}:${entry.id}`"
								class="studio-sidebar-row pinned-project-row"
								v-tooltip="entry.studio_name"
								@click="openPinnedProject(entry)"
							>
								<DashboardProjectIcon class="pinned-project-icon" :icon="entry.icon" />
								<span class="studio-sidebar-name">{{ entry.name }}</span>
								<div class="studio-row-actions" v-stop-propagation>
									<ActionButton
										:icon="getAppIcon('short-arrow-right-up')"
										:ariaLabel="$t('components.sidePane.openProject')"
										v-tooltip="$t('components.sidePane.openProject')"
										:buttonFunction="() => openPinnedProject(entry)"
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

				<DashboardAccountSwitcher v-if="isDashboardExpanded" />
				<div v-else v-stop-propagation @click="showUserAccountMenu" class="user-avatar" role="button" :aria-label="$t('settings.navigation.account')">
					<span v-tooltip="userFullName" class="single-action-button">
						<div class="profile-picture" :style="{ backgroundColor: profileColor(user?.id) }">
							<img v-if="userStore.user?.photo" class="profile-img" :src="userStore.user.photo">
							<img v-else class="profile-img" :src="generateAvatar(user?.id)">
						</div>
					</span>
				</div>

				<TabButton :class="{ 'sidebar-nav-tab': isDashboardExpanded }" :icon="getAppIcon('cog')" v-tooltip="$t('components.sidePane.settings')"
					@click="openSettings" :isActive="stage.activeStage === 'settings'"
					:showLabel="isDashboardExpanded" :fullWidth="isDashboardExpanded" :label="$t('components.sidePane.settings')" />
				<TabButton v-if="!userStore.getUserAuthentication" :icon="getAppIcon('login')" v-tooltip="$t('components.sidePane.login')"
					:showLabel="sidePaneIsOpen" :fullWidth="sidePaneIsOpen" :buttonFunction="logUserIn" />
				<!-- <TabButton v-else :icon="getAppIcon('logout')" v-tooltip="'Logout'" :showLabel="sidePaneIsOpen"
					:fullWidth="sidePaneIsOpen" :buttonFunction="logUserOut" /> -->
			</div>
		</div>
	</div>
</template>

<script setup>
import { computed, ref, watch, onMounted, onBeforeUnmount } from 'vue';
import { generateAvatar } from '@/lib/avatar';

// services
import { AuthService, SettingsService } from "@/services";
import { openDashboardProject } from '@/lib/dashboardProjectNavigation';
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
const expandedSidebarSection = ref('studios');

const toggleSidebarSection = (section) => {
	expandedSidebarSection.value = expandedSidebarSection.value === section ? '' : section;
};

const fullWidth = '240px';
const collapsedWidth = '50px';

const sidePaneWidth = ref(collapsedWidth);

// computed properties
const user = computed(() => { return userStore.user });
const isDashboardStage = computed(() => stage.activeStage === 'dashboard');
const isDashboardExpanded = computed(() => isDashboardStage.value);
const computedSidePaneWidth = computed(() => (isDashboardExpanded.value ? fullWidth : sidePaneWidth.value));
const canSeeProjects = computed(() => !platformStore.isWeb || projectStore.hasWebAccessibleStudios);
const canCreateStudio = computed(() => userStore.user && !accountStore.isOfflineMode && !accountStore.isStudioAuth);
const canCreateProject = computed(() => studioStore.isStudioAdmin && entitlementStore.isStudioActive);
const openCreateStudio = useStudioCreation();
const openCreateProject = () => {
	if (!canCreateProject.value) return;
	goToProjects();
	modals.setModalVisibility('addProjectModal', true);
};
const canDiscoverTalent = computed(() => platformStore.isWeb && entitlementStore.hasEffectiveFeature('talent_discovery'));
const visibleStudios = computed(() => (
	platformStore.isWeb ? projectStore.webAccessibleStudios : projectStore.studios
));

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
	let accountUser = user.value;
	if (!accountUser) {
		return 'black'
	}
	const parts = uuid.split('-');
	return '#' + parts[0];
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
	projectStore.activeProject = null;
	stage.setStageVisibility('dashboard', true);
};

const goToDiscover = () => {
	menu.disableAllMenus();
	stage.setStageVisibility('discover', true);
};

const openStudio = (studio) => {
	menu.disableAllMenus();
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

watch(
	[isDashboardExpanded, visibleStudios],
	([expanded, studios]) => {
		if (expanded && dashboardStore.pinnedProjects.length === 0) {
			dashboardStore.loadPinnedProjects(studios);
		}
	},
	{ immediate: true, deep: true },
);

watch(
	() => projectStore.pinnedProjects,
	(pinnedIds) => {
		if (projectStore.selectedStudio && projectStore.projects?.length > 0) {
			dashboardStore.syncStudioPinnedProjects(
				projectStore.selectedStudio,
				projectStore.projects,
				pinnedIds,
			);
		}
	},
	{ deep: true },
);

const openPinnedProject = async (entry) => {
	menu.disableAllMenus();
	await openDashboardProject(entry);
};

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

.side-pane-content {
	/* background-color: greenyellow; */
	display: flex;
	flex-direction: column;
	justify-content: space-between;
	box-sizing: border-box;
	overflow: hidden;
	/* padding: 1rem .1rem; */
	/* padding-bottom: 1rem; */
	width: 100%;
	height: 100%;
	transition: all 0.1s cubic-bezier(0.6, 0.05, 0.01, 0.99);
	/* flex: 1 1 100%; */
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
	gap: .45rem;
	min-height: 36px;
	margin: 0 .2rem .4rem;
	padding: 0 .45rem;
	box-sizing: border-box;
	user-select: none;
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
	display: grid;
	grid-template-rows: max-content 0fr;
	gap: 0;
	margin-top: .35rem;
	min-height: 0;
	flex: 0 1 auto;
	overflow: hidden;
	transition: grid-template-rows var(--motion-duration-layout) var(--motion-easing-layout),
		gap var(--motion-duration-layout) var(--motion-easing-layout);
}

.studios-sidebar-section.is-expanded {
	grid-template-rows: max-content 1fr;
	gap: .25rem;
}

.sidebar-section-chevron :deep(img) {
	transition: transform var(--motion-duration-standard) ease;
}

.studios-sidebar-section.is-expanded .sidebar-section-chevron :deep(img) {
	transform: rotate(90deg);
}

.studios-section-header {
	display: flex;
	align-self: start;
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
	cursor: pointer;
	user-select: none;
	transition: background-color var(--motion-duration-fast) ease;
}

.studios-section-header:hover {
	background-color: var(--surface-2);
}

.sidebar-section-actions {
	display: flex;
	align-items: center;
	gap: .15rem;
	opacity: 0;
	pointer-events: none;
	transition: opacity var(--motion-duration-fast) ease;
}

.side-pane:hover .sidebar-section-actions,
.side-pane:focus-within .sidebar-section-actions {
	opacity: 1;
	pointer-events: auto;
}

@media (hover: none) {
	.sidebar-section-actions {
		opacity: 1;
		pointer-events: auto;
	}
}

.studios-sidebar-list {
	display: flex;
	flex-direction: column;
	gap: 0;
	overflow-y: auto;
	min-height: 0;
	padding-right: .2rem;
	opacity: 0;
	transition: opacity var(--motion-duration-standard) ease;
}

.studios-sidebar-section.is-expanded .studios-sidebar-list {
	opacity: 1;
}

.studio-sidebar-row {
	display: flex;
	align-items: center;
	justify-content: space-between;
	gap: .35rem;
	padding: .1rem .35rem .1rem .65rem;
	min-height: 28px;
	box-sizing: border-box;
	border-radius: var(--normal-radius);
	font-family: inherit;
	color: var(--text);
	cursor: pointer;
	user-select: none;
	transition: background-color var(--motion-duration-fast) ease;
}

.pinned-project-icon {
	--project-icon-size: 18px;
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
	opacity: 0;
	pointer-events: none;
	transition: opacity var(--motion-duration-fast) ease;
}

.studio-sidebar-row:hover .studio-row-actions,
.studio-sidebar-row:focus-within .studio-row-actions {
	opacity: 1;
	pointer-events: auto;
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

