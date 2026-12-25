<template>
  <div class="dashboard-stage-root absolute-pane">
    <div class="dashboard-shell">
      <header class="dashboard-header">
        <DashboardHeaderWidget :studio="previewStudio" />
        <div class="header-actions">
          <ActionButton
            v-if="canDiscoverTalent"
            :icon="getAppIcon('person-search')"
            :ariaLabel="$t('dashboard.openDiscover')"
            v-tooltip="$t('dashboard.openDiscover')"
            :buttonFunction="() => stage.setStageVisibility('discover', true)"
          />
          <ActionButton
            v-if="!previewStudio"
            :icon="getAppIcon('refresh')"
            :isDisabled="dashboardStore.loading"
            :ariaLabel="$t('dashboard.refresh')"
            v-tooltip="$t('dashboard.refresh')"
            :buttonFunction="() => dashboardStore.refreshAll()"
          />
        </div>
      </header>

      <div v-if="platformStore.isDesktop" class="dashboard-search-bar">
        <SearchBar ref="powerSearchBar" v-model="powerSearchQuery" :placeholder="powerSearchPlaceholder" :isLoading="searchLoading" size="large" :showSearchIcon="true" />
      </div>
      <div v-if="searchActive" class="dashboard-search-results app-scrollbar">
        <PowerSearchResults
          :heading="$t('powerSearch.results')"
          :results="searchResults"
          :loading="searchLoading"
          :incomplete="searchIncomplete"
          :hasMore="searchHasMore"
          :truncated="searchTruncated"
          :error="searchError"
          @load-more="loadMoreSearch"
          @retry="retrySearch"
        />
      </div>
      <DashboardStudioProjects
        v-else-if="previewStudio"
        :studio="previewStudio"
        @close="dashboardStore.closeStudioPreview()"
      />
      <div v-else ref="workspace" class="dashboard-workspace" :style="workspaceStyle" @keydown.esc="expandedCard = ''">
        <DashboardCard class="jump-card" :title="$t('components.projectList.recentProjects')" :expandable="false" :inert="Boolean(expandedCard)">
          <div v-if="!visibleRecentProjects.length" class="empty-state project-empty">{{ $t('dashboard.emptyRecentProjects') }}</div>
          <div v-else class="recent-project-grid">
            <button v-for="project in visibleRecentProjects" :key="`${project.studio_id || project.studio_name}:${project.id}`"
              type="button" class="recent-project-card" :aria-label="project.name" v-tooltip="project.name"
              @click="openDashboardProject(project)">
              <DashboardProjectIcon :icon="project.icon" :preview="getRecentProjectPreview(project)" />
              <div class="project-meta">
                <strong>{{ project.name }}</strong>
                <span>{{ project.studio_name }}<template v-if="project.opened_at"> - {{ formatRelativeTime(project.opened_at) }}</template></span>
              </div>
              <img class="small-icons recent-project-arrow" :src="getAppIcon('short-arrow-right-up')" alt="" aria-hidden="true" />
            </button>
          </div>
        </DashboardCard>
        <div ref="middle" class="dashboard-middle">
          <DashboardCard :expanded="expandedCard === 'files'" :inert="Boolean(expandedCard && expandedCard !== 'files')" @toggle-expand="toggleCard('files')">
            <template #heading>
              <PaneHeaderTabs :dataTypes="itemFilterTabs" :selectedTab="activeItemTab" :fullWidth="true" :compactBelow="DASHBOARD_COMPACT_TAB_WIDTH"
                @filter="(tabId) => activeItemTab = tabId" />
            </template>
            <template #actions>
              <ActionButton v-if="activeItemTab !== 'starred' && dashboardStore.recentFiles.length"
                :icon="getAppIcon('close')" :ariaLabel="$t('dashboard.clearAllRecents')" v-tooltip="$t('dashboard.clearAllRecents')"
                :buttonFunction="() => dashboardStore.clearRecentFiles()" />
            </template>
            <div v-if="filteredQuickItems.length === 0" class="card-empty-state">
              <PageState
                :message="emptyQuickItemsMessage"
                :prompt="emptyQuickItemsPrompt"
                illustration="/page-states/resources.png"
              />
            </div>

            <div v-else class="asset-style-list app-scrollbar">
              <DashboardListItem
                v-for="item in filteredQuickItems"
                :key="item.entryKey"
                :interactive="true"
                @dblclick="handleQuickItemDoubleClick(item)"
                @keydown.enter.self.prevent="handleQuickItemDoubleClick(item)"
              >
                <template #leading>
                  <img
                    class="asset-style-icon"
                    :class="item.item_type === 'collection' ? 'large-icons' : 'no-filter'"
                    :src="getQuickItemIcon(item)"
                    alt=""
                  />
                </template>
                <template #title>{{ displayQuickItemName(item) }}</template>
                <template #meta>
                  <span>{{ item.studio_name || $t('dashboard.personal') }}</span>
                  <span v-if="item.project_name"> / {{ item.project_name }}</span>
                  <span v-if="item.opened_at"> - {{ formatRelativeTime(item.opened_at) }}</span>
                </template>
                <template #actions>
                  <ActionButton
                    :icon="getAppIcon('file-search')"
                    :ariaLabel="item.item_type === 'collection' ? $t('dashboard.goToCollection') : $t('dashboard.goToAsset')"
                    v-tooltip="item.item_type === 'collection' ? $t('dashboard.goToCollection') : $t('dashboard.goToAsset')"
                    :buttonFunction="() => goToQuickItem(item)"
                  />
                  <ActionButton
                    v-if="platformStore.isDesktop && item.local_path"
                    :icon="getAppIcon('folder-arrow-up-right')"
                    :ariaLabel="revealLabel"
                    v-tooltip="revealLabel"
                    :buttonFunction="() => revealQuickItem(item)"
                  />
                  <ActionButton
                    v-if="item.isStarred"
                    :icon="getAppIcon('star')"
                    :isActive="true"
                    :ariaLabel="$t('dashboard.unstar')"
                    v-tooltip="$t('dashboard.unstar')"
                    :buttonFunction="() => dashboardStore.removeStarredItem(item.id, item.project_id)"
                  />
                  <ActionButton
                    v-if="activeItemTab !== 'starred' && item.isRecent"
                    :icon="getAppIcon('close')"
                    :ariaLabel="$t('dashboard.removeFromRecents')"
                    v-tooltip="$t('dashboard.removeFromRecents')"
                    :buttonFunction="() => dashboardStore.removeRecentFile(item.local_path, item.id)"
                  />
                </template>
              </DashboardListItem>
            </div>
          </DashboardCard>
          <DashboardSplitter :inert="Boolean(expandedCard)" orientation="vertical" :label="$t('dashboard.resizeFiles')" @resize="resizeFiles" />
          <div ref="rightColumn" class="dashboard-right-column" :class="{ 'is-combined': combineActivityCards, 'has-empty-operations': !combineActivityCards && operationsEmpty }">
            <template v-for="panel in rightPanels" :key="panel">
              <DashboardSplitter v-if="panel === 'operations' && !operationsEmpty" :inert="Boolean(expandedCard)" :label="$t('dashboard.resizeActivity')" @resize="resizeActivity" />
              <DashboardCard :title="panel === 'combined' ? undefined : $t(`dashboard.${panel}`)"
                :class="{ 'empty-operations-card': panel === 'operations' && operationsEmpty }"
                :expandable="panel !== 'operations' || !operationsEmpty"
                :expanded="expandedCard === panel" :inert="Boolean(expandedCard && expandedCard !== panel)" @toggle-expand="toggleCard(panel)">
                <template v-if="panel === 'combined'" #heading>
                  <PaneHeaderTabs :dataTypes="rightTabs" :selectedTab="activeRightTab" :fullWidth="true" :compactBelow="DASHBOARD_COMPACT_TAB_WIDTH" @filter="activeRightTab = $event" />
                </template>
                <template #summary>
                  <span v-if="panel === 'activity' && dashboardStore.unreadCount" class="activity-unread-count">{{ $t('dashboard.unreadCount', { count: dashboardStore.unreadCount }) }}</span>
                  <span v-if="rightPanelFilter(panel) === 'operations' && activeOperationsCount" class="card-summary">{{ $t('dashboard.activeOperations', { count: activeOperationsCount }) }}</span>
                </template>
                <template #actions>
                  <ActionButton v-if="rightPanelFilter(panel) !== 'operations' && dashboardStore.unreadCount" :icon="getAppIcon('check-circle')"
                    :ariaLabel="$t('dashboard.markAllRead')" v-tooltip="$t('dashboard.markAllRead')" :allowDeactivate="true" :buttonFunction="() => dashboardStore.markAllNotificationsRead()" />
                  <ActionButton v-if="rightPanelFilter(panel) !== 'activity' && activityStore.finished.length" :icon="getAppIcon('broom')"
                    :ariaLabel="$t('activity.clearFinished')" v-tooltip="$t('activity.clearFinished')" :allowDeactivate="true" :buttonFunction="() => activityStore.clearFinished()" />
                </template>
                <p v-if="rightPanelFilter(panel) !== 'activity' && activityStore.connectionError" class="activity-operation-error" role="alert">{{ activityStore.connectionError }}</p>
                <div v-if="!rightPanelRows[rightPanelFilter(panel)].length" class="empty-state">{{ rightPanelEmptyMessage(panel) }}</div>
                <div v-else class="activity-list">
                  <template v-for="{ key, group, op } in rightPanelRows[rightPanelFilter(panel)]" :key="key">
                    <div v-if="group" class="activity-group dashboard-list-divider">
                      <DashboardListItem
                        class="activity-group-header"
                        :class="{ 'is-expanded': isActivityGroupExpanded(group.key) }"
                        :interactive="true"
                        :divider="false"
                        :aria-expanded="isActivityGroupExpanded(group.key)"
                        @click="toggleActivityGroup(group.key)"
                        @keydown.enter.self.prevent="toggleActivityGroup(group.key)"
                        @keydown.space.self.prevent="toggleActivityGroup(group.key)"
                      >
                        <template #leading>
                          <img class="activity-actor-avatar" :src="actorAvatarUrl(group.actorId, group.actorName)" :alt="group.actorName" />
                        </template>
                        <template #title>
                          <DashboardActivitySummary
                            v-if="!isActivityGroupExpanded(group.key)"
                            v-tooltip="`${group.actorName} ${collapsedGroupPreview(group).summary}`"
                            :actorName="group.actorName"
                            :summary="collapsedGroupPreview(group).summary"
                          />
                          <strong v-else class="activity-actor-name">{{ group.actorName }}</strong>
                        </template>
                        <template #meta>
                          {{ formatActivityMeta(isActivityGroupExpanded(group.key) ? group.latestItem : collapsedGroupPreview(group)) }}
                        </template>
                        <template #status>
                          <span class="activity-group-indicator" aria-hidden="true">
                            <span class="activity-group-count" :class="{ 'is-new': group.hasUnread }">{{ group.items.length }}</span>
                            <img class="small-icons activity-group-chevron" :src="getAppIcon('chevron-right')" alt="" />
                          </span>
                        </template>
                      </DashboardListItem>
                      <div class="activity-group-collapse" :class="{ 'is-expanded': isActivityGroupExpanded(group.key) }" :inert="!isActivityGroupExpanded(group.key)">
                        <div class="activity-group-clip">
                          <div class="activity-group-items">
                            <DashboardListItem
                              v-for="entry in group.items"
                              :key="entry.key"
                              :interactive="Boolean(entry.notification || canNavigateActivity(entry.item))"
                              @click="entry.notification && goToNotification(entry.item)"
                              @dblclick="!entry.notification && canNavigateActivity(entry.item) && goToServerActivity(entry.item)"
                              @keydown.enter.self.prevent="entry.notification ? goToNotification(entry.item) : canNavigateActivity(entry.item) && goToServerActivity(entry.item)"
                            >
                              <template #leading>
                                <div class="activity-icon-badge">
                                  <img class="small-icons" :src="getAppIcon(activityEntryIconName(entry))" alt="" />
                                </div>
                              </template>
                              <template #title>
                                <DashboardActivitySummary v-tooltip="entry.summary" :summary="entry.summary" />
                              </template>
                              <template #meta>{{ formatActivityMeta(entry) }}</template>
                              <template #status>
                                <span v-if="entry.unread" class="activity-unread-dot" aria-hidden="true"></span>
                              </template>
                              <template #actions>
                                <ActionButton
                                  v-if="entry.notification ? parseNotificationActionUrl(entry.item.action_url)?.project_id : canNavigateActivity(entry.item)"
                                  :icon="getAppIcon('file-search')"
                                  :ariaLabel="$t('dashboard.goToAsset')"
                                  v-tooltip="$t('dashboard.goToAsset')"
                                  :buttonFunction="() => entry.notification ? goToNotification(entry.item) : goToServerActivity(entry.item)"
                                />
                              </template>
                            </DashboardListItem>
                          </div>
                        </div>
                      </div>
                    </div>
                    <DashboardListItem v-else>
                      <template #leading>
                        <div class="activity-icon-badge">
                          <img class="small-icons" :src="activityOperationIcon(op)" alt="" />
                        </div>
                      </template>
                      <template #title>
                        <span v-tooltip="activityDisplayName(op)">{{ activityDisplayName(op) }}</span>
                      </template>
                      <template v-if="op.project_name" #meta>
                        {{ sentenceCase(op.project_name) }}
                      </template>
                      <template #status>
                        <div class="activity-operation-controls">
                          <span v-if="op.status === 'completed'" class="activity-status">
                            {{ op.transferSizes ? $t('activity.downloadedTooltip', { size: utils.formatBytes(op.transfer.downloaded, 2) }) : $t('activity.completed') }}
                          </span>
                          <strong v-else-if="op.status === 'running' && op.total > 0 && (op.transfer.downloading || Math.round(op.percentage) > 0)" class="activity-metric" v-tooltip="op.transferSizes">
                            {{ op.transfer.downloading ? op.transferSizes : `${Math.round(op.percentage)}%` }}
                          </strong>
                          <span v-else-if="op.status !== 'running'" class="activity-status" v-tooltip="op.transferSizes">
                            {{ $t(`activity.${op.status}`) }}
                          </span>
                        </div>
                      </template>
                      <template #actions>
                        <ActionButton
                          v-if="canNavigateOperation(op)"
                          :icon="getAppIcon('file-search')"
                          :ariaLabel="$t('dashboard.goToAsset')"
                          v-tooltip="$t('dashboard.goToAsset')"
                          :buttonFunction="() => goToActivityOperation(op)"
                        />
                        <ActionButton
                          v-if="op.status === 'running' || op.status === 'queued'"
                          :icon="getAppIcon('close-circle')"
                          v-tooltip="$t(op.cancel_requested ? 'activity.cancelling' : 'activity.cancel')"
                          :allowDeactivate="!op.cancel_requested"
                          :isDisabled="op.cancel_requested"
                          :buttonFunction="() => activityStore.cancel(op.operation_id)"
                        />
                        <ActionButton
                          v-else
                          :icon="getAppIcon('close')"
                          v-tooltip="$t('activity.dismiss')"
                          :allowDeactivate="true"
                          :buttonFunction="() => activityStore.dismiss(op.operation_id)"
                        />
                      </template>
                      <template #extra>
                        <ActivityOperationProgress v-if="op.status === 'running'" class="dashboard-operation-progress" :operation="op" />
                        <p v-if="op.error || activityStore.errors[op.operation_id]" class="activity-operation-error" role="alert" v-tooltip="op.error || activityStore.errors[op.operation_id]">
                          {{ op.error || activityStore.errors[op.operation_id] }}
                        </p>
                      </template>
                    </DashboardListItem>
                  </template>
                </div>
              </DashboardCard>
            </template>
          </div>
        </div>
        <DashboardCard class="contributions-card" :class="{ 'contributions-expanded': !isContributionsCollapsed, 'contributions-collapsed': isContributionsCollapsed }" :expandable="false" :inert="Boolean(expandedCard)" :title="$t(isContributionsCollapsed ? 'dashboard.weeklyCheckpoints' : 'dashboard.contributions')" @click="expandContributions">
          <template v-if="!isContributionsCollapsed" #summary>
            <span class="card-summary contribution-summary">{{ $t('dashboard.contributionSummary', { count: dashboardStore.contributions.total, projects: dashboardStore.contributions.projects_count, studios: dashboardStore.contributions.studios_count }) }}</span>
            <DropDownBox v-stop-propagation :items="yearOptions" :selectedItem="String(dashboardStore.selectedYear)" :onSelect="selectContributionYear" :useFilter="false" :fullWidth="false" :minHeight="28" />
          </template>
          <template #actions>
            <ActionButton v-stop-propagation class="contribution-chevron" :icon="getAppIcon('chevron-up')" :aria-expanded="!isContributionsCollapsed"
              :ariaLabel="$t(isContributionsCollapsed ? 'dashboard.expandContributions' : 'dashboard.collapseContributions')"
              v-tooltip="$t(isContributionsCollapsed ? 'dashboard.expandContributions' : 'dashboard.collapseContributions')"
              :buttonFunction="() => isContributionsCollapsed = !isContributionsCollapsed" :allowDeactivate="true" />
          </template>
          <div v-for="(compact, index) in [true, false]" :key="index" class="contribution-view"
            :class="{ 'is-expanded': compact === isContributionsCollapsed }" :inert="compact !== isContributionsCollapsed">
            <ContributionGraph :days="dashboardStore.contributions.days" :year="dashboardStore.selectedYear" :compact="compact" :showSummary="false" />
          </div>
        </DashboardCard>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { Events } from '@wailsio/runtime';
