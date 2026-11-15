<template>
  <div class="tabs-container">
    <div ref="tabBar" class="tab-bar">
      <div ref="selectionIndicator" class="selection-indicator" :class="{
        'selection-indicator-ready': isIndicatorReady,
        'selection-indicator-teleporting': isIndicatorTeleporting,
      }"
        :style="indicatorStyle" aria-hidden="true"></div>

      <TransitionGroup name="tab-list">
        <div v-for="(workspace, index) in workspaceTabs" ref="workspaceTabElements" :key="workspace.name"
          :data-workspace-name="workspace.name" class="tab"
          :class="{ 'active': isActiveTab(workspace), 'dragging': draggedTabIndex === index }"
          @mousedown="startDrag($event, index)" @click="setWorkspace(workspace.name)" :style="getTabStyle(index)">

          <div class="workspace-tab-meta">
            <img v-if="workspace.icon" :src="workspace.icon" class="tab-favicon" alt="favicon">
            <span class="tab-title">{{ getWorkspaceLabel(workspace.name) }}</span>
            <div v-if="index > 1" class="workspace-tab-actions" v-stop-propagation>
              <span v-if="isActiveTab(workspace) && isDirty && !isDefaultWorkspace && canSaveOver"
                v-tooltip="$t('components.workspaceTabs.updateWorkspace')" @click.stop="saveOverWorkspace" class="workspace-tab-button workspace-hover-button">
                <img class="small-icons no-cursor" :src="getAppIcon('circle-check')">
              </span>
              <span v-if="isActiveTab(workspace) && isDirty && !isDefaultWorkspace"
                v-tooltip="$t('components.workspaceTabs.resetWorkspace')" @click.stop="resetWorkspace" class="workspace-tab-button workspace-hover-button">
                <img class="small-icons no-cursor" :src="getAppIcon('undo')">
              </span>
              <span v-tooltip="$t('components.workspaceTabs.deleteWorkspace')"
                @click.stop="deleteWorkspace(workspace.name)" class="workspace-tab-button workspace-hover-button">
                <img class="small-icons no-cursor" :src="getAppIcon('minus-circle')">
              </span>
            </div>
            <ActionButton v-if="isActiveTab(workspace) && isDirty && !isDefaultWorkspace" class="dirty-indicator"
              :icon="getAppIcon('dot-big')" :useAlert="true" :noFilter="true" />
          </div>

        </div>
      </TransitionGroup>

      <TransitionGroup name="tab-list">
        <div
          v-for="(document, documentIndex) in codeEditor.documents"
          :key="document.path"
          :data-tab-key="document.path"
          class="tab source-tab"
          :class="{
            active: isActiveDocument(document),
            preview: document.preview,
            'source-tab-first': documentIndex === 0,
          }"
          @click="codeEditor.activateDocument(document.path)"
          @dblclick="codeEditor.pinDocument(document.path)"
        >
          <div class="workspace-tab-meta">
            <img class="code-file-icon" :src="getCodeFileIcon(document)" alt="">
            <span class="tab-title">{{ document.name }}</span>
            <ActionButton
              v-if="document.dirty"
              class="document-dirty"
              :icon="getAppIcon('dot-big')"
              :useAlert="true"
              :noFilter="true"
              :buttonFunction="(event) => showDirtyCloseMenu(event, document)"
              v-tooltip="'Modified'"
            />
            <ActionButton
              v-else
              class="document-close"
              :icon="getAppIcon('close')"
              :buttonFunction="() => codeEditor.closeDocument(document.path)"
              v-tooltip="'Close'"
            />
          </div>
        </div>
      </TransitionGroup>
      
      <span class="workspace-tab-button">
          <ActionButton v-if="addWorkspaceVisible" :icon="getAppIcon('plus-circle')" 
          v-tooltip="withinLimits ? $t('components.workspaceTabs.saveWorkspace') : $t('components.workspaceTabs.unableToAddWorkspaces')"
              :buttonFunction="addWorkspace" />
      </span>
      
      
    </div>
  </div>
</template>

<script setup>
// imports
import { ref, onMounted, onUnmounted, computed, nextTick, watch } from 'vue'
import { useI18n } from 'vue-i18n';
import { SettingsService } from "@/services";
import emitter from '@/lib/mitt';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue'

