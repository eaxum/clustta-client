<template>
	<div style="--wails-drop-target-active" id="clustta-desktop"
		:class="['desktop-root', { 'no-radius': isMaximized }]">
		<TitleBar v-if="titleBarVisible" />
		<FlashMessage :isDesktop="true" />
		<DevelopmentRunnerHost v-if="DevelopmentRunnerHost" />
		<ModalView v-if="modals.activeModal" />
		<div class="desktop-container">
			<div ref="desktopBody" id="desktop-body" class="desktop-body tray-root">
				<SidebarFrame v-if="sidebarVisible" v-show="!panelMaximized" :expanded="expandedSidebarVisible" :expandedWidth="expandedSidebarWidth">
					<SettingsSidebar v-if="settingsSidebarVisible" />
					<TrashSidebar v-else-if="trashSidebarVisible" />
					<SidePane
						v-else
						:isWideScreen="isWideScreen"
					/>
				</SidebarFrame>
				<div class="active-project">
					<HeaderBar v-if="headerBarVisible" v-show="!panelMaximized" />
					<div
						v-show="!panelMaximized"
						ref="mainAreaContainer"
						class="main-area"
						:class="{ 'main-area-expanded-radius': !['browser', 'codeEditor', 'projects'].includes(stage.activeStage), 'main-area-flat-top-left': showDashboardRail }"
					>
						<CenterStage />
					</div>
					<InfoBar v-if="!platformStore.isWeb" @maximize-changed="panelMaximized = $event" />
				</div>
			</div>
		</div>
	</div>
</template>

<script setup>
import { computed, defineAsyncComponent, watch, watchEffect, ref, onMounted, onBeforeUnmount } from 'vue';


// components
import TitleBar from '@/instances/desktop/components/TitleBar.vue'
import InfoBar from '@/instances/desktop/components/InfoBar.vue'
import ModalView from '@/instances/desktop/components/ModalView.vue'
import SidePane from "@/instances/desktop/components/SidePane.vue";
import SidebarFrame from '@/instances/desktop/components/SidebarFrame.vue';
import SettingsSidebar from '@/instances/desktop/settings/components/SettingsSidebar.vue';
import TrashSidebar from '@/instances/desktop/components/TrashSidebar.vue';
import HeaderBar from "@/instances/desktop/components/HeaderBar.vue";
import CenterStage from "@/instances/desktop/components/CenterStage.vue";
import FlashMessage from '@/instances/common/components/FlashMessage.vue';

const DevelopmentRunnerHost = (import.meta.env.DEV && import.meta.env.VITE_PLATFORM !== 'web')
	? defineAsyncComponent(() => import('@clustta/runners/DevelopmentRunnerHost.vue'))
	: null;

// state imports
import { useMenu } from '@/stores/menu';
import { usePaneStore } from '@/stores/panes';
import { useStageStore } from '@/stores/stages';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useUserStore } from '@/stores/users';
import { useProjectStore } from '@/stores/projects';
import { useDndStore } from '@/stores/dnd';
import { usePlatformStore } from '@/stores/platform';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useAccountStore } from '@/stores/accounts';
import { useWebRouteSync } from '@/composables/useWebRouteSync';
import { Events } from "@wailsio/runtime";
import { markStartup } from '@/lib/startupTiming';

// refs
const desktopBody = ref(null);
const isMaximized = ref(false);
const panelMaximized = ref(false);
const mainAreaContainer = ref(null);
// states/stores
const menu = useMenu();
const panes = usePaneStore();
const stage = useStageStore();
const modals = useDesktopModalStore();
const userStore = useUserStore();
const dndStore = useDndStore();
const platformStore = usePlatformStore();
const projectStore = useProjectStore();
const codeEditor = useCodeEditorStore();
const accountStore = useAccountStore();
useWebRouteSync();
const isDevelopment = import.meta.env.DEV;

