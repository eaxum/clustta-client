<template>
	<div class="project-list" ref="projectListRef" 
       :class="{ 
         'is-disabled': stage.operationActive, 
         'top-gradient': showTopGradient && !showCenterGradient, 
         'bottom-gradient': showBottomGradient && !showCenterGradient,
         'center-gradient': showCenterGradient 
       }" 
       @scroll="handleScroll">
		
	   <div v-if="projects.length" v-tooltip="pinnedIndicatorTooltip" 
			class="pinned-indicator" :class="{ 'clickable': isHoveringPinned }"
			@mouseenter="isHoveringPinned = true" @mouseleave="isHoveringPinned = false" @click="togglePinProject">
			<div class="menu-divider"></div>
			<img class="tiny-icons" :src="getAppIcon(pinnedIndicatorIcon)">
			<div class="menu-divider"></div>
		</div>

		<span class="compound-list-item" :class="{ 'is-active': isActiveProject(project) }" v-for="(project, index) in projects" :key="project.uri">


			<div ref="listItem" class="project-avatar-item" v-tooltip="sidePaneActive ? '' : project.name"
				@click.stop="projectStore.gotoProject(project)"
				:class="{ 'project-avatar-item-centered': !sidePaneActive, 'project-avatar-item-active': isActiveProject(project) }">

				<span v-if="project.icon.length < 10" class="project-icon">{{ decodeEmoji(project.icon) }}</span>
				<span v-else class="project-icon">
					<img class="screenshot-thumb" :src="project.icon">
				</span>

			</div>

		</span>

		<div v-if="recents.length" v-tooltip="isHoveringRecents ? $t('components.projectList.clearRecentProjects') : $t('components.projectList.recentProjects')" 
			 class="pinned-indicator" :class="{ 'clickable': isHoveringRecents }"
			 @mouseenter="isHoveringRecents = true" @mouseleave="isHoveringRecents = false" @click="clearRecents">
			<div class="menu-divider"></div>
			<img class="tiny-icons" :src="getAppIcon(isHoveringRecents ? 'broom' : 'clock')">
			<div class="menu-divider"></div>
		</div>

		<span class="compound-list-item" :class="{ 'is-active': isActiveProject(project) }" v-for="(project, index) in recents" :key="project.uri">


			<div ref="listItem" class="project-avatar-item" v-tooltip="sidePaneActive ? '' : project.name"
				@click.stop="projectStore.gotoProject(project)"
				:class="{ 'project-avatar-item-centered': !sidePaneActive, 'project-avatar-item-active': isActiveProject(project) }">

				<span v-if="project.icon.length < 10" class="project-icon">{{ decodeEmoji(project.icon) }}</span>
				<span v-else class="project-icon">
					<img class="screenshot-thumb" :src="project.icon">
				</span>

				<div v-if="project.is_remote && activeProjectIndex === index && !sidePaneActive && project.is_unsynced"
					class="critical-items" :style="{ top: anchor.top + 'px', left: anchor.left + 'px' }">
				</div>

				<div v-if="sidePaneActive && project.is_unsynced" class="critical-items critical-items-static">
				</div>

			</div>

		</span>
	</div>
	
</template>

<script setup>
import { useIconStore } from '@/stores/icons';
const iconStore = useIconStore();

const getAppIcon = (iconName) => {
	const icon = iconStore.getAppIcon(iconName);
	return icon
};

// imports
import { computed, ref, onMounted, onUnmounted } from 'vue';
import { useI18n } from 'vue-i18n';

// services
import { SettingsService } from '@/services';
import { decodeEmoji } from '@/services/utils';

// stores/state imports
import { useStageStore } from '@/stores/stages';
import { useProjectStore } from '@/stores/projects';
import { useDashboardStore } from '@/stores/dashboard';
import { usePlatformStore } from '@/stores/platform';
import { useNotificationStore } from '@/stores/notifications';

// refs
const stage = useStageStore();
const projectStore = useProjectStore();
const platformStore = usePlatformStore();
const notificationStore = useNotificationStore();

const { t } = useI18n();
const listItem = ref(null);
const isHoveringPinned = ref(false);
const isHoveringRecents = ref(false);

const props = defineProps({
	sidePaneActive: Boolean,
})

// computed properties
const activeProjectIsPinned = computed(() => {
	const activeProject = projectStore.getActiveProject;
	if (!activeProject) return false;
	return projectStore.pinnedProjects?.includes(activeProject.id);
});

const activeProjectIndex = computed(() => {
	const projects = projectStore.projects;
	const activeProject = projectStore.getActiveProject;
	return projects.indexOf(activeProject);
});

