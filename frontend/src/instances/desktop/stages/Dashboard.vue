<template>
  <div class="dashboard-stage-root absolute-pane">
    <div class="dashboard-shell">
      <header class="dashboard-header">
        <div class="greeting-row">
          <button
            v-stop-propagation
            type="button"
            class="welcome-avatar-button"
            v-tooltip="$t('dashboard.viewProfile')"
            :aria-label="$t('dashboard.openProfile')"
            @click.stop="openUserProfileModal"
          >
            <img v-if="userAvatarUrl" class="welcome-avatar-img" :src="userAvatarUrl" alt="Profile" />
            <img v-else class="welcome-avatar-img" :src="generateAvatar(userStore.user?.id)" alt="Profile" />
          </button>
          <div class="greeting-block">
            <h1 class="greeting-title">{{ $t('dashboard.welcome', { name: firstName }) }}</h1>
            <p class="greeting-subtitle">{{ subtitleText }}</p>
          </div>
        </div>
        <div class="header-actions">
          <ActionButton
            v-if="canDiscoverTalent"
            :icon="getAppIcon('person-search')"
            :ariaLabel="$t('dashboard.openDiscover')"
            v-tooltip="$t('dashboard.openDiscover')"
            :buttonFunction="() => stage.setStageVisibility('discover', true)"
          />
          <ActionButton
            :icon="getAppIcon('refresh')"
            :isDisabled="dashboardStore.loading"
            :ariaLabel="$t('dashboard.refresh')"
            v-tooltip="$t('dashboard.refresh')"
            :buttonFunction="() => dashboardStore.refreshAll()"
          />
        </div>
      </header>

      <div v-if="platformStore.isDesktop" class="dashboard-search-bar">
        <SearchBar ref="powerSearchBar" v-model="powerSearchQuery" :placeholder="$t('powerSearch.placeholder') + ' [F3]'" :isLoading="searchLoading" />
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
      <div v-else class="dashboard-workspace">
        <div class="dashboard-top-row">
          <!-- Recents & Favorites Card -->
          <section class="dashboard-card recents-favorites-card">
            <div class="card-header">
              <h2 class="card-title">{{ $t('dashboard.recentsAndFavorites') }}</h2>
              <div class="filter-tabs" role="tablist" :aria-label="$t('dashboard.filterAriaLabel')">
                <PaneHeaderTabs
                  :dataTypes="itemFilterTabs"
                  :selectedTab="activeItemTab"
                  :fullWidth="true"
                  @filter="(tabId) => activeItemTab = tabId"
                />
                <ActionButton
                  v-if="activeItemTab !== 'favorites' && dashboardStore.recentFiles.length > 0"
                  :icon="getAppIcon('broom')"
                  :ariaLabel="$t('dashboard.clearAllRecents')"
                  v-tooltip="$t('dashboard.clearAllRecents')"
                  :buttonFunction="() => dashboardStore.clearRecentFiles()"
                />
              </div>
            </div>

            <div v-if="filteredQuickItems.length === 0" class="card-empty-state">
              <PageState
                :message="emptyQuickItemsMessage"
                :prompt="emptyQuickItemsPrompt"
                illustration="/page-states/resources.png"
              />
            </div>

            <div v-else class="asset-style-list app-scrollbar">
              <div
                v-for="item in filteredQuickItems"
                :key="item.entryKey"
                class="asset-style-item"
                tabindex="0"
                @dblclick="handleQuickItemDoubleClick(item)"
              >
                <div class="asset-style-leading">
                  <img
                    class="asset-style-icon"
                    :class="item.item_type === 'collection' ? 'large-icons' : 'no-filter'"
                    :src="getQuickItemIcon(item)"
                    alt=""
                  />
                  <div class="asset-style-meta-col">
                    <div class="asset-style-name">{{ displayQuickItemName(item) }}</div>
                    <div class="asset-style-sub">
                      <span>{{ item.studio_name || $t('dashboard.personal') }}</span>
                      <span v-if="item.project_name"> / {{ item.project_name }}</span>
                      <span v-if="item.opened_at"> - {{ formatRelativeTime(item.opened_at) }}</span>
                    </div>
                  </div>
                </div>

                <div class="asset-style-trailing">
                  <div class="action-section" v-stop-propagation>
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
                      v-if="platformStore.isDesktop && item.local_path && item.item_type !== 'collection'"
                      :icon="getAppIcon('launch')"
                      :ariaLabel="$t('dashboard.launch')"
                      v-tooltip="$t('dashboard.launch')"
                      :buttonFunction="() => launchQuickItem(item)"
                    />
                    <ActionButton
                      v-if="item.isFavorite"
                      :icon="getAppIcon('star')"
                      :isActive="true"
                      :ariaLabel="$t('dashboard.unfavorite')"
                      v-tooltip="$t('dashboard.unfavorite')"
                      :buttonFunction="() => dashboardStore.removeFavorite(item.id, item.project_id)"
                    />
                    <ActionButton
                      v-if="item.isRecent"
                      :icon="getAppIcon('broom')"
                      :ariaLabel="$t('dashboard.removeFromRecents')"
                      v-tooltip="$t('dashboard.removeFromRecents')"
                      :buttonFunction="() => dashboardStore.removeRecentFile(item.local_path, item.id)"
                    />
                  </div>
                </div>
              </div>
            </div>
          </section>

          <!-- Activity Card -->
          <section
            class="dashboard-card recent-activity-card"
            :class="{
              'is-collapsed': isActivityCollapsed,
              'is-collapsible-collapsed': isActivityCollapsed,
            }"
            :role="isActivityCollapsed ? 'button' : undefined"
            :tabindex="isActivityCollapsed ? 0 : undefined"
            :aria-label="isActivityCollapsed ? $t('dashboard.expandActivity') : undefined"
            v-tooltip="isActivityCollapsed ? $t('dashboard.expandActivity') : undefined"
            @click="isActivityCollapsed && expandActivityCard()"
            @keydown.enter.prevent="isActivityCollapsed && expandActivityCard()"
            @keydown.space.prevent="isActivityCollapsed && expandActivityCard()"
          >
            <template v-if="isActivityCollapsed">
              <div class="activity-collapsed-strip app-scrollbar">
                <template v-if="hasCollapsedActivityItems">
                  <div
                    v-for="op in collapsedActiveOperations"
                    :key="`collapsed-op-${op.operation_id}`"
                    class="collapsed-activity-item"
                    :class="{
                      'is-running': isOperationActive(op),
                      'is-completed': op.status === 'completed',
                      'is-failed': op.status === 'failed',
                    }"
                    v-tooltip="collapsedOperationTooltip(op)"
                  >
                    <svg
                      v-if="isOperationActive(op)"
                      class="collapsed-progress-ring"
                      :class="{ 'is-indeterminate': !hasDeterminateProgress(op) }"
                      viewBox="0 0 38 38"
                      aria-hidden="true"
                    >
                      <circle
                        class="collapsed-progress-track"
                        cx="19"
                        cy="19"
                        :r="COLLAPSED_RING_RADIUS"
                      />
                      <circle
                        class="collapsed-progress-fill"
                        cx="19"
                        cy="19"
                        :r="COLLAPSED_RING_RADIUS"
                        :stroke-dasharray="COLLAPSED_RING_CIRCUMFERENCE"
                        :stroke-dashoffset="collapsedRingDashOffset(op)"
                      />
                    </svg>
                    <div
                      class="collapsed-icon-badge"
                      :class="{
                        'is-completed': op.status === 'completed',
                        'is-failed': op.status === 'failed',
                      }"
                    >
                      <img class="small-icons" :src="activityOperationIcon(op)" alt="" />
                    </div>
                    <span
                      v-if="op.status === 'completed'"
                      class="collapsed-status-dot is-complete"
                      aria-hidden="true"
                    ></span>
                    <span
                      v-else-if="op.status === 'failed'"
                      class="collapsed-status-dot is-error"
                      aria-hidden="true"
                    ></span>
                  </div>

                  <div
                    v-if="collapsedUnreadCount > 0"
                    class="collapsed-activity-item is-new"
                    v-tooltip="collapsedUnreadTooltip"
                  >
                    <div class="collapsed-icon-badge is-unread">
                      <img class="small-icons" :src="getAppIcon('bell')" alt="" />
                    </div>
                    <span class="collapsed-count-badge" aria-hidden="true">
                      {{ collapsedUnreadBadgeText }}
                    </span>
                  </div>

                  <div v-if="showCollapsedDivider" class="collapsed-strip-divider" aria-hidden="true"></div>

                  <div
                    v-for="actor in collapsedActivityActors"
                    :key="`collapsed-actor-${actor.key}`"
                    class="collapsed-activity-item is-read"
                    v-tooltip="collapsedActorTooltip(actor)"
                  >
                    <img
                      class="collapsed-actor-avatar"
                      :src="actorAvatarUrl(actor.actor_id)"
                      :alt="actor.actor_name || $t('dashboard.someone')"
                    />
                  </div>

                  <div
                    v-if="showCollapsedReadFallback"
                    class="collapsed-activity-item is-read"
                    v-tooltip="$t('dashboard.tabNotifications')"
                  >
                    <div class="collapsed-icon-badge is-muted">
                      <img class="small-icons" :src="getAppIcon('bell')" alt="" />
                    </div>
                  </div>
                </template>
                <div v-else class="collapsed-empty-badge">
                  <img class="small-icons" :src="getAppIcon('activity')" alt="" />
                </div>
              </div>
            </template>

            <template v-else>
              <div class="card-header">
                <h2 class="card-title">{{ $t('dashboard.activity') }}</h2>
                <div class="card-header-actions">
                  <ActionButton
                    v-if="showMarkAllReadButton"
                    :icon="getAppIcon('check-circle')"
                    :ariaLabel="$t('dashboard.markAllRead')"
                    v-tooltip="$t('dashboard.markAllRead')"
                    :allowDeactivate="true"
                    :buttonFunction="() => dashboardStore.markAllNotificationsRead()"
                  />
                  <ActionButton
                    v-if="showClearFinishedButton"
                    :icon="getAppIcon('broom')"
                    :ariaLabel="$t('activity.clearFinished')"
                    v-tooltip="$t('activity.clearFinished')"
                    :allowDeactivate="true"
                    :buttonFunction="() => activityStore.clearFinished()"
                  />
                  <ActionButton
                    :icon="getAppIcon('chevron-right')"
                    :ariaLabel="$t('dashboard.collapseActivity')"
                    v-tooltip="$t('dashboard.collapseActivity')"
                    :buttonFunction="() => { isActivityCollapsed = true; }"
                  />
                </div>
              </div>
              <div class="pane-header-tabs">
                <PaneHeaderTabs
                  :iconsOnly="false"
                  :useSelected="true"
                  :selectedTab="activeActivityTab"
                  :dataTypes="activityTabs"
                  @filter="(tabId) => activeActivityTab = tabId"
                />
                <div class="menu-divider"></div>
              </div>
              <div v-if="isActivityCardEmpty" class="empty-state">
                {{ emptyActivityMessage }}
              </div>
              <div v-else class="activity-list app-scrollbar">
                <template v-if="showInAppActivity">
                  <div
                    v-for="op in activityOperations"
                    :key="op.operation_id"
                    class="activity-row activity-operation-row"
                  >
                    <div class="activity-row-leading">
                      <div class="activity-icon-badge">
                        <img class="small-icons" :src="activityOperationIcon(op)" alt="" />
                      </div>
                      <div class="activity-row-body">
                        <div class="activity-operation-header">
                          <div class="activity-operation-title">
                            <strong>{{ activityDisplayName(op) }}</strong>
                            <span v-if="op.project_name" class="activity-operation-project">
                              - {{ sentenceCase(op.project_name) }}
                            </span>
                          </div>
                          <div class="activity-operation-controls" v-stop-propagation>
                            <ActionButton
                              v-if="canNavigateOperation(op)"
                              :icon="getAppIcon('file-search')"
                              :ariaLabel="$t('dashboard.goToAsset')"
                              v-tooltip="$t('dashboard.goToAsset')"
                              :buttonFunction="() => goToActivityOperation(op)"
                            />
                            <span v-if="op.status === 'completed'" class="activity-status">
                              {{ op.transferSizes ? $t('activity.downloadedTooltip', { size: utils.formatBytes(op.transfer.downloaded, 2) }) : $t('activity.completed') }}
                            </span>
                            <strong v-else-if="op.status === 'running' && op.total > 0 && (op.transfer.downloading || Math.round(op.percentage) > 0)" class="activity-metric">
                              {{ op.transfer.downloading ? op.transferSizes : `${Math.round(op.percentage)}%` }}
                            </strong>
                            <span v-else-if="op.status !== 'running'" class="activity-status" v-tooltip="op.transferSizes">
                              {{ $t(`activity.${op.status}`) }}
                            </span>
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
                          </div>
                        </div>
                        <div
                          v-if="op.status === 'running'"
                          class="activity-progress-bar"
                          role="progressbar"
                          :aria-label="op.title"
                          :aria-valuenow="op.total > 0 ? op.percentage : undefined"
                          aria-valuemin="0"
                          aria-valuemax="100"
                        >
                          <span v-if="op.transfer.phase === 'preparing'" class="activity-progress-preparing"></span>
                          <span
                            v-if="op.transfer.savedPercentage > 0"
                            class="activity-progress-saved"
                            :style="{ width: op.transfer.savedPercentage + '%' }"
                          ></span>
                          <span
                            v-if="op.transfer.downloadedPercentage > 0"
                            :class="op.transfer.phase === 'rebuilding' ? 'activity-progress-rebuilding' : 'activity-progress-downloaded'"
                            :style="{ width: op.transfer.downloadedPercentage + '%' }"
                          ></span>
                        </div>
                        <p v-if="op.error || activityStore.errors[op.operation_id]" class="activity-operation-error" role="alert">
                          {{ op.error || activityStore.errors[op.operation_id] }}
                        </p>
                      </div>
                    </div>
                  </div>
                </template>

                <template v-if="showServerNotifications">
                  <button
                    v-for="notif in dashboardStore.notifications"
                    :key="`notif-${notif.id}`"
                    type="button"
                    class="activity-row activity-notif-row"
                    :class="{ 'is-unread': !notif.read_at }"
                    @click="goToNotification(notif)"
                  >
                    <div class="activity-row-leading">
                      <div class="activity-icon-badge">
                        <img class="small-icons" :src="notificationItemIcon(notif)" alt="" />
                      </div>
                      <div class="activity-row-body">
                        <div class="activity-summary">
                          <strong>{{ notif.title }}</strong>
                          <span v-if="notif.body"> - {{ notif.body }}</span>
                        </div>
                        <div class="activity-meta">
                          <span>{{ formatRelativeTime(notif.created_at) }}</span>
                        </div>
                      </div>
                      <div class="activity-row-actions" v-stop-propagation>
                        <ActionButton
                          v-if="parseActionUrl(notif.action_url)?.project_id"
                          :icon="getAppIcon('file-search')"
                          :ariaLabel="$t('dashboard.goToAsset')"
                          v-tooltip="$t('dashboard.goToAsset')"
                          :buttonFunction="() => goToNotification(notif)"
                        />
                      </div>
                      <span v-if="!notif.read_at" class="activity-unread-dot" aria-hidden="true"></span>
                    </div>
                  </button>

                  <div
                    v-for="item in dashboardStore.activityItems"
                    :key="item.id"
                    class="activity-row"
                    @dblclick="canNavigateActivity(item) && goToServerActivity(item)"
                  >
                    <div class="activity-row-leading">
                      <img
                        class="activity-actor-avatar"
                        :src="actorAvatarUrl(item.actor_id)"
                        :alt="item.actor_name || $t('dashboard.someone')"
                      />
                      <div class="activity-row-body">
                        <div class="activity-summary">
                          <strong>{{ item.actor_name || $t('dashboard.someone') }}</strong> {{ item.summary }}
                        </div>
                        <div class="activity-meta">
                          <span>{{ item.project_name || item.studio_name || $t('dashboard.workspace') }}</span>
                          <span> - {{ formatRelativeTime(item.created_at) }}</span>
                        </div>
                      </div>
                      <div v-if="canNavigateActivity(item)" class="activity-row-actions" v-stop-propagation>
                        <ActionButton
                          :icon="getAppIcon('file-search')"
                          :ariaLabel="$t('dashboard.goToAsset')"
                          v-tooltip="$t('dashboard.goToAsset')"
                          :buttonFunction="() => goToServerActivity(item)"
                        />
                      </div>
                    </div>
                  </div>
                </template>
              </div>
            </template>
          </section>
        </div>

        <!-- Contribution Graph Card -->
        <section
          class="dashboard-card contributions-card"
          :class="{
            'is-collapsed': isContributionsCollapsed,
            'is-collapsible-collapsed': isContributionsCollapsed,
          }"
          :role="isContributionsCollapsed ? 'button' : undefined"
          :tabindex="isContributionsCollapsed ? 0 : undefined"
          :aria-label="isContributionsCollapsed ? $t('dashboard.expandContributions') : undefined"
          v-tooltip="isContributionsCollapsed ? $t('dashboard.expandContributions') : undefined"
          @click="isContributionsCollapsed && (isContributionsCollapsed = false)"
          @keydown.enter.prevent="isContributionsCollapsed && (isContributionsCollapsed = false)"
          @keydown.space.prevent="isContributionsCollapsed && (isContributionsCollapsed = false)"
        >
          <ContributionStreak
            v-if="isContributionsCollapsed"
            :days="dashboardStore.streakDays"
          />
          <template v-else>
            <div class="card-header">
              <h2 class="card-title">{{ $t('dashboard.contributions') }}</h2>
              <div class="card-header-actions">
                <DropDownBox
                  :items="yearOptions"
                  :selectedItem="String(dashboardStore.selectedYear)"
                  :onSelect="selectContributionYear"
                  :useFilter="false"
                  :fullWidth="false"
                  :minHeight="28"
                />
                <ActionButton
                  :icon="getAppIcon('chevron-down')"
                  :ariaLabel="$t('dashboard.collapseContributions')"
                  v-tooltip="$t('dashboard.collapseContributions')"
                  :buttonFunction="() => { isContributionsCollapsed = true; }"
                />
              </div>
            </div>
            <ContributionGraph
              :days="dashboardStore.contributions.days"
              :projectsCount="dashboardStore.contributions.projects_count"
              :studiosCount="dashboardStore.contributions.studios_count"
              :year="dashboardStore.selectedYear"
            />
          </template>
        </section>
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
import ContributionStreak from '@/instances/desktop/components/ContributionStreak.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import PageState from '@/instances/common/components/PageState.vue';
import PaneHeaderTabs from '@/instances/common/components/PaneHeaderTabs.vue';
import { useRevealLabel } from '@/composables/useRevealLabel';
import {
  activityDisplayName,
  activityTransferProgress,
  activityTransferSizes,
  consolidateActivityActors,
  sentenceCase,
} from '@/lib/activity';
import { generateAvatar } from '@/lib/avatar';
import { navigateToBrowserItemById } from '@/lib/itemNavigation';
import { DashboardService, FSService, ProjectService, SettingsService } from '@/services';
import utils from '@/services/utils';
import { useActivityStore } from '@/stores/activity';
import { useCommonStore } from '@/stores/common';
import { useDashboardStore } from '@/stores/dashboard';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useEntitlementStore } from '@/stores/entitlements';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { usePaneStore } from '@/stores/panes';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { useUserStore } from '@/stores/users';