// computed properties
const isUserActivated = computed(() => userStore.user !== null);
const isWideScreen = ref(false);
const settingsStages = new Set(['settings', 'projectSettings', 'studioSettings']);
const workspaceSidebarStages = new Set(['dashboard', 'projects', 'account', 'discover']);
const settingsSidebarVisible = computed(() => settingsStages.has(stage.activeStage));
const trashSidebarVisible = computed(() => stage.activeStage === 'trash');
const expandedSidebarVisible = computed(() => (
	settingsSidebarVisible.value
	|| trashSidebarVisible.value
	|| stage.activeStage === 'dashboard'
));
const showDashboardRail = computed(() => {
	if (stage.activeStage !== 'dashboard' || !platformStore.isDesktop) return false;
	const nonOffline = accountStore.accounts.filter((account) => account.id !== 'offline-user');
	const cloudCount = nonOffline.filter((account) => account.auth_mode !== 'studio').length;
	const studioKeys = new Set(
		nonOffline
			.filter((account) => account.auth_mode === 'studio')
			.map((account) => {
				if (account.studio_id) return account.studio_id;
				const host = (account.auth_host || '').trim().replace(/\/+$/, '').toLowerCase();
				return host || account.id;
			}),
	);
	return cloudCount + studioKeys.size >= 2;
});
const expandedSidebarWidth = computed(() => (showDashboardRail.value ? 292 : 240));
const sidebarVisible = computed(() => {
	return (
		settingsSidebarVisible.value
		|| trashSidebarVisible.value
		|| workspaceSidebarStages.has(stage.activeStage)
		|| panes.enabledPanes.includes(stage.selectedStage)
	);
});
const headerBarVisible = computed(() => {
	return !workspaceSidebarStages.has(stage.activeStage) && !expandedSidebarVisible.value;
});
const titleBarVisible = computed(() => true);

// methods

Events.On(Events.Types.Windows.WindowDragLeave, async (data) => {
	dndStore.isDragging = false;
	dndStore.isDropHovering = false;
});

const hideContextMenu = (event) => {
	if (menu.contextMenuVisible) {
	}
};

// watchers
watchEffect(() => {
	if (mainAreaContainer.value) {
		menu.contextMenuBounds = mainAreaContainer.value;
	}
	if (isUserActivated.value) {
		if (userStore.canDo('create_asset')) {
			dndStore.userCanDrag = true;
		} else {
			dndStore.userCanDrag = false;
		}
	}
});

watch(
	() => projectStore.activeProject?.id,
	() => codeEditor.switchProject(projectStore.activeProject),
	{ immediate: true },
);

// lifecycle hooks
onMounted(async () => {
	markStartup('desktop-mounted');
	document.addEventListener('click', hideContextMenu);
	await codeEditor.initializeCodeFileTypes();
});

onBeforeUnmount(async () => {
	document.removeEventListener('click', hideContextMenu);
});


</script>


<style scoped>

.operation-mask {
  position: absolute;
  z-index: 3;
  width: 100%;
  height: 100%;
  display: flex;
  transition: opacity var(--motion-duration-slow) ease;
  background-color: rgba(0, 0, 0, 0.5);
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  cursor: not-allowed;
  cursor: wait;
}

.holder {
	color: white;
	display: flex;
	align-items: center;
	justify-content: center;
}

.desktop-root {
	position: fixed;
	width: 100%;
	height: 100%;
	right: 50%;
	transform: translateX(50%);
	overflow: hidden;
	display: flex;
	box-sizing: border-box;
	flex-direction: column;
}

.desktop-container {
	position: relative;
	flex-direction: column;
	width: 100%;
	height: 100%;
	overflow: hidden;
	display: flex;
	box-sizing: border-box;
	min-width: 1000px;
}

.no-radius {
	border-radius: 0;
	outline: 0px;
	width: 100.001%;
	border: 0px;
}

.desktop-body {
	display: flex;
	height: 100vh;
	width: 100vw;
	background-color: var(--surface-1);
	/* background-color: orange; */
	overflow: hidden;
	box-sizing: border-box;
}

.active-project {
	display: flex;
	flex: 1;
	flex-direction: column;
	width: 100%;
	height: 100%;
	overflow: hidden;
	box-sizing: border-box;
}

.main-area {
	position: relative;
	box-sizing: border-box;
	display: flex;
	width: 100%;
	height: 100%;
	overflow: hidden;
	padding-bottom: 0;
	padding-top: 0;
	background-color: forestgreen;
	background-color: var(--surface-2-5);
	border-radius: var(--large-radius) var(--large-radius) 0 0;
}

.main-area-expanded-radius {
	border-radius: var(--very-large-radius) var(--very-large-radius) 0 0;
}

.main-area-flat-top-left {
	border-top-left-radius: 0;
}
</style>

