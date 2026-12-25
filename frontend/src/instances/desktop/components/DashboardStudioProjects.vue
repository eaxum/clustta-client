<template>
  <section class="studio-preview-root">
    <div class="studio-preview-bar">
      <div class="studio-preview-left">
        <div v-if="hasMultiSelection" class="studio-preview-actions bulk-action-menu">
          <ActionButton
            :icon="getAppIcon('close')"
            :showLabel="true"
            :label="$t('stages.projectsSelected', { count: selectedCount })"
            v-tooltip="$t('common.cancel')"
            :buttonFunction="clearProjectSelection"
          />
          <ActionButton
            v-if="canBulkPin"
            :isDisabled="operationsActive"
            :icon="getAppIcon('pin')"
            :showLabel="true"
            :label="$t('menus.pinProjects')"
            v-tooltip="$t('menus.pinProjects')"
            :buttonFunction="bulkPin"
          />
          <ActionButton
            v-if="canBulkUnpin"
            :isDisabled="operationsActive"
            :icon="getAppIcon('unpin')"
            :showLabel="true"
            :label="$t('menus.unpinProjects')"
            v-tooltip="$t('menus.unpinProjects')"
            :buttonFunction="bulkUnpin"
          />
          <ActionButton
            v-if="canBulkArchive"
            :isDisabled="operationsActive"
            :icon="getAppIcon('archive')"
            :showLabel="true"
            :label="$t('menus.archiveProjects')"
            v-tooltip="$t('menus.archiveProjects')"
            :buttonFunction="bulkArchive"
          />
          <ActionButton
            v-if="canBulkUnarchive"
            :isDisabled="operationsActive"
            :icon="getAppIcon('unarchive')"
            :showLabel="true"
            :label="$t('menus.unarchiveProjects')"
            v-tooltip="$t('menus.unarchiveProjects')"
            :buttonFunction="bulkUnarchive"
          />
          <ActionButton
            v-if="canBulkRemove"
            :isDisabled="operationsActive"
            :icon="getAppIcon('minus-circle')"
            :showLabel="true"
            :label="$t('menus.removeProjects')"
            v-tooltip="$t('menus.removeProjects')"
            :buttonFunction="bulkRemove"
          />
        </div>
        <div v-else class="studio-preview-actions">
          <ActionButton
            v-if="studio.hosting_mode !== 'shared_personal'"
            :isDisabled="!studioStore.isStudioAdmin || operationsActive || studioInactive"
            :icon="getAppIcon('briefcase-plus')"
            :ariaLabel="$t('stages.newProject')"
            v-tooltip="studioInactive ? $t('notifications.studioInactive') : $t('stages.newProject')"
            :buttonFunction="createProject"
          />
          <ActionButton
            v-if="studio.name === 'Personal'"
            :isDisabled="operationsActive"
            :icon="getAppIcon('data-download')"
            :ariaLabel="$t('stages.importProject')"
            v-tooltip="$t('stages.importProject')"
            :buttonFunction="importProject"
          />
          <ActionButton
            v-else-if="studio.hosting_mode !== 'shared_personal'"
            :isDisabled="!studioStore.isStudioAdmin || operationsActive || studioInactive"
            :icon="getAppIcon('data-download')"
            :ariaLabel="$t('stages.uploadProject')"
            v-tooltip="studioInactive ? $t('notifications.studioInactive') : $t('stages.uploadProject')"
            :buttonFunction="uploadProject"
          />
          <ActionButton
            :isDisabled="operationsActive"
            :icon="getAppIcon(projectStore.projectListingError ? 'cloud-error' : 'refresh')"
            :ariaLabel="$t('common.refresh')"
            v-tooltip="refreshTooltip"
            :buttonFunction="refresh"
          />
        </div>
      </div>

      <div class="studio-preview-right">
        <ActionButton
          :icon="getAppIcon('four-squares')"
          :isActive="cardView"
          :isDisabled="operationsActive"
          :ariaLabel="$t('stages.cards')"
          v-tooltip="$t('stages.cards')"
          :buttonFunction="() => setCardView(true)"
        />
        <ActionButton
          :icon="getAppIcon('list')"
          :isActive="!cardView"
          :isDisabled="operationsActive"
          :ariaLabel="$t('stages.list')"
          v-tooltip="$t('stages.list')"
          :buttonFunction="() => setCardView(false)"
        />
        <span class="studio-bar-divider" aria-hidden="true"></span>
        <ActionButton
          :icon="getAppIcon('close')"
          :ariaLabel="$t('common.close')"
          v-tooltip="$t('common.close')"
          :buttonFunction="() => emit('close')"
        />
      </div>
    </div>

    <div class="studio-preview-body">
      <ProjectListSkeleton v-if="!projectStore.projectsLoaded" :cardView="cardView" />

      <div
        v-else-if="openProjects.length || closedProjects.length || (showUntracked && untrackedProjects.length)"
        ref="scrollContainer"
        class="studio-project-list-container app-scrollbar"
        @scroll="menu.disableAllMenus"
      >
        <div
          v-if="openProjects.length"
          class="dashboard-project-list"
          :class="{ 'dashboard-project-list-cards': cardView }"
        >
          <ProjectItem
            v-for="(project, index) in pinnedProjects"
            :key="project.id"
            class="project-item"
            :project="project"
            :index="index"
            :cardView="cardView"
            :allTrackedProjects="allTrackedProjects"
          />
          <ProjectItem
            v-for="(project, index) in unpinnedProjects"
            :key="project.id"
            class="project-item"
            :project="project"
            :index="index"
            :cardView="cardView"
            :allTrackedProjects="allTrackedProjects"
          />
          <ProjectItem
            v-for="(project, index) in undownloadedProjects"
            :key="project.id"
            class="project-item"
            :project="project"
            :index="index"
            :cardView="cardView"
            :allTrackedProjects="allTrackedProjects"
          />
        </div>

        <div v-if="closedProjects.length" ref="closedDivider" class="project-list-divider">
          <TabButton
            :icon="closedProjectsVisible ? '/icons/chevron_up_white_slim.svg' : '/icons/chevron_down_white_slim.svg'"
            :label="closedProjectsVisible ? $t('stages.hideArchivedProjects') : $t('stages.showArchivedProjects')"
            :smallIcons="true"
            :showLabel="true"
            @click="toggleExpandClosedProjects"
          />
          <div class="menu-divider"></div>
        </div>

        <div
          v-if="closedProjects.length && closedProjectsVisible"
          class="dashboard-project-list"
          :class="{ 'dashboard-project-list-cards': cardView }"
        >
          <ProjectItem
            v-for="(project, index) in closedProjects"
            :key="project.id"
            class="project-item"
            :project="project"
            :index="index"
            :cardView="cardView"
            :allTrackedProjects="allTrackedProjects"
          />
        </div>

        <div v-if="showUntracked && untrackedProjects.length" ref="untrackedDivider" class="project-list-divider">
          <TabButton
            :icon="untrackedProjectsVisible ? '/icons/chevron_up_white_slim.svg' : '/icons/chevron_down_white_slim.svg'"
            :label="untrackedProjectsVisible ? $t('stages.collapseUntrackedProjects') : $t('stages.expandUntrackedProjects')"
            :smallIcons="true"
            :showLabel="true"
            @click="toggleExpandUntrackedProjects"
          />
          <div class="menu-divider"></div>
        </div>

        <div
          v-if="showUntracked && untrackedProjects.length && untrackedProjectsVisible"
          class="dashboard-project-list"
          :class="{ 'dashboard-project-list-cards': cardView }"
        >
          <ProjectItem
            v-for="(project, index) in untrackedProjects"
            :key="project.id"
            class="project-item"
            :project="project"
            :index="index"
            :cardView="cardView"
          />
        </div>
      </div>

      <PageState
        v-else
        :message="emptyMessage"
        illustration="/page-states/project.png"
        :secondaryIcon="studioStore.isStudioAdmin ? getAppIcon('plus-circle') : ''"
        :secondaryActionMessage="studioStore.isStudioAdmin ? $t('stages.createNewProject') : ''"
        :secondaryActionFunction="createProject"
      />
    </div>
  </section>