import SearchBar from '@/instances/desktop/components/SearchBar.vue';
import PowerSearchResults from '@/instances/desktop/components/PowerSearchResults.vue';
import { usePowerSearch } from '@/composables/usePowerSearch';
import { useI18n } from 'vue-i18n';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import ContributionGraph from '@/instances/desktop/components/ContributionGraph.vue';
import DashboardCard from '@/instances/desktop/components/DashboardCard.vue';
import DashboardListItem from '@/instances/desktop/components/DashboardListItem.vue';
import DashboardActivitySummary from '@/instances/desktop/components/DashboardActivitySummary.vue';
import DashboardHeaderWidget from '@/instances/desktop/components/DashboardHeaderWidget.vue';
import ActivityOperationProgress from '@/instances/desktop/components/ActivityOperationProgress.vue';
import DashboardSplitter from '@/instances/desktop/components/DashboardSplitter.vue';
import DashboardProjectIcon from '@/instances/desktop/components/DashboardProjectIcon.vue';
import DashboardStudioProjects from '@/instances/desktop/components/DashboardStudioProjects.vue';
import { openDashboardProject } from '@/lib/dashboardProjectNavigation';
import { calculateDashboardLayout, DASHBOARD_SPLITTER_HEIGHT } from '@/lib/dashboardLayout';
import { activityEntryIconName, buildDashboardActivityRows, groupActivityByUser, parseNotificationActionUrl } from '@/lib/dashboardActivity';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import PageState from '@/instances/common/components/PageState.vue';
import PaneHeaderTabs from '@/instances/common/components/PaneHeaderTabs.vue';
import { useRevealLabel } from '@/composables/useRevealLabel';
import {
  activityDisplayName,
  activityTransferProgress,
  activityTransferSizes,
  sentenceCase,
} from '@/lib/activity';
import { generateAvatar } from '@/lib/avatar';
import { navigateToBrowserItemById } from '@/lib/itemNavigation';
import { DashboardService, FSService, ProjectService } from '@/services';
import utils from '@/services/utils';
import { useActivityStore } from '@/stores/activity';
import { useAccountStore } from '@/stores/accounts';
import { useCommonStore } from '@/stores/common';
import { useDashboardStore } from '@/stores/dashboard';
import { useEntitlementStore } from '@/stores/entitlements';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { usePaneStore } from '@/stores/panes';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useUserStore } from '@/stores/users';