// state imports
import { useIconStore } from '@/stores/icons';
import { useCollectionStore } from '@/stores/collections';
import { useCommonStore } from '@/stores/common';
import { useProjectStore } from '@/stores/projects';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useCodeEditorStore } from '@/stores/codeEditor';
import { useStageStore } from '@/stores/stages';
import { useMenu } from '@/stores/menu';
import { getCodeFileIcon } from '@/lib/codeFileIcons';



// states/stores
const iconStore = useIconStore();
const collectionStore = useCollectionStore();
const commonStore = useCommonStore();
const projectStore = useProjectStore();
const modals = useDesktopModalStore();
const codeEditor = useCodeEditorStore();
const stage = useStageStore();
const menu = useMenu();
const { t } = useI18n();

// computed props
const workspaceTabs = computed(() => { return commonStore.workspaces });
const activeWorkspace = computed(() => { return commonStore.activeWorkspace });

const activeWorkspaceIndex = computed(() => {
  const allWorkspaces = commonStore.workspaces;
  const activeWorkspaceName = commonStore.activeWorkspace;
  const activeWorkspace = commonStore.workspaces.find((item) => item.name === activeWorkspaceName);
  const workspaceIndex = allWorkspaces.indexOf(activeWorkspace);
  return workspaceIndex
});

const addWorkspaceVisible = computed(() => {
  // Only show save button when on the Project workspace
  const defaultWorkspace = commonStore.activeWorkspace === 'Project';
  if (!defaultWorkspace) return false;

  // Show whenever Project has any unsaved change (filters, search, navigation, view mode).
  return commonStore.isWorkspaceDirty;
});

// Whether the active workspace can be saved over (only custom workspaces, index > 1).
const canSaveOver = computed(() => {
  return activeWorkspaceIndex.value > 1;
});

// Whether the active workspace is the Project workspace.
const isDefaultWorkspace = computed(() => commonStore.activeWorkspace === 'Project');

// Whether the active workspace filters have changed from the saved snapshot.
const isDirty = computed(() => commonStore.isWorkspaceDirty);

const withinLimits = computed(() => {
  return workspaceTabs.value.length < 5
})

const getAppIcon = (iconName) => {
    const icon = iconStore.getAppIcon(iconName);
    return icon
};

const getWorkspaceLabel = (workspaceName) => {
  if (workspaceName === 'Project') return t('components.workspaceTabs.project');
  if (workspaceName === 'My Tasks') return t('components.workspaceTabs.myTasks');
  return workspaceName;
};

const refreshWorkspace = () => emitter.emit('refresh-browser', {
  hardRefresh: true
});

const isActiveTab = (workspace) => {
  return stage.activeStage === 'browser' && activeWorkspace.value === workspace.name
};

const isActiveDocument = (document) => (
  stage.activeStage === 'codeEditor' && codeEditor.activePath === document.path
);

const showDirtyCloseMenu = (event, document) => menu.showCodeEditorMenu(event, [
  {
    id: 'save-close',
    label: 'Save and Close',
    icon: 'circle-check',
    action: async () => {
      await codeEditor.saveDocument(document.path);
      codeEditor.closeDocument(document.path);
    },
  },
  {
    id: 'discard-close',
    label: 'Discard and Close',
    icon: 'close',
    action: () => {
      document.dirty = false;
      codeEditor.closeDocument(document.path);
    },
  },
], { anchor: true, position: 'bottom' });

const activeTabIndex = ref(0)
const draggedTabIndex = ref(null)
const mouseOffset = ref({ x: 0, y: 0 })
const dragPosition = ref({ x: 0, y: 0 })
const tabRects = ref([]);
const indicatorStyle = ref({ opacity: 0 });
const isIndicatorReady = ref(false);
const isIndicatorTeleporting = ref(false);
const tabBar = ref(null);
const selectionIndicator = ref(null);
const workspaceTabElements = ref([]);

const DISTANT_TAB_THRESHOLD = 1;
const MILLISECONDS_PER_SECOND = 1000;

let resizeObserver = null;
let indicatorNavigationId = 0;
let visibleIndicatorIndex = null;
let skipNextIndicatorTransition = false;

const parseTransitionTime = (value) => {
  const duration = Number.parseFloat(value);
  if (Number.isNaN(duration)) return 0;
  return value.trim().endsWith('ms') ? duration : duration * MILLISECONDS_PER_SECOND;
};