const DEFAULT_FILE_ICON = '/file-icons/default.svg';
const COLLAPSED_RING_RADIUS = 16;
const COLLAPSED_RING_CIRCUMFERENCE = 2 * Math.PI * COLLAPSED_RING_RADIUS;
const INDETERMINATE_RING_RATIO = 0.3;
const MAX_BADGE_COUNT = 99;

const activityStore = useActivityStore();
const commonStore = useCommonStore();
const dashboardStore = useDashboardStore();
const modals = useDesktopModalStore();
const entitlementStore = useEntitlementStore();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const panes = usePaneStore();
const platformStore = usePlatformStore();
const projectStore = useProjectStore();
const stage = useStageStore();
const userStore = useUserStore();
const { t } = useI18n();
const { revealLabel } = useRevealLabel();

const powerSearchQuery = ref('');
const powerSearchBar = ref(null);
const powerSearchEnabled = computed(() => platformStore.isDesktop && stage.selectedStage === 'dashboard');
const {
  active: searchActive, results: searchResults, loading: searchLoading,
  incomplete: searchIncomplete, hasMore: searchHasMore, truncated: searchTruncated, error: searchError,
  loadMore: loadMoreSearch, retry: retrySearch,
} = usePowerSearch(powerSearchQuery, computed(() => ({ studio_id: '', studio_name: '', include_projects: true })), powerSearchEnabled);