const DEFAULT_FILE_ICON = '/file-icons/default.svg';
const STANDALONE_OPERATIONS_CARD_ENABLED = false;
const DASHBOARD_COMPACT_TAB_WIDTH = 360;
const activityStore = useActivityStore();
const accountStore = useAccountStore();
const commonStore = useCommonStore();
const previewStudio = computed(() => (!accountStore.isStudioAuth ? dashboardStore.previewStudio : null));
const dashboardStore = useDashboardStore();
const entitlementStore = useEntitlementStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const panes = usePaneStore();
const platformStore = usePlatformStore();
const projectStore = useProjectStore();
const stage = useStageStore();
const userStore = useUserStore();
const { t, locale } = useI18n();
const { revealLabel } = useRevealLabel();

const powerSearchQuery = ref('');
const powerSearchBar = ref(null);
const powerSearchEnabled = computed(() => platformStore.isDesktop && stage.selectedStage === 'dashboard');
const powerSearchPlaceholder = computed(() => (
  previewStudio.value
    ? `${t('powerSearch.placeholderInStudio', { studio: previewStudio.value.name })} [F3]`
    : `${t('powerSearch.placeholder')} [F3]`
));
const powerSearchScope = computed(() => (
  previewStudio.value
    ? { studio_id: previewStudio.value.id || '', studio_name: previewStudio.value.name || '', include_projects: true }
    : { studio_id: '', studio_name: '', include_projects: true }
));
const {
  active: searchActive, results: searchResults, loading: searchLoading,
  incomplete: searchIncomplete, hasMore: searchHasMore, truncated: searchTruncated, error: searchError,
  loadMore: loadMoreSearch, retry: retrySearch,
} = usePowerSearch(powerSearchQuery, powerSearchScope, powerSearchEnabled);