const getIndicatorTransitionDuration = () => {
  if (!selectionIndicator.value) return 0;

  const styles = window.getComputedStyle(selectionIndicator.value);
  const durations = styles.transitionDuration.split(',').map(parseTransitionTime);
  return Math.max(0, ...durations);
};

const waitForAnimationFrame = () => {
  return new Promise((resolve) => {
    window.requestAnimationFrame(resolve);
  });
};

const updateSelectionIndicator = () => {
  if (!tabBar.value) return;

  const activeKey = stage.activeStage === 'codeEditor' ? codeEditor.activePath : activeWorkspace.value;
  const tabElements = Array.from(tabBar.value.querySelectorAll('.tab'));
  const selectedElement = tabElements.find((element) => {
    return element.dataset.tabKey === activeKey || element.dataset.workspaceName === activeKey;
  });

  if (!selectedElement) {
    indicatorStyle.value = { opacity: 0 };
    visibleIndicatorIndex = null;
    return;
  }

  const tabBarBounds = tabBar.value.getBoundingClientRect();
  const selectedBounds = selectedElement.getBoundingClientRect();

  indicatorStyle.value = {
    width: `${selectedBounds.width}px`,
    height: `${selectedBounds.height}px`,
    opacity: 1,
    transform: `translate3d(${selectedBounds.left - tabBarBounds.left}px, ${selectedBounds.top - tabBarBounds.top}px, 0)`,
  };
  visibleIndicatorIndex = tabElements.indexOf(selectedElement);
};

const scheduleSelectionIndicatorUpdate = async () => {
  await nextTick();
  updateSelectionIndicator();
};

const transitionSelectionIndicator = async () => {
  if (skipNextIndicatorTransition) {
    skipNextIndicatorTransition = false;
    isIndicatorTeleporting.value = true;
    await scheduleSelectionIndicatorUpdate();
    await waitForAnimationFrame();
    isIndicatorTeleporting.value = false;
    return;
  }
  const navigationId = ++indicatorNavigationId;
  isIndicatorTeleporting.value = false;
  await nextTick();
  if (navigationId !== indicatorNavigationId) return;

  const activeKey = stage.activeStage === 'codeEditor' ? codeEditor.activePath : activeWorkspace.value;
  const tabElements = Array.from(tabBar.value.querySelectorAll('.tab'));
  const targetIndex = tabElements.findIndex((element) => (
    element.dataset.tabKey === activeKey || element.dataset.workspaceName === activeKey
  ));
  const tabDistance = Math.abs(targetIndex - visibleIndicatorIndex);

  if (visibleIndicatorIndex === null || targetIndex < 0 || getIndicatorTransitionDuration() === 0) {
    updateSelectionIndicator();
    return;
  }

  if (tabDistance > DISTANT_TAB_THRESHOLD) {
    isIndicatorTeleporting.value = true;
    await nextTick();
    updateSelectionIndicator();
    await waitForAnimationFrame();
    isIndicatorTeleporting.value = false;
    return;
  }

  updateSelectionIndicator();
};


const setWorkspace = async (workspaceName) => {
  // Do nothing if already on the workspace being set
  if (commonStore.activeWorkspace === workspaceName && stage.activeStage === 'browser') {
    return;
  }
  const browserIsActive = stage.activeStage === 'browser';
  if (workspaceName === 'Project') {
    setDefaultWorkspace();
    stage.setStageVisibility('browser', true);
    if (!browserIsActive) await nextTick();
    refreshWorkspace();
    return
  }
  const workspace = commonStore.workspaces.find((item) => item.name === workspaceName);
  
  // Restore collection view if workspace has a saved collection
  if (workspace.collection) {
    commonStore.navigatorMode = true;
    collectionStore.navigatedCollection = workspace.collection;
  } else {
    commonStore.navigatorMode = false;
    collectionStore.navigatedCollection = null;
  }
  
  commonStore.setActiveWorkspace(workspace);
  stage.setStageVisibility('browser', true);
  if (!browserIsActive) await nextTick();
  refreshWorkspace();
};