const unsubscribeSearchShortcut = platformStore.isDesktop && Events.On('search', () => {
  if (powerSearchEnabled.value) powerSearchBar.value?.focus();
});
onUnmounted(() => {
  if (unsubscribeSearchShortcut) unsubscribeSearchShortcut();
});

const activeItemTab = ref('all');
const activeActivityTab = ref('all');
const isActivityCollapsed = ref(true);
const isContributionsCollapsed = ref(true);
const fileIcons = ref({});
const actorPhotos = reactive({});
const pendingActorPhotos = new Set();

const itemFilterTabs = [
  { id: 'all', name: 'All', nameKey: 'dashboard.tabAll', icon: 'four-squares' },
  { id: 'recents', name: 'Recents', nameKey: 'dashboard.tabRecents', icon: 'clock' },
  { id: 'favorites', name: 'Favorites', nameKey: 'dashboard.tabFavorites', icon: 'star' },
];

const activityTabs = [
  { id: 'all', name: 'All', nameKey: 'dashboard.tabAll', icon: 'four-squares' },
  { id: 'activity', name: 'Activity', nameKey: 'dashboard.tabActivity', icon: 'activity' },
  { id: 'notifications', name: 'Notifications', nameKey: 'dashboard.tabNotifications', icon: 'bell' },
];

