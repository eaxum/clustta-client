<template>
	<div ref="stageContainer" :class="['center-stage', { 'web-mode': platformStore.isWeb, 'discover-active': stage.activeStage === 'discover' }]" @scroll="disableMenu()">
		<ContextMenu />
		<component
			v-for="visibleStage in visibleStages"
			:key="visibleStage.name"
			:is="visibleStage.component"
			v-bind="visibleStage.name === 'discover' ? { embedded: true } : {}"
		/>
	</div>
</template>

<script setup>
// imports
import { computed, defineAsyncComponent, ref, onMounted } from 'vue';

// state imports
import { useMenu } from '@/stores/menu';
import { useStageStore } from '@/stores/stages';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useSettingsStore } from '@/stores/settings';

// states/stores
const menu = useMenu();
const stage = useStageStore();
const platformStore = usePlatformStore();
const projectStore = useProjectStore();
const settingsStore = useSettingsStore();
const stageContainer = ref(null);

// components
import Projects from '@/instances/desktop/stages/Projects.vue'
import Dashboard from '@/instances/desktop/stages/Dashboard.vue'
import ContextMenu from '@/instances/desktop/menus/ContextMenu.vue'
import BrowserSkeleton from '@/instances/desktop/components/BrowserSkeleton.vue'

const Browser = defineAsyncComponent({
	loader: () => import('@/instances/desktop/stages/Browser.vue'),
	loadingComponent: BrowserSkeleton,
	delay: 0,
});
const TrashList = defineAsyncComponent(() => import('@/instances/desktop/stages/TrashList.vue'));
const UserProfile = defineAsyncComponent(() => import('@/instances/desktop/stages/UserProfile.vue'));
const Settings = defineAsyncComponent(() => import('@/instances/desktop/stages/Settings.vue'));
const ProjectSettings = defineAsyncComponent(() => import('@/instances/desktop/stages/ProjectSettings.vue'));
const StudioSettings = defineAsyncComponent(() => import('@/instances/desktop/stages/StudioSettings.vue'));

const CodeEditorStage = import.meta.env.VITE_PLATFORM !== 'web'
	? defineAsyncComponent(() => import('@/instances/desktop/stages/CodeEditorStage.vue'))
	: null;
const DiscoverPage = defineAsyncComponent(() => import('@/instances/web/DiscoverPage.vue'));

const pageComponents = {
	projects: Projects,
	dashboard: Dashboard,
	browser: Browser,
	codeEditor: CodeEditorStage,
	trash: TrashList,
	account: UserProfile,
	discover: DiscoverPage,
	settings: Settings,
	projectSettings: ProjectSettings,
	studioSettings: StudioSettings,
};

const projectDatabaseStages = new Set(['browser', 'codeEditor', 'projectSettings', 'trash']);

const visibleStages = computed(() => {
	const stages = Object.entries(stage.stages)
		.filter(([name, isVisible]) => isVisible)
		.map(([name]) => ({
			name,
			component: pageComponents[name],
		}));
	if (projectStore.activeProjectCanQuery) return stages;
	if (!stages.some(({ name }) => projectDatabaseStages.has(name))) return stages;
	return [{ name: 'projects', component: Projects }];
});



// methods
const disableMenu = () => {
	menu.disableAllMenus();
};

onMounted(async () => {
	if (stage.activeStage) return;
	if (platformStore.isWeb) {
		const initialWebStage = projectStore.hasWebDashboardAccess ? 'dashboard' : 'account';
		stage.setStageVisibility(initialWebStage, true);
		return;
	}
	if (!settingsStore.startupPreferencesLoaded) {
		await settingsStore.initializeStartupView();
	}
	const initialStage = settingsStore.startupView === 'recent_studio' ? 'projects' : 'dashboard';
	stage.setStageVisibility(initialStage, true);
});


</script>

<style scoped>

.center-stage {
	padding: .4rem;
	position: relative;
	height: 100%;
	width: 100%;
	display: flex;
	box-sizing: border-box;
	align-items: center;
	justify-content: center;
	overflow: hidden;
	min-width: 550px;
	background-color: firebrick;
	background-color: var(--surface-2-5);
	/* background-color: forestgreen; */
}

.center-stage.web-mode {
	min-width: unset;
}

.center-stage.discover-active {
	padding: 0;
}

.center-stage > .absolute-pane {
	width: 100%;
	height: 100%;
	padding-bottom: 0;
}
</style>