const deleteWorkspace = async (workspaceName) => {
  const allWorkspaces = commonStore.workspaces;
  const workspace = commonStore.workspaces.find((item) => item.name === workspaceName);
  const workspaceIndex = allWorkspaces.indexOf(workspace);
  const newWorkspaceIndex = workspaceIndex - 1;
  const newWorkspaceName = allWorkspaces[newWorkspaceIndex].name;
  await SettingsService.RemoveProjectWorkspace(projectStore.getActiveProject.id, workspaceName);
  commonStore.workspaces = commonStore.workspaces.filter((item) => item !== workspace);
  if (activeWorkspace.value === workspaceName) {
    setWorkspace(newWorkspaceName);
  }
};

const setDefaultWorkspace = () => {
  commonStore.activeWorkspace = 'Project';
  commonStore.resetFilters();
  commonStore.snapshotWorkspace();
  commonStore.navigatorMode = false;
  collectionStore.navigatedCollection = null;
};

// Resets the active workspace filters back to the saved snapshot.
const resetWorkspace = () => {
  const workspaceName = commonStore.activeWorkspace;
  if (workspaceName === 'Project') {
    setDefaultWorkspace();
    refreshWorkspace();
    return;
  }
  const workspace = commonStore.workspaces.find((item) => item.name === workspaceName);
  if (workspace) {
    if (workspace.collection) {
      commonStore.navigatorMode = true;
      collectionStore.navigatedCollection = workspace.collection;
    } else {
      commonStore.navigatorMode = false;
      collectionStore.navigatedCollection = null;
    }
    commonStore.setActiveWorkspace(workspace);
    refreshWorkspace();
  }
};

// Saves the current filter state over the active custom workspace.
const saveOverWorkspace = async () => {
  const workspaceName = commonStore.activeWorkspace;
  const workspace = commonStore.workspaces.find((item) => item.name === workspaceName);
  if (!workspace) return;

  let collectionData = null;
  if (collectionStore.navigatedCollection) {
    collectionData = { ...collectionStore.navigatedCollection };
    delete collectionData.preview;
  }

  const updatedWorkspace = {
    name: workspaceName,
    filters: {
      assetFilters: JSON.parse(JSON.stringify(commonStore.assetFilters)),
      collectionFilters: JSON.parse(JSON.stringify(commonStore.collectionFilters)),
      resourceFilters: JSON.parse(JSON.stringify(commonStore.resourceFilters)),
      showCollections: commonStore.showCollections,
      showAssets: commonStore.showAssets,
      onlyAssets: commonStore.onlyAssets,
      onlyCollections: commonStore.onlyCollections,
      showTasks: commonStore.showTasks,
      showResources: commonStore.showResources,
      showChildCollections: commonStore.showChildCollections,
      showChildAssets: commonStore.showChildAssets,
      showChildResources: commonStore.showChildResources,
      showDependencies: commonStore.showDependencies,
      useDeep: commonStore.useDeep,
      hasAssignees: commonStore.hasAssignees,
      noAssignees: commonStore.noAssignees,
    },
    workspaceSearchQuery: commonStore.viewSearchQuery,
    collection: collectionData,
    viewMode: commonStore.viewMode,
  };

  const index = commonStore.workspaces.indexOf(workspace);
  commonStore.workspaces[index] = updatedWorkspace;
  commonStore.snapshotWorkspace();
  await SettingsService.UpdateProjectWorkspace(projectStore.getActiveProject.id, workspaceName, updatedWorkspace);
};

// Cache initial tab positions
const updateTabRects = () => {
  const tabElements = document.querySelectorAll('.tab')
  tabRects.value = Array.from(tabElements).map(tab => {
    const rect = tab.getBoundingClientRect()
    return {
      left: rect.left,
      width: rect.width
    }
  })
}

watch(workspaceTabs, scheduleSelectionIndicatorUpdate, { deep: true });
watch(
  () => [workspaceTabs.value.length, codeEditor.documents.length],
  () => {
    skipNextIndicatorTransition = true;
    isIndicatorTeleporting.value = true;
    scheduleSelectionIndicatorUpdate().then(async () => {
      await waitForAnimationFrame();
      isIndicatorTeleporting.value = false;
    });
  },
  { flush: 'sync' },
);
watch(
  () => [stage.activeStage, activeWorkspace.value, codeEditor.activePath],
  transitionSelectionIndicator,
);
watch(
  () => projectStore.activeProject?.id,
  () => codeEditor.switchProject(projectStore.activeProject),
  { immediate: true },
);