const getAppIcon = (name) => iconStore.getAppIcon(name);

const showInAppActivity = computed(() => activeActivityTab.value === 'all' || activeActivityTab.value === 'activity');
const showServerNotifications = computed(() => activeActivityTab.value === 'all' || activeActivityTab.value === 'notifications');
const showClearFinishedButton = computed(() => showInAppActivity.value && activityStore.finished.length > 0);
const showMarkAllReadButton = computed(() => showServerNotifications.value && dashboardStore.unreadCount > 0);

const activityOperations = computed(() => (
  (activityStore.sortedOperations || []).map((item) => ({
    ...item,
    transfer: activityTransferProgress(item),
    transferSizes: activityTransferSizes(item),
  }))
));

const collapsedActiveOperations = computed(() => activityOperations.value);
const collapsedUnreadNotifications = computed(() => (
  (dashboardStore.notifications || []).filter((item) => !item.read_at)
));
const collapsedReadNotifications = computed(() => (
  (dashboardStore.notifications || []).filter((item) => Boolean(item.read_at))
));
const collapsedUnreadCount = computed(() => (
  Math.max(dashboardStore.unreadCount || 0, collapsedUnreadNotifications.value.length)
));
const collapsedUnreadBadgeText = computed(() => (
  collapsedUnreadCount.value > MAX_BADGE_COUNT
    ? `${MAX_BADGE_COUNT}+`
    : String(collapsedUnreadCount.value)
));
const collapsedUnreadTooltip = computed(() => (
  collapsedUnreadCount.value === 1
    ? t('dashboard.newNotificationSingular')
    : t('dashboard.newNotificationsCount', { count: collapsedUnreadCount.value })
));
const collapsedActivityActors = computed(() => (
  consolidateActivityActors(dashboardStore.activityItems)
));
const showCollapsedReadFallback = computed(() => (
  collapsedActivityActors.value.length === 0
  && collapsedUnreadCount.value === 0
  && collapsedReadNotifications.value.length > 0
));