const unsubscribeSearchShortcut = platformStore.isDesktop && Events.On('search', () => {
  if (powerSearchEnabled.value) powerSearchBar.value?.focus();
});
onUnmounted(() => {
  if (unsubscribeSearchShortcut) unsubscribeSearchShortcut();
});

const activeItemTab = ref('all');
const activeRightTab = ref('all');
const expandedCard = ref('');
const workspace = ref(null);
const middle = ref(null);
const rightColumn = ref(null);
const filesWidth = ref(60);
const activityHeight = ref(50);
const isContributionsCollapsed = ref(true);
const operationsEmpty = computed(() => !activityStore.operations.length);
const measuredWorkspace = reactive({ width: 0, height: 0, middleHeight: 0, fontSize: 13, rem: 16 });
let layoutObserver = null;
const layout = computed(() => calculateDashboardLayout({
  ...measuredWorkspace,
  contributionsExpanded: !isContributionsCollapsed.value,
  hasOperationErrors: activityStore.operations.some(op => op.error || activityStore.errors[op.operation_id]),
  operationsEmpty: operationsEmpty.value,
}));
const combineActivityCards = computed(() => !STANDALONE_OPERATIONS_CARD_ENABLED || layout.value.combineActivityCards);
const rightPanels = computed(() => combineActivityCards.value ? ['combined'] : ['activity', 'operations']);
const rightTabs = computed(() => [
  { id: 'all', nameKey: 'common.all', icon: 'list' },
  {
    id: 'activity',
    nameKey: 'dashboard.activity',
    icon: 'bell',
    badgeCount: dashboardStore.unreadCount,
    badgeLabel: dashboardStore.unreadCount ? t('dashboard.unreadCount', { count: dashboardStore.unreadCount }) : '',
  },
  {
    id: 'operations',
    nameKey: 'dashboard.operations',
    icon: 'activity',
    hasAlert: activityStore.running.length > 0,
  },
]);
const rightPanelFilter = (panel) => panel === 'combined' ? activeRightTab.value : panel;
const rightPanelEmptyMessage = (panel) => {
  const filter = rightPanelFilter(panel);
  if (filter === 'all') return t('activity.noActivity');
  return t(filter === 'operations' ? 'dashboard.emptyInAppActivity' : 'dashboard.activityEmpty');
};
const visibleRecentProjects = computed(() => dashboardStore.recentProjects.slice(0, layout.value.projectColumns * layout.value.projectRows));
const workspaceStyle = computed(() => ({
  '--files-width': `${filesWidth.value}%`,
  '--activity-height': `${activityHeight.value}%`,
  '--dashboard-row-height': `${layout.value.rowHeight}px`,
  '--dashboard-card-min-height': `${layout.value.cardMinimumHeight}px`,
  '--project-columns': layout.value.projectColumns,
}));

const measureLayout = () => {
  if (!workspace.value || !middle.value) return;
  measuredWorkspace.width = workspace.value.clientWidth;
  measuredWorkspace.height = workspace.value.clientHeight;
  measuredWorkspace.middleHeight = middle.value.clientHeight;
  measuredWorkspace.fontSize = parseFloat(getComputedStyle(workspace.value).fontSize) || 13;
  measuredWorkspace.rem = parseFloat(getComputedStyle(document.documentElement).fontSize) || 16;
};

watch([workspace, middle], () => {
  layoutObserver?.disconnect();
  if (!workspace.value || !middle.value) return;
  layoutObserver = new ResizeObserver(measureLayout);
  layoutObserver.observe(workspace.value);
  layoutObserver.observe(middle.value);
  measureLayout();
}, { flush: 'post' });
onUnmounted(() => layoutObserver?.disconnect());

watch(combineActivityCards, (combined) => {
  if (combined && ['activity', 'operations'].includes(expandedCard.value)) {
    activeRightTab.value = expandedCard.value;
    expandedCard.value = 'combined';
  } else if (!combined && expandedCard.value === 'combined') {
    expandedCard.value = activeRightTab.value === 'all' || (operationsEmpty.value && activeRightTab.value === 'operations') ? '' : activeRightTab.value;
  }
});

watch(operationsEmpty, (empty) => {
  if (empty && expandedCard.value === 'operations') expandedCard.value = '';
});

const toggleCard = (card) => {
  expandedCard.value = expandedCard.value === card ? '' : card;
};

const clamp = (value, min, max) => Math.max(min, Math.min(max, value));

const resizeFiles = (delta) => {
  if (!middle.value?.clientWidth) return;
  filesWidth.value = clamp(filesWidth.value + delta / middle.value.clientWidth * 100, 35, 72);
};