onMounted(async () => {
  updateTabRects()
  window.addEventListener('resize', updateTabRects);

  await scheduleSelectionIndicatorUpdate();

  requestAnimationFrame(() => {
    isIndicatorReady.value = true;
  });

  resizeObserver = new ResizeObserver(updateSelectionIndicator);
  resizeObserver.observe(tabBar.value);
})

onUnmounted(() => {
  indicatorNavigationId += 1;
  window.removeEventListener('resize', updateTabRects)
  resizeObserver?.disconnect();
});

const addWorkspace = () => {
  if (!withinLimits.value) return
  modals.setModalVisibility('addWorkspaceModal', true)
};

const startDrag = (event, index) => {
  return
  if (event.button !== 0) return

  const tabElement = event.currentTarget
  const tabRect = tabElement.getBoundingClientRect()

  // Calculate offset from the cursor to the tab's left edge
  mouseOffset.value = {
    x: event.clientX - tabRect.left,
    y: event.clientY - tabRect.top
  }

  draggedTabIndex.value = index
  dragPosition.value = {
    x: event.clientX - mouseOffset.value.x,
    y: tabRect.top
  }

  updateTabRects()

  window.addEventListener('mousemove', handleDrag)
  window.addEventListener('mouseup', stopDrag)

  event.preventDefault()
}

const handleDrag = (event) => {
  if (draggedTabIndex.value === null) return

  // Update position to keep tab anchored to cursor
  dragPosition.value = {
    x: event.clientX - mouseOffset.value.x,
    y: dragPosition.value.y
  }

  // Find the tab position where we should move
  const draggedTabWidth = tabRects.value[draggedTabIndex.value].width
  const dragCenterX = event.clientX

  let newIndex = draggedTabIndex.value

  tabRects.value.forEach((rect, index) => {
    if (index === draggedTabIndex.value) return

    const tabCenter = rect.left + rect.width / 2

    if (index < draggedTabIndex.value && dragCenterX < tabCenter) {
      newIndex = index
    } else if (index > draggedTabIndex.value && dragCenterX > tabCenter) {
      newIndex = index
    }
  })

  if (newIndex !== draggedTabIndex.value) {
    // Reorder tabs
    const tabsCopy = [...tabs.value]
    const [draggedTab] = tabsCopy.splice(draggedTabIndex.value, 1)
    tabsCopy.splice(newIndex, 0, draggedTab)
    tabs.value = tabsCopy

    if (activeTabIndex.value === draggedTabIndex.value) {
      activeTabIndex.value = newIndex
    }
    draggedTabIndex.value = newIndex

    // Update cached positions after reordering
    setTimeout(updateTabRects, 0)
  }
}

const stopDrag = () => {
  draggedTabIndex.value = null
  window.removeEventListener('mousemove', handleDrag)
  window.removeEventListener('mouseup', stopDrag)
  updateTabRects()
}

const getTabStyle = (index) => {
  if (draggedTabIndex.value === index) {
    return {
      position: 'fixed',
      left: `${dragPosition.value.x}px`,
      top: `${dragPosition.value.y}px`,
      width: `${tabRects.value[index]?.width}px`,
      zIndex: 1000,
    }
  }
  return {}
}
</script>

<style scoped>
@import "@/assets/desktop.css";

.tabs-container {
  width: 100%;
  height: 100%;
  overflow: hidden;
}

.tab-bar {
  display: flex;
  /* padding: 0 .5rem; */
  gap: 6px;
  padding-right:20px;
  height: 100%;
  box-sizing: border-box;
  position: relative;
  /* align-items: flex-end; */
  /* background-color: crimson; */
  align-items: center;
  overflow-x: auto;
  scrollbar-width: none;
}

.source-tab.preview .tab-title {
  font-style: italic;
}

.code-file-icon {
  flex: 0 0 auto;
  width: 16px;
  height: 16px;
  margin-right: .5rem;
}

.document-dirty,
.document-close {
  position: absolute;
  right: .4rem;
  opacity: 0;
}

.source-tab:hover .document-close,
.source-tab.active .document-close,
.source-tab .document-dirty {
  opacity: 1;
}

.selection-indicator {
  position: absolute;
  top: 0;
  left: 0;
  border-radius: var(--large-radius);
  background-color: var(--surface-3);
  pointer-events: none;
  opacity: 0;
}