const hasCollapsedNewGroup = computed(() => (
  collapsedActiveOperations.value.length > 0 || collapsedUnreadCount.value > 0
));
const hasCollapsedReadGroup = computed(() => (
  collapsedActivityActors.value.length > 0 || showCollapsedReadFallback.value
));
const hasCollapsedActivityItems = computed(() => (
  hasCollapsedNewGroup.value || hasCollapsedReadGroup.value
));
const showCollapsedDivider = computed(() => (
  hasCollapsedNewGroup.value && hasCollapsedReadGroup.value
));

const collapsedActorTooltip = (actor) => {
  const name = actor?.actor_name || t('dashboard.someone');
  const base = actor?.latestSummary ? `${name} ${actor.latestSummary}` : name;
  if (actor?.count > 1) {
    return `${base} (${t('dashboard.actorMoreActivities', { count: actor.count - 1 })})`;
  }
  return base;
};

const expandActivityCard = () => {
  isActivityCollapsed.value = false;
  if (collapsedUnreadCount.value > 0) {
    dashboardStore.markAllNotificationsRead().catch((error) => {
      console.warn('Unable to mark notifications read:', error);
    });
  }
};

const isOperationActive = (op) => op?.status === 'running' || op?.status === 'queued';

const hasDeterminateProgress = (op) => (
  op?.status === 'running' && Number(op?.total) > 0 && Number(op?.percentage) > 0
);

const collapsedRingDashOffset = (op) => {
  if (!hasDeterminateProgress(op)) {
    return COLLAPSED_RING_CIRCUMFERENCE * (1 - INDETERMINATE_RING_RATIO);
  }
  const clamped = Math.max(0, Math.min(100, Number(op.percentage) || 0));
  return COLLAPSED_RING_CIRCUMFERENCE * (1 - clamped / 100);
};

const collapsedOperationTooltip = (op) => {
  const name = activityDisplayName(op);
  if (op?.status === 'running' && op?.total > 0 && (op?.transfer?.downloading || Math.round(op.percentage) > 0)) {
    const progress = op.transfer?.downloading ? op.transferSizes : `${Math.round(op.percentage)}%`;
    return `${name} (${progress})`;
  }
  if (op?.status === 'completed') {
    return `${name} - ${t('activity.completed')}`;
  }
  if (op?.status === 'failed') {
    return `${name} - ${t('activity.failed')}`;
  }
  return name;
};

const hasServerFeedItems = computed(() => (
  (dashboardStore.notifications?.length || 0) > 0 || (dashboardStore.activityItems?.length || 0) > 0
));