const projects = computed(() => {
	const pinnedProjects = projectStore.pinnedProjects;
	return projectStore.projects.filter((project) => (project.is_downloaded || platformStore.isWeb) && pinnedProjects?.includes(project.id));
});

const recents = computed(() => {
	const pinnedProjects = projectStore.pinnedProjects;
	const recentProjects = projectStore.recentProjects;
	let recentProjectsAvailable = projectStore.projects.filter((project) => (project.is_downloaded || platformStore.isWeb) && recentProjects?.includes(project.id) && !pinnedProjects?.includes(project.id));

	// sort recent projects by most recent
	recentProjectsAvailable.sort((a, b) => {
		return recentProjects.indexOf(a.id) - recentProjects.indexOf(b.id);
	});

	// Calculate how many recent projects we can show
	const pinnedCount = projects.value.length || 0;
	const maxRecentCount = 10 - pinnedCount;

	return recentProjectsAvailable.slice(0, Math.max(0, maxRecentCount));
});

const pinnedIndicatorIcon = computed(() => {
	if (!isHoveringPinned.value) return 'pin';
	return activeProjectIsPinned.value ? 'unpin' : 'new-pin';
});

const pinnedIndicatorTooltip = computed(() => {
	if (!isHoveringPinned.value) return t('components.projectList.pinnedProjects');
	return activeProjectIsPinned.value ? t('components.projectList.unpinProject') : t('components.projectList.pinProject');
});

const criticalItemsDot = computed(() => {
	return projectStore.getActiveProject.has_remote && projectStore.getActiveProject.is_unsynced && !props.sidePaneActive
});

const anchor = computed(() => {
	if (listItem.value) {
		const anchor = listItem.value[activeProjectIndex.value].getBoundingClientRect();
		const anchorData = { top: (anchor.top - 3), left: (anchor.right - 7) }
		return anchorData
	} else {
		return { top: 0, left: 0 }
	}
});

// methods
const isActiveProject = (project) => {
	if (!project) {
		return false
	}
	return projectStore.getActiveProjectName === project.name
};

const dynamicName = (string) => {
	return props.sidePaneActive ? string : string[0].toUpperCase();
};

// Toggles pin state for the active project.
const togglePinProject = async () => {
	const activeProject = projectStore.getActiveProject;
	if (!activeProject) return;
	const studioName = projectStore.getSelectedStudioName;
	const projectId = activeProject.id;
	if (activeProjectIsPinned.value) {
		await SettingsService.UnpinProject(studioName, projectId);
		projectStore.pinnedProjects = projectStore.pinnedProjects.filter((item) => item !== projectId);
	} else {
		await SettingsService.PinProject(studioName, projectId);
		projectStore.pinnedProjects.push(projectId);
	}
};

const clearRecents = () => {
	useDashboardStore().clearRecentProjects().then(() => {
		notificationStore.addNotification(t('components.projectList.recentProjectsCleared'), t('components.projectList.recentProjectsCleared'), "success");
	});
};

const projectListRef = ref(null);
const showTopGradient = ref(false);
const showBottomGradient = ref(false);
const showCenterGradient = ref(false);
const SCROLL_TOLERANCE_PX = 1;
let resizeObserver = null;


onMounted(() => {
	handleScroll();
	resizeObserver = new ResizeObserver(handleScroll);
	resizeObserver.observe(projectListRef.value);
});

onUnmounted(() => {
	resizeObserver?.disconnect();
});

const handleScroll = () => {
	const element = projectListRef.value;
	if (!element) return;

	const hasTopOverflow = element.scrollTop > SCROLL_TOLERANCE_PX;
	const remainingScroll = element.scrollHeight - element.clientHeight - element.scrollTop;
	const hasBottomOverflow = remainingScroll > SCROLL_TOLERANCE_PX;

	showTopGradient.value = hasTopOverflow;
	showBottomGradient.value = hasBottomOverflow;
	showCenterGradient.value = hasTopOverflow && hasBottomOverflow;
};
</script>

<style scoped>

.pinned-indicator{
	display: flex;
	align-items: center;
	/* background-color: hotpink; */
}

.pinned-indicator.clickable {
	cursor: pointer;
}

.pinned-indicator.clickable .tiny-icons {
	opacity: .7;
}

.tiny-icons{
	padding-top: .3rem;
	height: 20px;
	opacity: .3;
}

.alert-items {
	z-index: 10000;
	overflow: hidden;
	width: 10px;
	height: 10px;
	background-color: #ecb603;
	border-radius: var(--tiny-radius);
	position: absolute;
	position: fixed;
	display: flex;
	align-items: center;
	justify-content: center;
	top: 15px;
	right: 15px;
	border-radius: var(--small-radius);
	padding: 3px;
	font-size: 12px;
	color: white;
	/* outline-offset: -1px; */
	outline: solid 1px rgb(236, 182, 3);
}