</template>

<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { SettingsService } from '@/services';
import { useProjectBulkActions } from '@/composables/useProjectBulkActions';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import ProjectItem from '@/instances/desktop/blocks/ProjectItem.vue';
import ProjectListSkeleton from '@/instances/desktop/components/ProjectListSkeleton.vue';
import TabButton from '@/instances/desktop/components/TabButton.vue';
import PageState from '@/instances/common/components/PageState.vue';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useEntitlementStore } from '@/stores/entitlements';
import { useIconStore } from '@/stores/icons';
import { useMenu } from '@/stores/menu';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useStudioStore } from '@/stores/studio';

const props = defineProps({
  studio: { type: Object, required: true },
});

const emit = defineEmits(['close']);

const { t } = useI18n();
const entitlementStore = useEntitlementStore();
const iconStore = useIconStore();
const menu = useMenu();
const modals = useDesktopModalStore();
const projectStore = useProjectStore();
const stage = useStageStore();
const studioStore = useStudioStore();
const {
  selectedCount,
  hasMultiSelection,
  canBulkPin,
  canBulkUnpin,
  canBulkArchive,
  canBulkUnarchive,
  canBulkRemove,
  clearProjectSelection,
  bulkPin,
  bulkUnpin,
  bulkArchive,
  bulkUnarchive,
  bulkRemove,
} = useProjectBulkActions();