const resizeActivity = (delta) => {
  const height = rightColumn.value?.clientHeight;
  if (!height || combineActivityCards.value || operationsEmpty.value) return;
  const min = layout.value.cardMinimumHeight / height * 100;
  const max = (height - layout.value.cardMinimumHeight - DASHBOARD_SPLITTER_HEIGHT) / height * 100;
  activityHeight.value = clamp(activityHeight.value + delta / height * 100, min, max);
};
const fileIcons = ref({});
const actorPhotos = reactive({});
const pendingActorPhotos = new Set();
const recentProjectPreviews = reactive({});
const pendingProjectPreviews = new Set();

const matchesSelectedStudio = (project) => {
  const studio = projectStore.selectedStudio;
  if (!studio || !project) return false;
  if (project.studio_id && studio.id) return project.studio_id === studio.id;
  return project.studio_name === studio.name;
};

const findLoadedProject = (project) => {
  if (!project) return null;
  return projectStore.projects.find((item) => (
    (project.uri && item.uri === project.uri)
    || (item.id === project.id && matchesSelectedStudio(project))
  )) || null;
};

const getRecentProjectPreview = (project) => {
  if (!project) return '';
  if (project.preview) return project.preview;
  const loaded = findLoadedProject(project);
  if (loaded?.preview) return loaded.preview;
  return (project.uri && recentProjectPreviews[project.uri]) || '';
};

const loadRecentProjectPreviews = (projects) => {
  if (!platformStore.isDesktop) return;
  for (const project of projects || []) {
    const uri = project?.uri;
    if (!uri) continue;
    const loaded = findLoadedProject(project);
    if (loaded?.preview) {
      recentProjectPreviews[uri] = loaded.preview;
      continue;
    }
    if (Object.prototype.hasOwnProperty.call(recentProjectPreviews, uri) || pendingProjectPreviews.has(uri)) {
      continue;
    }
    pendingProjectPreviews.add(uri);
    projectStore.loadProjectPreview({
      uri,
      preview_id: loaded?.preview_id || '',
      is_downloaded: true,
    })
      .then((preview) => {
        recentProjectPreviews[uri] = preview || '';
      })
      .catch(() => {
        recentProjectPreviews[uri] = '';
      })
      .finally(() => {
        pendingProjectPreviews.delete(uri);
      });
  }
};

watch(visibleRecentProjects, loadRecentProjectPreviews, { immediate: true });

const itemFilterTabs = [
  { id: 'all', nameKey: 'common.all', icon: 'list' },
  { id: 'recents', name: 'Recents', nameKey: 'dashboard.tabRecents', icon: 'clock' },
  { id: 'starred', name: 'Starred', nameKey: 'dashboard.tabStarred', icon: 'star' },
];

const getAppIcon = (name) => iconStore.getAppIcon(name);

const activityOperations = computed(() => (
  (activityStore.sortedOperations || []).map((item) => ({
    ...item,
    transfer: activityTransferProgress(item),
    transferSizes: activityTransferSizes(item),
  }))
));

const activeOperationsCount = computed(() => activityOperations.value.filter(op => op.status === 'running' || op.status === 'queued').length);
const expandedActivityGroup = ref(null);
const isActivityGroupExpanded = (key) => expandedActivityGroup.value === key;
const toggleActivityGroup = (key) => {
  expandedActivityGroup.value = isActivityGroupExpanded(key) ? null : key;
};
const activityGroups = computed(() => groupActivityByUser({
  notifications: dashboardStore.notifications,
  activityItems: dashboardStore.activityItems,
  studios: visibleStudios.value,
  fallbackActor: t('dashboard.someone'),
}));
const rightPanelRows = computed(() => buildDashboardActivityRows(activityGroups.value, activityOperations.value));
const collapsedGroupPreview = (group) => group.latestNotification || group.latestItem;
const formatActivityMeta = (entry) => {
  const location = [entry.studioName, entry.projectName].filter(Boolean).join(' / ');
  const time = formatRelativeTime(entry.createdAt);
  return [location, time].filter(Boolean).join(' - ');
};

const activityOperationIcon = (op) => {
  if (op?.status === 'failed') return getAppIcon('alert');
  const title = String(op?.title || '').toLowerCase();
  const kind = String(op?.kind || op?.type || '').toLowerCase();
  if (
    op?.transfer?.downloading
    || title.includes('download')
    || title.includes('fetch')
    || kind.includes('download')
    || kind.includes('fetch')
  ) {
    return getAppIcon('download');
  }
  if (title.includes('upload') || title.includes('sync') || kind.includes('upload') || kind.includes('sync')) {
    return getAppIcon('cloud-up');
  }
  if (title.includes('checkpoint') || kind.includes('checkpoint')) {
    return getAppIcon('checkpoint-stone');
  }
  return getAppIcon('activity');
};

const actorAvatarUrl = (actorId, actorName = '') => {
  if (actorId && actorId === userStore.user?.id && userAvatarUrl.value) {
    return userAvatarUrl.value;
  }
  if (actorId && actorPhotos[actorId]) {
    return actorPhotos[actorId];
  }
  return generateAvatar(actorId || actorName);
};

const loadActorPhotos = (items) => {
  for (const item of items || []) {
    const actorId = item?.actor_id;
    if (!actorId || actorId === userStore.user?.id) continue;
    if (Object.prototype.hasOwnProperty.call(actorPhotos, actorId) || pendingActorPhotos.has(actorId)) continue;
    pendingActorPhotos.add(actorId);
    DashboardService.GetUserPhoto(actorId)
      .then((photo) => {
        actorPhotos[actorId] = photo || '';
      })
      .catch(() => {
        actorPhotos[actorId] = '';
      })
      .finally(() => {
        pendingActorPhotos.delete(actorId);
      });
  }
};

watch(() => dashboardStore.activityItems, loadActorPhotos, { immediate: true, deep: true });

const displayQuickItemName = (entry) => {
  const rawName = entry?.name || '';
  if (!rawName || entry?.item_type === 'collection') return rawName;
  const lastDot = rawName.lastIndexOf('.');
  if (lastDot <= 0) return rawName;
  return rawName.slice(0, lastDot);
};

const extractExtension = (entry) => {
  const target = entry?.name || entry?.local_path || '';
  const lastDot = target.lastIndexOf('.');
  if (lastDot === -1 || lastDot === target.length - 1) return '';
  return target.slice(lastDot + 1).toLowerCase();
};