const isActivityCardEmpty = computed(() => {
  if (activeActivityTab.value === 'activity') return activityOperations.value.length === 0;
  if (activeActivityTab.value === 'notifications') return !hasServerFeedItems.value;
  return activityOperations.value.length === 0 && !hasServerFeedItems.value;
});

const emptyActivityMessage = computed(() => {
  if (activeActivityTab.value === 'activity') return t('dashboard.emptyInAppActivity');
  if (activeActivityTab.value === 'notifications') return t('dashboard.emptyServerNotifications');
  return t('dashboard.activityEmpty');
});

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

const notificationItemIcon = (item) => {
  const kind = String(item?.kind || '').toLowerCase();
  if (kind.includes('checkpoint')) return getAppIcon('checkpoint-stone');
  if (kind.includes('invite') || kind.includes('collaborator') || kind.includes('member')) {
    return getAppIcon('person-plus');
  }
  return getAppIcon('bell');
};

const actorAvatarUrl = (actorId) => {
  if (actorId && actorId === userStore.user?.id && userAvatarUrl.value) {
    return userAvatarUrl.value;
  }
  if (actorId && actorPhotos[actorId]) {
    return actorPhotos[actorId];
  }
  return generateAvatar(actorId);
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

  for (const fav of dashboardStore.favoriteItems || []) {
    const key = fav.local_path || `${fav.project_id}:${fav.id}`;
    byKey.set(key, { ...fav, entryKey: `fav-${key}`, isFavorite: true, isRecent: false });
  }

  for (const rec of dashboardStore.recentFiles || []) {
    const key = rec.local_path || `${rec.project_id}:${rec.id}`;
    const existing = byKey.get(key);
    if (existing) {
      existing.isRecent = true;
      if (rec.opened_at && (!existing.opened_at || rec.opened_at > existing.opened_at)) {
        existing.opened_at = rec.opened_at;
      }
    } else {
      byKey.set(key, { ...rec, entryKey: `rec-${key}`, isFavorite: false, isRecent: true });
    }
  }

  return Array.from(byKey.values());
});

watch(combinedQuickItems, loadItemIcons, { immediate: true, deep: true });

const filteredQuickItems = computed(() => {
  return combinedQuickItems.value.filter((item) => {
    if (activeItemTab.value === 'recents' && !item.isRecent) return false;
    if (activeItemTab.value === 'favorites' && !item.isFavorite) return false;
    return true;
  });
});

const emptyQuickItemsMessage = computed(() => {
  if (activeItemTab.value === 'favorites') return t('dashboard.emptyFavorites');
  if (activeItemTab.value === 'recents') return t('dashboard.emptyRecents');
  return t('dashboard.emptyAll');
});

const emptyQuickItemsPrompt = computed(() => {
  if (activeItemTab.value === 'favorites') return t('dashboard.emptyFavoritesPrompt');
  return t('dashboard.emptyAllPrompt');
});

const userAvatarUrl = computed(() => {
  const photo = userStore.user?.photo;
  if (!photo) return '';
  if (photo.startsWith('data:') || photo.startsWith('http')) return photo;
  return `data:image/png;base64,${photo}`;
});

const firstName = computed(() => (
  userStore.user?.first_name || userStore.user?.username || t('dashboard.welcomeFallback')
));