const scrollContainer = ref(null);
const closedDivider = ref(null);
const untrackedDivider = ref(null);
const closedProjectsVisible = ref(false);
const untrackedProjectsVisible = ref(true);

const getAppIcon = (iconName) => iconStore.getAppIcon(iconName);

const cardView = computed(() => projectStore.isProjectGridView);
const operationsActive = computed(() => (
  stage.operationActive || Boolean(modals.activeModal) || Boolean(menu.activeMenu) || !projectStore.projectsLoaded
));
const studioInactive = computed(() => !entitlementStore.isStudioActive);
const showUntracked = computed(() => props.studio?.name === 'Personal' && projectStore.showUntrackedProjects);

const refreshTooltip = computed(() => {
  const rawError = projectStore.projectListingError;
  if (!rawError) return t('common.refresh');
  const message = rawError.toLowerCase();
  if (['http 401', 'http 403', 'unauthorized', 'forbidden'].some((term) => message.includes(term))) {
    return t('stages.refreshProjectsAuth');
  }
  if ([
    'no such host',
    'dial tcp',
    'connection refused',
    'timeout',
    'deadline exceeded',
    'network is unreachable',
    'studio url is unavailable',
    'failed to fetch',
  ].some((term) => message.includes(term))) {
    return t('stages.refreshProjectsOffline');
  }
  return t('stages.refreshProjectsError');
});

const projects = computed(() => projectStore.getProjects || []);
const trackedProjects = computed(() => projects.value.filter((project) => project.is_tracked !== false));
const untrackedProjects = computed(() => projects.value.filter((project) => project.is_tracked === false));
const openProjects = computed(() => trackedProjects.value.filter((project) => !project.is_closed));
const downloadedProjects = computed(() => openProjects.value.filter((project) => project.is_downloaded));
const pinnedProjects = computed(() => (
  downloadedProjects.value.filter((project) => projectStore.pinnedProjects?.includes(project.id))
));
const unpinnedProjects = computed(() => (
  downloadedProjects.value.filter((project) => !projectStore.pinnedProjects?.includes(project.id))
));
const undownloadedProjects = computed(() => openProjects.value.filter((project) => !project.is_downloaded));
const closedProjects = computed(() => trackedProjects.value.filter((project) => project.is_closed));