const loadItemIcons = async (entries) => {
  const next = { ...fileIcons.value };
  await Promise.all((entries || []).map(async (entry) => {
    if (entry.item_type === 'collection') return;
    const ext = extractExtension(entry);
    if (!ext || next[ext]) return;
    next[ext] = await iconStore.getIcon(ext);
  }));
  fileIcons.value = next;
};

const getQuickItemIcon = (item) => {
  if (item.item_type === 'collection') {
    return getAppIcon('folder');
  }
  const ext = extractExtension(item);
  return (ext && fileIcons.value[ext]) || DEFAULT_FILE_ICON;
};

const combinedQuickItems = computed(() => {
  const byKey = new Map();

  for (const starred of dashboardStore.starredItems || []) {
    const key = starred.local_path || `${starred.project_id}:${starred.id}`;
    byKey.set(key, { ...starred, entryKey: `star-${key}`, isStarred: true, isRecent: false });
  }

  for (const rec of dashboardStore.recentFiles || []) {
    const key = rec.local_path || `${rec.project_id}:${rec.id}`;
    const existing = byKey.get(key) || Array.from(byKey.values()).find(item => (
      (rec.id && item.id === rec.id && item.project_id === rec.project_id)
      || (rec.local_path && item.local_path === rec.local_path)
    ));
    if (existing) {
      existing.isRecent = true;
      if (!existing.local_path && rec.local_path) existing.local_path = rec.local_path;
      if (rec.opened_at && (!existing.opened_at || rec.opened_at > existing.opened_at)) {
        existing.opened_at = rec.opened_at;
      }
    } else {
      byKey.set(key, { ...rec, entryKey: `rec-${key}`, isStarred: false, isRecent: true });
    }
  }

  return Array.from(byKey.values()).sort((a, b) => (b.opened_at || "").localeCompare(a.opened_at || ""));
});

watch(combinedQuickItems, loadItemIcons, { immediate: true, deep: true });

const filteredQuickItems = computed(() => {
  return combinedQuickItems.value.filter((item) => {
    if (activeItemTab.value === 'recents' && !item.isRecent) return false;
    if (activeItemTab.value === 'starred' && !item.isStarred) return false;
    return true;
  });
});

const emptyQuickItemsMessage = computed(() => {
  if (activeItemTab.value === 'all') return t('dashboard.emptyQuickItems');
  if (activeItemTab.value === 'starred') return t('dashboard.emptyStarred');
  return t('dashboard.emptyRecents');
});

const emptyQuickItemsPrompt = computed(() => {
  if (activeItemTab.value === 'all') return `${t('dashboard.emptyRecentsPrompt')} ${t('dashboard.emptyStarredPrompt')}`;
  if (activeItemTab.value === 'starred') return t('dashboard.emptyStarredPrompt');
  return t('dashboard.emptyRecentsPrompt');
});

const userAvatarUrl = computed(() => {
  const photo = userStore.user?.photo;
  if (!photo) return '';
  if (photo.startsWith('data:') || photo.startsWith('http')) return photo;
  return `data:image/png;base64,${photo}`;
});

const canSeeStudios = computed(() => (
  !platformStore.isWeb || projectStore.hasWebAccessibleStudios
));

const canDiscoverTalent = computed(() => (
  platformStore.isWeb && entitlementStore.hasEffectiveFeature('talent_discovery')
));

const visibleStudios = computed(() => (
  platformStore.isWeb ? projectStore.webAccessibleStudios : projectStore.studios
));

const currentYear = new Date().getUTCFullYear();
const yearOptions = [currentYear, currentYear - 1, currentYear - 2].map((y) => String(y));

const selectContributionYear = async (yearLabel) => {
  const parsed = Number(yearLabel);
  if (!Number.isInteger(parsed)) return;
  await dashboardStore.fetchContributions(parsed);
};

const expandContributions = () => {
  if (isContributionsCollapsed.value) {
    isContributionsCollapsed.value = false;
  }
};

const navigateDirectlyToProjectItem = async (project, itemId, targetType) => {
  const ok = await projectStore.setActiveProject(project);
  if (!ok) return false;
  await FSService.SetProjectContext(project.uri);
  commonStore.activeWorkspace = 'Project';
  commonStore.snapshotWorkspace();
  stage.expandedCollections = {};
  panes.setPaneVisibility('projectDetails', true);
  const navigated = await navigateToBrowserItemById(itemId, targetType, {
    projectUri: project.uri,
    switchStage: true,
  });
  if (navigated) await projectStore.recordRecentProject(project);
  return Boolean(navigated);
};

const goToQuickItem = async (entry) => {
  const targetType = entry.item_type === 'collection' ? 'collection' : 'asset';
  const matchesEntryProject = (project) => Boolean(
    project && (
      (entry.project_id && project.id === entry.project_id)
      || (entry.remote_uri && project.uri === entry.remote_uri)
      || (entry.project_name && project.name === entry.project_name)
    )
  );
  const matchesEntryStudio = !entry.studio_name
    || projectStore.selectedStudio?.id === entry.studio_id
    || projectStore.selectedStudio?.name === entry.studio_name;

  if (matchesEntryStudio && matchesEntryProject(projectStore.activeProject)) {
    if (entry.id) {
      try {
        await navigateToBrowserItemById(entry.id, targetType, {
          projectUri: projectStore.activeProject.uri,
          switchStage: true,
        });
        return;
      } catch (error) {
        console.warn('Unable to focus item:', error);
      }
    } else {
      stage.setStageVisibility('browser', true);
      return;
    }
  }

  const targetStudio = visibleStudios.value.find(
    (s) => (entry.studio_id && s.id === entry.studio_id) || s.name === entry.studio_name,
  );
  const needsStudioSwitch = Boolean(targetStudio && projectStore.selectedStudio?.name !== targetStudio.name);

  if (platformStore.isDesktop && entry.id && entry.remote_uri) {
    try {
      const existsLocally = await FSService.Exists(entry.remote_uri);
      if (existsLocally) {
        if (needsStudioSwitch) {
          projectStore.selectedStudio = targetStudio;
          projectStore.studioUrl = '';
          projectStore.studioUrlKey = '';
          projectStore.clearProjectSelection();
          SettingsService.SetLastStudio(targetStudio.name);
          projectStore.loadProjects().catch((error) => {
            console.warn('Background studio project load failed:', error);
          });
        }

        const existingProject = !needsStudioSwitch
          ? (projectStore.projects || []).find(matchesEntryProject)
          : null;
        let directProject = existingProject;
        if (!directProject) {
          let projectInfo = null;
          try {
            projectInfo = await ProjectService.ProjectInfo(entry.remote_uri);
          } catch {
            // Fall back to cached entry metadata if header read fails.
          }
          directProject = {
            id: projectInfo?.id || entry.project_id || '',
            name: projectInfo?.name || entry.project_name || t('powerSearch.project'),
            uri: entry.remote_uri,
            remote: projectInfo?.remote || '',
            has_remote: Boolean(projectInfo?.has_remote ?? (targetStudio && targetStudio.name !== 'Personal')),
            working_directory: projectInfo?.working_directory || '',
            ignore_list: projectInfo?.ignore_list || [],
            sync_token: projectInfo?.sync_token || '',
            version: projectInfo?.version || '',
            is_downloaded: true,
            is_tracked: true,
          };
        }

        if (await navigateDirectlyToProjectItem(directProject, entry.id, targetType)) {
          return;
        }
      }
    } catch (error) {
      console.warn('Fast cross-studio navigation fallback:', error);
    }
  }

  if (needsStudioSwitch) {
    await projectStore.selectStudio(targetStudio);
  }

  const targetProject = (projectStore.projects || []).find(matchesEntryProject);
  if (!targetProject) {
    if (canSeeStudios.value) stage.setStageVisibility('projects', true);
    return;
  }

  if (entry.id) {
    try {
      if (await navigateDirectlyToProjectItem(targetProject, entry.id, targetType)) {
        return;
      }
    } catch (error) {
      console.warn('Unable to focus item directly:', error);
    }
  }

  await projectStore.gotoProject(targetProject);
};