.selection-indicator-ready {
  transition:
    transform var(--motion-duration-layout) ease-out,
    width var(--motion-duration-layout) ease-out,
    height var(--motion-duration-layout) ease-out,
    opacity var(--motion-duration-layout) ease-out;
}

.selection-indicator-teleporting {
  transition: none;
}

.tab {
  color: var(--text);
  display: flex;
  align-items: center;
  flex: 0 1 200px;
  width: 200px;
  min-width: 120px;
  max-width: 200px;
  height: 32px;
  /* height: 100%; */
  box-sizing: border-box;
  user-select: none;
  position: relative;
  z-index: 1;
  opacity: .4;
}

.tab::after {
  content: "";
  position: absolute;
  right: -4px;
  width: 1px;
  height: 16px;
  background-color: var(--surface-4);
}

.tab:hover::after,
.tab.active::after,
.tab:has(+ .tab:hover)::after,
.tab:has(+ .tab.active)::after {
  background-color: transparent;
}

.source-tab-first::before {
  content: "";
  position: absolute;
  left: -4px;
  width: 1px;
  height: 18px;
  background-color: var(--surface-4);
}

.source-tab-first:hover::before,
.source-tab-first.active::before {
  background-color: transparent;
}

.tab:hover {
  color: var(--text);
  background: var(--selected-soft);
  border-radius: var(--large-radius);
  border: 0px;
  opacity: 1;
}

.workspace-tab-meta {
  display: flex;
  width: 100%;
  box-sizing: border-box;
  height: 100%;
  position: absolute;
  z-index: 1;
  padding: .2rem .5rem;
  padding-left: 1rem;
  align-items: center;
  justify-content: space-between;
  min-width: 0;
  left: -50%;
  transform: translateX(50%);

}

.tab.active {
  color: var(--text);
  border-bottom: none;
  /* border-radius: 16px 16px 0px 0px; */
  border-radius: var(--large-radius);
  position: relative;
  background-color: transparent;
  opacity: 1;
}

.tab.active::before {
  /* content: "";
  position: absolute;
  background-color: transparent;
  left: -50px;
  bottom: 0px;
  height: 25px;
  width: 50px;
  border-bottom-right-radius: 16px;
  box-shadow: 25px 0 0 0 var(--surface-3); */
}

.tab.active::after {
  /* content: "";
  position: absolute;
  background-color: transparent;
  right: -50px;
  bottom: 0px;
  height: 25px;
  width: 50px;
  border-bottom-left-radius: 16px;
  box-shadow: -25px 0 0 0 var(--surface-3); */
}

.tab.dragging {
  cursor: grab;
  opacity: 0.9;
  cursor: grabbing;
  position: fixed;
  pointer-events: none;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
}

.tab-spacer {
  width: 4px;
  height: 30px;
  background-color: rgb(255, 255, 255);
}


.tab-favicon {
  width: 16px;
  height: 16px;
  margin-right: 8px;
  pointer-events: none;
}

.tab-title {
  flex: 1;
  min-width: 0;
  padding-right: 1.5rem;
  font-size: 14px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  pointer-events: none;
}

.workspace-tab-button {
  width: 24px;
  height: 24px;
  border: none;
  background: transparent;
  border-radius: 50%;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 18px;
  opacity: 0.3;
  color: var(--text);
  color: black;
}

.workspace-tab-button:hover {
  background: rgba(0, 0, 0, 0.1);
  opacity: 1;
}

.workspace-tab-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.workspace-hover-button {
  opacity: 0;
  pointer-events: none;
}

.tab:hover .workspace-hover-button {
  opacity: 0.3;
  pointer-events: auto;
}

.tab:hover .workspace-hover-button:hover {
  opacity: 1;
}


.workspace-tab-button-disabled:hover {
  opacity: 0.3;
}

.new-tab-btn {
  width: 28px;
  height: 28px;
  border: none;
  background: transparent;
  border-radius: 50%;
  margin-left: 4px;
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 20px;
  flex-shrink: 0;
  color: var(--text);
  opacity: 0.5;
}

.new-tab-btn:hover {
  background: rgba(0, 0, 0, 0.1);
  opacity: 1;
}

.tab-content {
  padding: 16px;
}

.tab-list-move {
  transition: transform var(--motion-duration-layout) ease;
}

.tab:hover .dirty-indicator {
  display: none;
}
</style>




