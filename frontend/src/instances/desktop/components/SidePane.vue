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
				<TabButton v-if="canSeeProjects && !isDashboardStage" :icon="getAppIcon('four-squares')" v-tooltip="$t('components.sidePane.allProjects')" @click="goToProjects"
					:isActive="stage.activeStage === 'projects'" :showLabel="isDashboardExpanded" :fullWidth="isDashboardExpanded" :label="$t('components.sidePane.allProjects')"
						:buttonFunction="doNothing" />
				<TabButton v-if="canDiscoverTalent" :class="{ 'sidebar-nav-tab': isDashboardExpanded }" :icon="getAppIcon('person-search')" v-tooltip="$t('components.sidePane.discover')" @click="goToDiscover"
					:isActive="stage.activeStage === 'discover'" :showLabel="isDashboardExpanded" :fullWidth="isDashboardExpanded" :label="$t('components.sidePane.discover')"
						:buttonFunction="doNothing" />

					<div v-if="isDashboardExpanded && visibleStudios.length > 0" class="studios-sidebar-section">
						<div class="studios-section-header">{{ $t('components.sidePane.studios') }}</div>
						<div class="studios-sidebar-list app-scrollbar">
							<div
								v-for="studio in visibleStudios"
								:key="studio.id || studio.name"
								class="studio-sidebar-row"
								@click="openStudio(studio)"
							>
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

					<div v-if="isDashboardExpanded && dashboardStore.pinnedProjects.length > 0" class="studios-sidebar-section">
						<div class="studios-section-header">{{ $t('components.sidePane.projects') }}</div>
						<div class="studios-sidebar-list app-scrollbar">
							<div
								v-for="entry in dashboardStore.pinnedProjects"
								:key="`${entry.studio_name}:${entry.id}`"
								class="studio-sidebar-row pinned-project-row"
								v-tooltip="entry.studio_name"
								@click="openPinnedProject(entry)"
							>
								<span v-if="entry.icon && entry.icon.length < 10" class="pinned-project-emoji">
									{{ decodeEmoji(entry.icon) }}
								</span>
								<img
									v-else-if="entry.icon"
									class="pinned-project-thumb no-filter"
									:src="entry.icon"
									alt=""
								/>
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

				<div v-stop-propagation @click="showUserAccountMenu" class="user-avatar" :class="{ 'user-avatar-expanded': isDashboardExpanded }" role="button" :aria-label="$t('settings.navigation.account')">
					<span v-tooltip="isDashboardExpanded ? '' : userFullName" class="single-action-button">
						<div class="profile-picture" :style="{ backgroundColor: profileColor(user?.id) }">
							<img v-if="userStore.user?.photo" class="profile-img" :src="userStore.user.photo">
							<img v-else class="profile-img" :src="generateAvatar(user?.id)">
						</div>
					</span>
					<span v-if="isDashboardExpanded" class="avatar-label">{{ userFullName }}</span>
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
import { decodeEmoji } from '@/services/utils';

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

// props
const props = defineProps({
	isWideScreen: Boolean,
});

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import TabButton from '@/instances/desktop/components/TabButton.vue';
import ProjectList from '@/instances/desktop/components/ProjectList.vue'

// refs
const sidePane = ref(null);
const sidePaneIsOpen = ref(false);
const sidePaneIsPinned = ref(false);
const projectListClosed = ref(false);
const projectListPinned = ref(false);

const fullWidth = '240px';
const collapsedWidth = '50px';

const sidePaneWidth = ref(collapsedWidth);

// computed properties
const user = computed(() => { return userStore.user });
const isDashboardStage = computed(() => stage.activeStage === 'dashboard');
const isDashboardExpanded = computed(() => isDashboardStage.value);
const computedSidePaneWidth = computed(() => (isDashboardExpanded.value ? fullWidth : sidePaneWidth.value));
const canSeeProjects = computed(() => !platformStore.isWeb || projectStore.hasWebAccessibleStudios);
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
	if (!entry?.id || !entry?.studio_name) return;
	menu.disableAllMenus();

	const studio = visibleStudios.value.find(
		(s) => (entry.studio_id && s.id === entry.studio_id) || s.name === entry.studio_name,
	) || { id: entry.studio_id || '', name: entry.studio_name };

	const needsSwitch = projectStore.selectedStudio?.name !== studio.name;
	if (needsSwitch) {
		projectStore.selectedStudio = studio;
		projectStore.studioUrl = '';
		projectStore.studioUrlKey = '';
		projectStore.clearProjectSelection();
		SettingsService.SetLastStudio(studio.name);
		projectStore.loadProjects().catch((error) => {
			console.warn('Background studio load failed:', error);
		});
	}

	if (entry.uri) {
		const started = await projectStore.gotoProject({
			id: entry.id,
			name: entry.name,
			icon: entry.icon || '',
			uri: entry.uri,
			has_remote: Boolean(entry.has_remote ?? (studio.name !== 'Personal')),
			is_downloaded: true,
			is_tracked: true,
		});
		if (started !== false) return;
	}

	openStudio(studio);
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
@import "@/assets/desktop.css";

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
	display: flex;
	flex-direction: column;
	gap: .25rem;
	margin-top: .35rem;
	min-height: 0;
	flex: 0 1 auto;
	max-height: 45%;
	overflow: hidden;
}

.studios-section-header {
	color: var(--text-muted);
	font-family: inherit;
	font-size: calc(var(--font-size-interface) - 2px);
	font-weight: 600;
	text-transform: uppercase;
	letter-spacing: 0.05em;
	padding: .2rem .65rem;
	user-select: none;
}

.studios-sidebar-list {
	display: flex;
	flex-direction: column;
	gap: 0;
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
	min-height: 28px;
	box-sizing: border-box;
	border-radius: var(--normal-radius);
	font-family: inherit;
	color: var(--text);
	cursor: pointer;
	user-select: none;
	transition: background-color var(--motion-duration-fast) ease;
}

.pinned-project-emoji {
	flex-shrink: 0;
	font-size: 14px;
	line-height: 1;
}

.pinned-project-thumb {
	width: 14px;
	height: 14px;
	border-radius: 3px;
	object-fit: cover;
	flex-shrink: 0;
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

.avatar-label {
	font-family: inherit;
	font-size: var(--font-size-compact);
	line-height: 1.3;
	color: var(--text);
	white-space: nowrap;
	overflow: hidden;
	text-overflow: ellipsis;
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

.user-avatar.user-avatar-expanded {
	aspect-ratio: auto;
	height: auto;
	min-height: 38px;
	justify-content: flex-start;
	gap: .65rem;
	padding: .4rem .65rem;
	border-radius: var(--normal-radius);
	opacity: .78;
	transition: background-color var(--motion-duration-fast) ease, opacity var(--motion-duration-fast) ease;
}

.user-avatar.user-avatar-expanded .single-action-button {
	display: flex;
	align-items: center;
	justify-content: center;
	flex-shrink: 0;
	width: 24px;
	height: 24px;
	padding: 0;
}

.user-avatar.user-avatar-expanded:hover {
	background-color: var(--surface-2);
	opacity: 1;
}
</style>