const canNavigateOperation = (op) => Boolean(
  op && (op.project_id || op.project_uri || op.project_name || op.assets?.length || op.collections?.length || op.restored_asset_ids?.length)
);

const canNavigateActivity = (item) => Boolean(
  item && (item.asset_id || item.project_id || item.project_name)
);

const goToActivityOperation = async (op) => {
  if (!canNavigateOperation(op)) return;
  const collectionId = op.collections?.[0]?.id;
  const itemId = collectionId || op.assets?.[0]?.id || op.restored_asset_ids?.[0] || '';
  await goToQuickItem({
    id: itemId,
    item_type: collectionId ? 'collection' : 'asset',
    studio_id: op.studio_id || '',
    studio_name: op.studio_name || '',
    project_id: op.project_id || '',
    project_name: op.project_name || '',
    remote_uri: op.project_uri || '',
  });
};

const goToServerActivity = async (item) => {
  if (!canNavigateActivity(item)) return;
  await goToQuickItem({
    id: item.asset_id || '',
    item_type: 'asset',
    studio_id: item.studio_id || '',
    studio_name: item.studio_name || '',
    project_id: item.project_id || '',
    project_name: item.project_name || '',
  });
};

const goToNotification = async (notif) => {
  if (!notif) return;
  await dashboardStore.markNotificationRead(notif.id);
  const parsed = parseNotificationActionUrl(notif.action_url);
  if (!parsed) return;
  await goToQuickItem({
    id: parsed.asset_id || '',
    item_type: 'asset',
    studio_id: parsed.studio_id || '',
    studio_name: '',
    project_id: parsed.project_id || '',
    project_name: '',
  });
};

const revealQuickItem = async (entry) => {
  if (!platformStore.isDesktop || !entry.local_path) return;
  try {
    await FSService.RevealInExplorer(entry.local_path);
  } catch (error) {
    notificationStore.errorNotification(t('dashboard.unableToReveal'), error);
  }
};

const launchQuickItem = async (entry) => {
  if (!platformStore.isDesktop || !entry.local_path) return;
  try {
    const exists = await FSService.Exists(entry.local_path);
    if (!exists) {
      await goToQuickItem(entry);
      return;
    }
    await FSService.LaunchFile(entry.local_path);
    await dashboardStore.recordRecentFile({ ...entry, opened_at: new Date().toISOString() });
  } catch (error) {
    notificationStore.errorNotification(t('dashboard.unableToLaunch'), error);
  }
};

const handleQuickItemDoubleClick = (item) => {
  if (platformStore.isDesktop && item.local_path && item.item_type !== 'collection') {
    launchQuickItem(item);
    return;
  }
  goToQuickItem(item);
};

const formatRelativeTime = (isoDate) => {
  if (!isoDate) return '';
  const date = new Date(isoDate);
  if (Number.isNaN(date.getTime())) return '';
  const diffSeconds = Math.floor((Date.now() - date.getTime()) / 1000);
  if (diffSeconds < 60) return t('dashboard.justNow');
  const diffMinutes = Math.floor(diffSeconds / 60);
  if (diffMinutes < 60) return t('dashboard.minutesAgo', { count: diffMinutes });
  const diffHours = Math.floor(diffMinutes / 60);
  if (diffHours < 24) return t('dashboard.hoursAgo', { count: diffHours });
  const diffDays = Math.floor(diffHours / 24);
  if (diffDays < 30) return t('dashboard.daysAgo', { count: diffDays });
  return date.toLocaleDateString(locale.value);
};

watch([visibleStudios, () => projectStore.projectsLoaded], () => dashboardStore.loadRecentProjects());
watch(() => userStore.user?.id, () => {
  dashboardStore.recentProjects = [];
  dashboardStore.loadRecentProjects();
});

onMounted(() => {
  dashboardStore.refreshAll();
});
</script>

<style scoped>

.dashboard-stage-root {
  width: 100%;
  height: 100%;
  background-color: var(--surface-2-5);
  color: var(--text);
  font-family: var(--font-family-interface);
  font-size: var(--font-size-interface);
  font-weight: 400;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  isolation: isolate;
  z-index: 0;
}

.dashboard-shell {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
  padding: 0 2rem .5rem;
  box-sizing: border-box;
  max-width: 1360px;
  width: 100%;
  margin: 0 auto;
}

.dashboard-header {
  flex-shrink: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  background-color: var(--surface-2-5);
  padding: 1rem 0 .55rem;
  margin-bottom: .45rem;
  border-bottom: 1px solid var(--border);
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  position: relative;
}

.dashboard-search-bar {
  flex-shrink: 0;
  width: 100%;
  margin-bottom: .65rem;
}

.dashboard-search-bar :deep(.searchbar-input) {
  font-size: calc(var(--font-size-interface) + 4px);
}

.dashboard-search-results {
  flex: 1;
  min-height: 0;
  overflow: hidden;
  overflow-y: auto;
  background: var(--surface-2);
  border-radius: var(--very-large-radius);
  box-sizing: border-box;
}

.dashboard-search-results :deep(.result-location),
.dashboard-search-results :deep(.result-type) {
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 400;
}

.dashboard-search-results :deep(.search-status) {
  font-size: var(--font-size-interface);
  font-weight: 400;
}