const allTrackedProjects = computed(() => [
  ...pinnedProjects.value,
  ...unpinnedProjects.value,
  ...(closedProjectsVisible.value ? closedProjects.value : []),
]);

const emptyMessage = computed(() => (
  studioStore.isStudioAdmin ? t('stages.noProjects') : t('stages.noProjectAccess')
));

const createProject = () => {
  if (!studioStore.isStudioAdmin || operationsActive.value || studioInactive.value) return;
  modals.setModalVisibility('addProjectModal', true);
};

const importProject = () => {
  if (operationsActive.value) return;
  modals.setModalVisibility('importProjectModal', true);
};

const uploadProject = () => {
  if (!studioStore.isStudioAdmin || operationsActive.value || studioInactive.value) return;
  modals.setModalVisibility('uploadProjectModal', true);
};

const refresh = async () => {
  if (operationsActive.value) return;
  await projectStore.loadProjects();
};

const setCardView = async (nextCardView) => {
  if (projectStore.isProjectGridView === nextCardView) return;
  await SettingsService.ToggleProjectGridView();
  projectStore.isProjectGridView = nextCardView;
};

const toggleExpandClosedProjects = () => {
  const target = closedProjectsVisible.value ? scrollContainer.value : closedDivider.value;
  closedProjectsVisible.value = !closedProjectsVisible.value;
  nextTick(() => target?.scrollIntoView({ behavior: 'smooth', block: 'start' }));
};

const toggleExpandUntrackedProjects = () => {
  const target = untrackedProjectsVisible.value ? scrollContainer.value : untrackedDivider.value;
  untrackedProjectsVisible.value = !untrackedProjectsVisible.value;
  nextTick(() => target?.scrollIntoView({ behavior: 'smooth', block: 'start' }));
};

const handleKeydown = (event) => {
  if (event.key !== 'Escape') return;
  if (modals.activeModal || menu.activeMenu) return;
  if (projectStore.markedProjectIds.length > 0) {
    projectStore.clearProjectSelection();
    return;
  }
  emit('close');
};

watch(() => props.studio?.id || props.studio?.name, () => {
  closedProjectsVisible.value = false;
  projectStore.clearProjectSelection();
});

onMounted(() => {
  document.addEventListener('keydown', handleKeydown);
});

onBeforeUnmount(() => {
  projectStore.clearProjectSelection();
  document.removeEventListener('keydown', handleKeydown);
});
</script>

<style scoped>
.studio-preview-root {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: .65rem;
  overflow: hidden;
}

.studio-preview-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .75rem;
  padding: .35rem .55rem;
  background-color: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: var(--normal-radius);
  flex-shrink: 0;
  box-sizing: border-box;
}

.studio-preview-left,
.studio-preview-right,
.studio-preview-actions {
  display: flex;
  align-items: center;
  gap: .4rem;
  min-width: 0;
}

.studio-bar-divider {
  width: 1px;
  height: 18px;
  background-color: var(--border-strong);
  flex-shrink: 0;
  margin: 0 .15rem;
}

.studio-preview-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background-color: var(--surface-1);
  border-radius: var(--very-large-radius);
  padding: .4rem;
  box-sizing: border-box;
}

.studio-project-list-container {
  flex: 1;
  min-height: 0;
  overflow-x: hidden;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: .4rem;
  padding: .4rem;
  box-sizing: border-box;
}

.dashboard-project-list {
  box-sizing: border-box;
  height: max-content;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
  width: 100%;
}

.dashboard-project-list-cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 10px;
  width: 100%;
}

.dashboard-project-list :deep(.project-item-root),
.dashboard-project-list :deep(.project-item-root-cards) {
  min-width: 0;
}

.project-item {
  opacity: 0;
  animation: fadeIn .2s ease-in-out forwards;
}

@keyframes fadeIn {
  from {
    opacity: 0;
  }

  to {
    opacity: 1;
  }
}

.project-list-divider {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  padding: 1rem 0;
  box-sizing: border-box;
}
</style>