.critical-items {
	/* z-index: 10000; */
	overflow: hidden;
	width: min-content;
	max-width: 30px;
	min-width: 5px;
	height: 5px;
	background-color: #ecb603;
	border-radius: var(--tiny-radius);
	position: absolute;
	position: fixed;
	display: flex;
	align-items: center;
	justify-content: center;
	border-radius: var(--small-radius);
	padding: 3px;
	font-size: 12px;
	color: white;
	outline: solid 1px #bd2d2d;
	background-color: #bd2d2d;
}

.critical-items-static {
	position: relative;
}


.project-avatar-item {
	border-radius: var(--small-radius);
	box-sizing: border-box;
	cursor: pointer;
	display: flex;
	gap: 10px;
	justify-content: flex-start;
	align-items: center;
	padding: 3px 3px;
	width: 100%;
	color: #fff;
	overflow: hidden;
	text-wrap: nowrap;
	box-sizing: border-box;
	height: 35px;
	width: 35px;
	aspect-ratio: 1;
	position: relative;
	justify-content: space-between;
	transform-origin: center;
	transition: transform 0.18s cubic-bezier(0.34, 1.56, 0.64, 1);
}

.project-avatar-item:hover {
	transform: scale(1.08);
}

.project-avatar-item:active {
	transform: scale(1.02);
	transition: transform 0.08s ease-out;
}

.project-avatar-item-text {
	overflow: hidden;
	/* background-color: chocolate; */
	text-overflow: ellipsis;
}

.project-avatar-item {
	/* flex-direction: row; */
}

.project-avatar-item-centered {
	justify-content: center;
}

.project-item-preview-image {
	display: flex;
	box-sizing: border-box;
	align-items: center;
	justify-content: center;
	overflow: hidden;
	height: 100%;
	width: 100%;
	aspect-ratio: 1;
	/* background-color: var(--surface-4); */
	border-radius: var(--tiny-radius);
	filter: blur(0px);
}

.project-icon {
	font-size: x-large;
	font-family: var(--font-family-emoji);
	font-size: 1.8rem;
}

.project-avatar-item-active {
	background-color: rgb(173, 173, 173);
	background-color: var(--surface-4);
	color: var(--surface-1);
	outline: var(--transparent-line);
	outline-offset: -1px;
}

.project-avatar-item-active:hover {
	color: var(--surface-1);
	transform: scale(1.08);
}

.project-list {
	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	flex-direction: column;
	gap: 1rem;
	padding: 2px 0;
	width: 100%;
	height: max-content;
	/* background-color: var(--surface-1); */
	border-radius: var(--small-radius);
	transition: all 0.3s cubic-bezier(0.6, 0.05, 0.01, 0.99);
	height: 100%;
	overflow-y: scroll;
	position: relative; 
}

.project-list::-webkit-scrollbar {
	width: 0px;
}

/* Gradient overlay elements */
.top-gradient {
	background: linear-gradient(to bottom, var(--surface-2) 0%, transparent 10%);
}

.bottom-gradient {
	background: linear-gradient(to top, var(--surface-2) 0%, transparent 10%);
}

.center-gradient {
	background: 
		linear-gradient(to bottom, var(--surface-2) 0%, transparent 10%),
		linear-gradient(to top, var(--surface-2) 0%, transparent 10%);

}

.gradient-overlay.visible {
	opacity: 1;
}

.project-list-closed {
	height: 0px;
	padding: 0px .2rem;
}

.project-list-minimized {
	overflow: hidden;

	align-items: center;
}

.compound-list-item {
	position: relative;
	display: flex;
	align-items: center;
	justify-content: center;
	width: 100%;
}

.compound-list-item::before {
	content: "";
	position: absolute;
	left: 0;
	width: 3px;
	height: 0;
	border-radius: 0 3px 3px 0;
	background-color: var(--text);
	transition: height var(--motion-duration-fast) ease;
}

.compound-list-item:hover::before {
	height: 10px;
}

.compound-list-item.is-active::before {
	height: 22px;
}

.menu-divider{
	height: 5px;
	margin-top: 10px;
	margin-bottom: 10px;
}

.chevron-container {
	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	/* flex-direction: column; */
	gap: .4rem;
	align-items: center;
	justify-content: center;
	padding: .2rem;
	width: 100%;
	height: max-content;
	height: 44px;
	/* background-color: darkorange; */
	transition: all 0.3s cubic-bezier(0.6, 0.05, 0.01, 0.99);
}

.chevron-icon {
	display: flex;
	box-sizing: border-box;
	overflow: hidden;
	width: min-content;
	height: min-content;
	/* background-color: teal; */
	transition: all 0.3s ease;
}
</style>