.dashboard-search-results :deep(.search-link) {
  font-size: var(--font-size-interface);
  font-weight: 500;
}

.dashboard-workspace {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.jump-card {
  flex: 0 0 auto;
  margin-bottom: 10px;
}

.recent-project-grid {
  display: grid;
  grid-template-columns: repeat(var(--project-columns), minmax(0, 1fr));
  gap: .5rem;
  align-content: start;
}

.recent-project-card {
  display: flex;
  align-items: center;
  gap: .7rem;
  padding: .5rem .75rem;
  min-width: 0;
  height: 56px;
  box-sizing: border-box;
  border: 1px solid var(--border);
  border-radius: var(--normal-radius);
  background: var(--surface-2);
  color: var(--text);
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.recent-project-card:hover,
.recent-project-card:focus-visible {
  background: var(--surface-3);
}

.recent-project-arrow {
  flex-shrink: 0;
  visibility: hidden;
}

.recent-project-card:hover .recent-project-arrow {
  visibility: visible;
}

.project-meta {
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
}

.project-meta strong,
.project-meta span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.project-meta strong {
  font-weight: 500;
}

.project-meta span,
.card-summary {
  color: var(--text-muted);
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 400;
}

.card-summary,
.activity-unread-count {
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.dashboard-middle {
  flex: 1 0 var(--dashboard-card-min-height);
  min-height: var(--dashboard-card-min-height);
  display: grid;
  grid-template-columns: minmax(0, var(--files-width)) 10px minmax(0, 1fr);
}

.dashboard-right-column {
  min-height: 0;
  min-width: 0;
  display: grid;
  grid-template-rows: clamp(var(--dashboard-card-min-height), var(--activity-height), calc(100% - var(--dashboard-card-min-height) - 10px)) 10px minmax(var(--dashboard-card-min-height), 1fr);
}

.dashboard-right-column.is-combined {
  grid-template-rows: minmax(0, 1fr);
}

.dashboard-right-column.has-empty-operations {
  grid-template-rows: minmax(0, 1fr) auto;
  gap: 10px;
}

.contributions-card {
  flex: 0 1 auto;
  margin-top: 10px;
}

.contributions-card.contributions-collapsed {
  cursor: pointer;
}

.contribution-chevron :deep(img) {
  transition: transform var(--motion-duration-standard) ease;
}

.contributions-expanded .contribution-chevron :deep(img) {
  transform: rotate(180deg);
}

.contribution-view,
.activity-group-collapse {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition: grid-template-rows var(--motion-duration-layout) var(--motion-easing-layout),
    opacity var(--motion-duration-standard) ease;
}

.contribution-view.is-expanded,
.activity-group-collapse.is-expanded {
  grid-template-rows: 1fr;
  opacity: 1;
}

.contribution-view > .contribution-graph,
.activity-group-clip {
  min-height: 0;
  overflow: hidden;
}

.contributions-card :deep(.dashboard-card-body),
.jump-card :deep(.dashboard-card-body),
.empty-operations-card :deep(.dashboard-card-body) {
  flex: 0 1 auto;
}

.contribution-summary {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.contributions-card :deep(.day-labels),
.contributions-card :deep(.months-labels),
.contributions-card :deep(.legend-label) {
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 400;
}

.activity-unread-count {
  color: var(--warning);
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 500;
}

.project-empty {
  padding: .6rem 0;
}

.card-empty-state {
  height: 100%;
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}

.card-empty-state :deep(.page-state-message) {
  height: auto;
  font-size: var(--font-size-interface);
  font-weight: 500;
  line-height: 1.4;
}

.card-empty-state :deep(.page-state-message + .page-state-message) {
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 400;
  color: var(--text-muted);
}

.card-empty-state :deep(.page-state-message p) {
  margin: 0;
}

.empty-state {
  font-size: var(--font-size-interface);
  font-weight: 400;
  color: var(--text-muted);
  line-height: 1.45;
}

.asset-style-list,
.activity-list {
  display: flex;
  flex-direction: column;
}

.activity-group {
  display: flex;
  flex-direction: column;
}

.activity-actor-name {
  font-weight: 600;
}

.activity-group-indicator {
  display: grid;
  place-items: center;
  min-width: var(--actions-width);
  flex-shrink: 0;
}

.activity-group-indicator > * {
  grid-area: 1 / 1;
}

.activity-group-chevron {
  visibility: hidden;
  transition: transform var(--motion-duration-standard) ease;
}

.activity-group-header:hover .activity-group-count,
.activity-group-header:focus-visible .activity-group-count,
.activity-group-header.is-expanded .activity-group-count {
  visibility: hidden;
}

.activity-group-header:hover .activity-group-chevron,
.activity-group-header:focus-visible .activity-group-chevron,
.activity-group-header.is-expanded .activity-group-chevron {
  visibility: visible;
}

.activity-group-header.is-expanded .activity-group-chevron {
  transform: rotate(90deg);
}

.activity-group-items {
  margin: .35rem 0 .35rem 1rem;
  padding-left: .5rem;
  border-left: 1px solid var(--border);
  display: flex;
  flex-direction: column;
}

.activity-group-count {
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 500;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
  background: var(--surface-2);
  border-radius: var(--pill-radius);
  min-width: 1rem;
  padding: .15rem .35rem;
  text-align: center;
}

[data-theme="dark"] .activity-group-count {
  background: var(--bg);
}

.activity-group-count.is-new {
  font-weight: 600;
  color: var(--warning);
}

.asset-style-icon {
  width: 24px;
  height: 24px;
  object-fit: contain;
  flex-shrink: 0;
}

.activity-icon-badge {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  background-color: var(--surface-3);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.activity-actor-avatar {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  object-fit: cover;
  flex-shrink: 0;
  border: 1px solid var(--surface-4);
}

.activity-unread-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background-color: var(--warning);
  flex-shrink: 0;
}

.activity-operation-controls {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.25rem;
  max-width: min(35%, 14ch);
  min-width: 0;
  text-align: right;
}

.activity-status,
.activity-metric {
  font-size: calc(var(--font-size-interface) - 2px);
  color: var(--text-muted);
  white-space: normal;
  overflow-wrap: anywhere;
}

.activity-status {
  font-weight: 400;
}

.activity-metric {
  font-weight: 500;
}

.dashboard-operation-progress {
  margin-top: .4rem;
}

.activity-operation-error {
  margin: 0;
  font-size: calc(var(--font-size-interface) - 2px);
  color: var(--danger);
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

@media (max-width: 1100px) {
  .dashboard-shell {
    padding: 0 1rem .5rem;
  }
}

@media (max-height: 730px) {
  .dashboard-header {
    padding-top: .75rem;
  }

}
</style>