const subtitleText = computed(() => {
  if (platformStore.isWeb && !projectStore.hasWebAccessibleStudios) {
    return t('dashboard.subtitleWebOnly');
  }
  return t('dashboard.subtitle');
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

const openUserProfileModal = () => {
  modals.setModalVisibility('userProfileModal', true);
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
  if (project.id) {
    SettingsService.AddRecentProject(projectStore.getSelectedStudioName, project.id)
      .then((recentProjects) => {
        projectStore.recentProjects = recentProjects;
      });
  }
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
            name: projectInfo?.name || entry.project_name || 'Project',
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

const parseActionUrl = (actionUrl) => {
  if (!actionUrl || typeof actionUrl !== 'string') return null;
  const queryStart = actionUrl.indexOf('?');
  if (queryStart === -1) return null;
  const params = new URLSearchParams(actionUrl.slice(queryStart + 1));
  const projectId = params.get('project_id') || '';
  const assetId = params.get('asset_id') || '';
  if (!projectId && !assetId) return null;
  return {
    studio_id: params.get('studio_id') || '',
    project_id: projectId,
    asset_id: assetId,
    checkpoint_id: params.get('checkpoint_id') || '',
  };
};

const canNavigateOperation = (op) => Boolean(
  op && (op.project_id || op.project_uri || op.project_name || op.assets?.length || op.restored_asset_ids?.length)
);

const canNavigateActivity = (item) => Boolean(
  item && (item.asset_id || item.project_id || item.project_name)
);

const goToActivityOperation = async (op) => {
  if (!canNavigateOperation(op)) return;
  const firstAssetId = op.assets?.[0]?.id || op.restored_asset_ids?.[0] || '';
  await goToQuickItem({
    id: firstAssetId,
    item_type: 'asset',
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
  const parsed = parseActionUrl(notif.action_url);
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
  return date.toLocaleDateString();
};

onMounted(() => {
  dashboardStore.refreshAll();
});
</script>

<style scoped>
@import "@/assets/desktop.css";

.dashboard-stage-root {
  width: 100%;
  height: 100%;
  background-color: var(--surface-2-5);
  color: var(--text);
  font-size: var(--font-size-interface);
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
  padding: 0 2rem 1.25rem;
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
  padding: 1.25rem 0 1rem;
  margin-bottom: 1rem;
  border-bottom: 1px solid var(--border);
}

.greeting-row {
  display: flex;
  align-items: center;
  gap: 0.85rem;
  min-width: 0;
}

.welcome-avatar-button {
  width: 44px;
  height: 44px;
  padding: 0;
  border-radius: 50%;
  overflow: hidden;
  border: 2px solid var(--surface-3);
  background-color: var(--surface-1);
  cursor: pointer;
  flex-shrink: 0;
  transition: border-color var(--motion-duration-fast) ease, transform var(--motion-duration-fast) ease;
}

.welcome-avatar-button:hover {
  border-color: var(--accent);
  transform: scale(1.04);
}

.welcome-avatar-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.greeting-title {
  margin: 0;
  font-size: calc(var(--font-size-interface) + 8px);
  font-weight: 600;
  color: var(--text);
}

.greeting-subtitle {
  margin: 0.2rem 0 0;
  font-size: var(--font-size-compact);
  color: var(--text-muted);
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
  margin-bottom: 0.85rem;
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

.dashboard-workspace {
  --dashboard-collapsed-size: 68px;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 1rem;
  overflow: hidden;
}

.dashboard-top-row {
  flex: 1;
  min-height: 0;
  display: flex;
  gap: 1rem;
  overflow: hidden;
}

.dashboard-card {
  box-sizing: border-box;
  background-color: var(--surface-1);
  border: 1px solid var(--border);
  border-radius: var(--very-large-radius);
  padding: 1.1rem 1.25rem;
  display: flex;
  flex-direction: column;
  gap: 0.85rem;
  min-height: 0;
}

.dashboard-card.is-collapsible-collapsed {
  cursor: pointer;
  transition: all 0.2s ease-out;
}

.dashboard-card.is-collapsible-collapsed:hover,
.dashboard-card.is-collapsible-collapsed:focus-visible {
  background-color: var(--surface-2);
  border-radius: var(--small-radius);
  border-color: var(--surface-4);
  outline: none;
}

.recents-favorites-card {
  flex: 1;
  min-width: 0;
  height: 100%;
  overflow: hidden;
}

.card-header {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
  flex-wrap: wrap;
}

.card-title {
  margin: 0;
  font-size: var(--font-size-emphasis);
  font-weight: 600;
  color: var(--text);
}

.filter-tabs {
  display: flex;
  align-items: center;
  gap: 0.25rem;
}

.card-empty-state {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}

.empty-state {
  font-size: var(--font-size-compact);
  color: var(--text-muted);
  line-height: 1.45;
}

.asset-style-list,
.activity-list {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding-right: 0.2rem;
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
}

.asset-style-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding: 0.55rem 0.75rem;
  background-color: var(--surface-2);
  outline: 1px solid var(--surface-3);
  outline-offset: -1px;
  border-radius: var(--large-radius);
  transition: all 0.2s ease-out;
}

.asset-style-item:hover,
.asset-style-item:focus-within {
  background-color: var(--surface-3);
  border-radius: var(--small-radius);
  outline: 1px solid var(--surface-4);
}

.asset-style-leading {
  display: flex;
  align-items: center;
  gap: 0.65rem;
  min-width: 0;
  flex: 1;
}

.asset-style-icon {
  width: 24px;
  height: 24px;
  object-fit: contain;
  flex-shrink: 0;
}

.asset-style-meta-col {
  min-width: 0;
}

.asset-style-name {
  font-size: var(--font-size-interface);
  font-weight: 500;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.asset-style-sub {
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 500;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.asset-style-trailing {
  display: flex;
  align-items: center;
  flex-shrink: 0;
}

.action-section {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease;
}

.asset-style-item:hover .action-section,
.asset-style-item:focus-within .action-section {
  opacity: 1;
  pointer-events: auto;
}

.recent-activity-card {
  flex: 0 0 clamp(290px, 32%, 380px);
  height: 100%;
  min-height: 0;
  overflow: hidden;
}

.recent-activity-card.is-collapsed {
  flex: 0 0 var(--dashboard-collapsed-size);
  width: var(--dashboard-collapsed-size);
  padding: 0.65rem 0.5rem;
  align-items: center;
  gap: 0;
}

.activity-collapsed-strip {
  flex: 1;
  min-height: 0;
  width: 100%;
  overflow-y: auto;
  overflow-x: hidden;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.55rem;
  padding: 0.2rem 0;
}

.collapsed-activity-item {
  position: relative;
  width: 38px;
  height: 38px;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}

.collapsed-activity-item.is-read {
  opacity: 0.72;
}

.collapsed-icon-badge {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background-color: var(--surface-2);
  border: 1px solid var(--surface-3);
  display: flex;
  align-items: center;
  justify-content: center;
}

.collapsed-icon-badge.is-unread {
  background-color: var(--surface-3);
  border-color: var(--surface-4);
}

.collapsed-icon-badge.is-completed {
  background-color: rgba(67, 210, 67, 0.14);
  border-color: rgba(67, 210, 67, 0.45);
}

.collapsed-icon-badge.is-failed {
  background-color: rgba(235, 87, 87, 0.14);
  border-color: rgba(235, 87, 87, 0.45);
}

.collapsed-icon-badge.is-muted {
  background-color: var(--surface-2);
}

.collapsed-actor-avatar {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  object-fit: cover;
  border: 1px solid var(--surface-4);
  display: block;
}

.collapsed-progress-ring {
  position: absolute;
  inset: 0;
  width: 38px;
  height: 38px;
  transform: rotate(-90deg);
  pointer-events: none;
}

.collapsed-progress-ring.is-indeterminate {
  animation: collapsed-ring-spin 1.1s linear infinite;
}

.collapsed-progress-track {
  fill: none;
  stroke: var(--surface-4);
  stroke-width: 2.5;
}

.collapsed-progress-fill {
  fill: none;
  stroke: var(--accent);
  stroke-width: 2.5;
  stroke-linecap: round;
  transition: stroke-dashoffset 0.25s ease;
}

.collapsed-status-dot {
  position: absolute;
  top: 2px;
  right: 2px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  border: 1.5px solid var(--surface-1);
}

.collapsed-status-dot.is-unread {
  background-color: var(--accent);
}

.collapsed-status-dot.is-complete {
  background-color: rgb(67, 210, 67);
}

.collapsed-status-dot.is-error {
  background-color: var(--danger);
}

.collapsed-count-badge {
  position: absolute;
  top: -2px;
  right: -2px;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 999px;
  background-color: var(--accent);
  color: var(--accent-fg, #ffffff);
  font-size: 10px;
  font-weight: 700;
  line-height: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  border: 1.5px solid var(--surface-1);
  box-sizing: border-box;
}

.collapsed-strip-divider {
  width: 24px;
  height: 1px;
  flex-shrink: 0;
  background-color: var(--border);
  margin: 0.1rem 0;
}

.collapsed-empty-badge {
  width: 32px;
  height: 32px;
  border-radius: 50%;
  background-color: var(--surface-2);
  display: flex;
  align-items: center;
  justify-content: center;
  opacity: 0.5;
}

.contributions-card {
  flex-shrink: 0;
  width: 100%;
}

.contributions-card.is-collapsed {
  height: var(--dashboard-collapsed-size);
  padding: 0 1.25rem;
  justify-content: center;
  gap: 0;
}

@keyframes collapsed-ring-spin {
  from {
    transform: rotate(-90deg);
  }
  to {
    transform: rotate(270deg);
  }
}

.card-header-actions {
  display: flex;
  align-items: center;
  gap: 0.25rem;
}

.pane-header-tabs {
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  gap: 0.45rem;
  width: 100%;
  margin-bottom: 0.2rem;
}

.activity-row {
  box-sizing: border-box;
  padding: 0.65rem 0.8rem;
  background-color: var(--surface-2);
  outline: var(--transparent-line);
  outline-offset: -1px;
  border-radius: var(--large-radius);
  transition: all 0.2s ease-in-out;
}

.activity-row:hover,
.activity-row:focus-within {
  background-color: var(--surface-3);
  border-radius: var(--normal-radius);
}

.activity-notif-row {
  width: 100%;
  border: none;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.activity-notif-row.is-unread {
  background-color: var(--surface-3);
  outline: 1px solid color-mix(in oklch, var(--accent) 45%, var(--surface-4));
}

.activity-row-leading {
  display: flex;
  align-items: flex-start;
  gap: 0.6rem;
  width: 100%;
  min-width: 0;
}

.activity-row-body {
  flex: 1;
  min-width: 0;
}

.activity-row-actions {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease;
}

.activity-row:hover .activity-row-actions,
.activity-row:focus-within .activity-row-actions {
  opacity: 1;
  pointer-events: auto;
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
  margin-top: 0.05rem;
}

.activity-actor-avatar {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  object-fit: cover;
  flex-shrink: 0;
  margin-top: 0.05rem;
  border: 1px solid var(--surface-4);
}

.activity-unread-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background-color: var(--accent);
  flex-shrink: 0;
  margin-top: 0.45rem;
}

.activity-operation-row {
  display: flex;
  flex-direction: column;
  gap: 0.35rem;
}

.activity-operation-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.5rem;
}

.activity-operation-title {
  font-size: var(--font-size-compact);
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.activity-operation-project {
  color: var(--text-muted);
  font-weight: 500;
}

.activity-operation-controls {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  flex-shrink: 0;
}

.activity-status,
.activity-metric {
  font-size: calc(var(--font-size-interface) - 2px);
  color: var(--text-muted);
  white-space: nowrap;
}

.activity-progress-bar {
  display: flex;
  width: 100%;
  height: 0.3rem;
  background: var(--surface-4);
  border-radius: var(--small-radius);
  overflow: hidden;
}

.activity-progress-bar span {
  height: 100%;
  border-radius: var(--small-radius);
}

.activity-progress-preparing {
  width: 100%;
  background: linear-gradient(90deg, var(--surface-4), var(--surface-3), var(--surface-4));
}

.activity-progress-saved {
  background: var(--info);
}

.activity-progress-downloaded {
  background: rgb(67, 210, 67);
}

.activity-progress-rebuilding {
  background: var(--accent);
}

.activity-operation-error {
  margin: 0;
  font-size: calc(var(--font-size-interface) - 2px);
  color: var(--danger);
}

.activity-summary {
  font-size: var(--font-size-compact);
  line-height: 1.4;
}

.activity-meta {
  font-size: calc(var(--font-size-interface) - 2px);
  color: var(--text-muted);
  margin-top: 0.15rem;
}

@media (max-width: 960px) {
  .dashboard-shell {
    padding: 0 1rem 1rem;
  }

  .recent-activity-card {
    flex: 0 0 clamp(240px, 38%, 340px);
  }
}
</style>
