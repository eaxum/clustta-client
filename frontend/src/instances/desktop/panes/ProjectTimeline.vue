<template>
  <div class="project-timeline">
    <template v-if="legacy">
      <ProjectCheckpoints
        v-if="selected?.uri && (platform.isWeb || !selected?.has_remote || selected?.is_downloaded)"
        :project="selected"
        @refresh="refresh"
      />
    </template>
    <template v-else>
      <div class="general-pane-header timeline-controls">
        <SearchBar class="timeline-search" v-model="search" :placeholder="$t('panes.timelineSearch')" @clear="search = ''" />
        <ActionButton
          :icon="getAppIcon('switches')"
          :isActive="showSettings"
          :ariaLabel="$t('common.settings')"
          v-tooltip="$t('common.settings')"
          :buttonFunction="() => showSettings = !showSettings"
        />
        <ActionButton
          :icon="getAppIcon('refresh')"
          :ariaLabel="$t('common.refresh')"
          v-tooltip="$t('common.refresh')"
          :buttonFunction="refresh"
        />
      </div>
      <div v-if="showSettings" class="timeline-settings-row">
        <ActionButton
          :icon="getAppIcon('two-persons')"
          :label="$t('panes.groupByUser')"
          :isActive="grouped"
          :useOutline="true"
          :buttonFunction="() => grouped = !grouped"
        />
        <DropDownBox
          class="timeline-type-filter"
          :items="activityTypeOptions"
          :selectedItem="selectedType"
          :onSelect="value => selectedType = value || 'all'"
          :fullWidth="true"
          :minHeight="32"
          :prioritizeSelected="false"
          :ariaLabel="$t('panes.timelineFilterType')"
        />
      </div>
      <div class="timeline-body">
        <div v-if="loading && !rows.length" class="timeline-skeleton-wrap">
          <CheckpointListSkeleton />
        </div>
        <div v-else-if="error" class="timeline-notice">{{ error }}</div>
        <PageState
          v-else-if="!hasVisibleItems"
          :message="$t('panes.timelineEmpty')"
          illustration="/page-states/checkpoints.png"
        />
        <div v-else class="timeline-list app-scrollbar">
          <template v-if="grouped">
            <div v-for="row in rows" :key="row.actor_id" class="activity-group">
              <DashboardListItem
                class="activity-group-header timeline-card"
                :class="{ 'is-expanded': Boolean(expanded[row.actor_id]) }"
                :interactive="true"
                :divider="false"
                :aria-expanded="Boolean(expanded[row.actor_id])"
                @click="toggleActor(row)"
                @keydown.enter.self.prevent="toggleActor(row)"
                @keydown.space.self.prevent="toggleActor(row)"
              >
                <template #leading>
                  <img class="activity-actor-avatar" :src="actorAvatarUrl(row.actor_id, row.actor_name)" :alt="row.actor_name" />
                </template>
                <template #title>
                  <strong class="activity-actor-name">{{ row.actor_name }}</strong>
                </template>
                <template #meta>
                  <span v-tooltip="formatTime(row.latest_at)">{{ formatRelativeTime(row.latest_at) }}</span>
                </template>
                <template #status>
                  <span class="activity-group-indicator" aria-hidden="true">
                    <span class="activity-group-count">{{ row.count }}</span>
                    <img class="small-icons activity-group-chevron" :src="getAppIcon('chevron-right')" alt="" />
                  </span>
                </template>
              </DashboardListItem>
              <div
                class="activity-group-collapse"
                :class="{ 'is-expanded': Boolean(expanded[row.actor_id]) }"
                :inert="!expanded[row.actor_id]"
              >
                <div class="activity-group-clip">
                  <div v-if="expanded[row.actor_id]" class="activity-group-items">
                    <CheckpointListSkeleton v-if="expanded[row.actor_id].loading && !expanded[row.actor_id].items.length" />
                    <div
                      v-for="event in visibleActorEvents(row.actor_id)"
                      :key="event.id"
                      class="timeline-rail-item"
                    >
                      <DashboardListItem
                        class="timeline-card"
                        :interactive="canJump(event)"
                        :divider="false"
                        @dblclick="jump(event)"
                        @keydown.enter.self.prevent="jump(event)"
                        @keydown.space.self.prevent="jump(event)"
                      >
                        <template #leading>
                          <div class="activity-icon-badge">
                            <img class="small-icons" :src="eventIcon(event)" alt="" />
                          </div>
                        </template>
                        <template #title>
                          <DashboardActivitySummary :summary="event.summary" v-tooltip="event.summary" />
                        </template>
                        <template #meta>
                          <span v-tooltip="formatTime(event.created_at)">{{ formatRelativeTime(event.created_at) }}</span>
                        </template>
                        <template #actions>
                          <ActionButton
                            v-if="canJump(event)"
                            :icon="getAppIcon('file-search')"
                            :ariaLabel="$t('panes.timelineJump')"
                            v-tooltip="$t('panes.timelineJump')"
                            :buttonFunction="() => jump(event)"
                          />
                        </template>
                      </DashboardListItem>
                    </div>
                    <div v-if="!expanded[row.actor_id].loading && !visibleActorEvents(row.actor_id).length" class="timeline-notice">{{ $t('panes.timelineEmpty') }}</div>
                    <div v-if="expanded[row.actor_id].cursor && visibleActorEvents(row.actor_id).length" class="load-more-row">
                      <ActionButton
                        :icon="getAppIcon('chevron-down')"
                        :label="$t('panes.timelineMore')"
                        :useOutline="true"
                        :useBackground="false"
                        :isDisabled="expanded[row.actor_id].loading"
                        :buttonFunction="() => loadActor(row)"
                      />
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </template>
          <template v-else>
            <div v-for="group in chronologicalGroups" :key="group.key" class="timeline-day-group">
              <CheckpointGroupHeader :label="group.label" />
              <div class="timeline-rail-chronological">
                <div v-for="row in group.items" :key="row.id" class="timeline-rail-item">
                  <DashboardListItem
                    class="timeline-card"
                    :interactive="canJump(row)"
                    :divider="false"
                    @dblclick="jump(row)"
                    @keydown.enter.self.prevent="jump(row)"
                    @keydown.space.self.prevent="jump(row)"
                  >
                    <template #leading>
                      <div class="activity-icon-badge">
                        <img class="small-icons" :src="eventIcon(row)" alt="" />
                      </div>
                    </template>
                    <template #title>
                      <DashboardActivitySummary :summary="row.summary" :actorName="row.actor_name" v-tooltip="row.summary" />
                    </template>
                    <template #meta>
                      <span v-tooltip="formatTime(row.created_at)">{{ formatRelativeTime(row.created_at) }}</span>
                    </template>
                    <template #actions>
                      <ActionButton
                        v-if="canJump(row)"
                        :icon="getAppIcon('file-search')"
                        :ariaLabel="$t('panes.timelineJump')"
                        v-tooltip="$t('panes.timelineJump')"
                        :buttonFunction="() => jump(row)"
                      />
                    </template>
                  </DashboardListItem>
                </div>
              </div>
            </div>
          </template>
          <div v-if="cursor && hasVisibleItems" class="load-more-row">
            <ActionButton
              :icon="getAppIcon('chevron-down')"
              :label="$t('panes.timelineMore')"
              :useOutline="true"
              :useBackground="false"
              :isDisabled="loading"
              :buttonFunction="loadPage"
            />
          </div>
        </div>
      </div>
    </template>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import { Events } from '@wailsio/runtime';
import emitter from '@/lib/mitt';
import { projectDataChangedEvent } from '@/lib/projectDataChanges';
import { useI18n } from 'vue-i18n';
import { CheckpointService, DashboardService } from '@/services';
import { useProjectStore } from '@/stores/projects';
import { useStageStore } from '@/stores/stages';
import { usePlatformStore } from '@/stores/platform';
import { useUserStore } from '@/stores/users';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { generateAvatar } from '@/lib/avatar';
import { activityEntryIconName } from '@/lib/dashboardActivity';
import { navigateToBrowserItemById } from '@/lib/itemNavigation';
import CheckpointListSkeleton from '@/instances/common/components/CheckpointListSkeleton.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import PageState from '@/instances/common/components/PageState.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import DashboardListItem from '@/instances/desktop/components/DashboardListItem.vue';
import DashboardActivitySummary from '@/instances/desktop/components/DashboardActivitySummary.vue';
import CheckpointGroupHeader from '@/instances/desktop/components/CheckpointGroupHeader.vue';
import SearchBar from '@/instances/desktop/components/SearchBar.vue';
import ProjectCheckpoints from './ProjectCheckpoints.vue';

const props = defineProps({ project: { type: Object, default: null } });
const projectStore = useProjectStore();
const stage = useStageStore();
const platform = usePlatformStore();
const userStore = useUserStore();
const iconStore = useIconStore();
const notifications = useNotificationStore();
const { t, locale } = useI18n();
const selected = computed(() => props.project || projectStore.activeProject);
const grouped = ref(true);
const showSettings = ref(false);
const selectedType = ref('all');
const search = ref('');
const rows = ref([]);
const expanded = ref({});
const cursor = ref('');
const loading = ref(false);
const error = ref('');
const legacy = ref(false);
const actorPhotos = reactive({});
const pendingActorPhotos = new Set();
let generation = 0;
let searchTimer;
let stopReplica;
let stopRevoked;

const getAppIcon = name => iconStore.getAppIcon(name);

const activityTypeOptions = computed(() => [
  { name: t('panes.timelineTypeAll'), selectionValue: 'all', icon: getAppIcon('activity') },
  { name: t('panes.timelineTypeCheckpoints'), selectionValue: 'checkpoint', icon: getAppIcon('checkpoint-stone') },
  { name: t('panes.timelineTypeAssignments'), selectionValue: 'assignment', icon: getAppIcon('person-plus') },
  { name: t('panes.timelineTypeStatus'), selectionValue: 'status', icon: getAppIcon('status-todo') },
  { name: t('panes.timelineTypeTags'), selectionValue: 'tag', icon: getAppIcon('tag') },
  { name: t('panes.timelineTypeUpdates'), selectionValue: 'update', icon: getAppIcon('edit') },
]);

const matchesActivityType = (event, type) => {
  if (!type || type === 'all') return true;
  const kind = String(event?.kind || '').toLowerCase();
  if (type === 'checkpoint') return kind.startsWith('checkpoint.');
  if (type === 'assignment') return kind.includes('assign');
  if (type === 'status') return kind === 'status.changed';
  if (type === 'tag') return kind.includes('tag');
  if (type === 'update') return kind.startsWith('asset.') && !kind.includes('assign');
  return true;
};

const visibleActorEvents = actorId => {
  const items = expanded.value[actorId]?.items || [];
  return items.filter(event => matchesActivityType(event, selectedType.value));
};

const userAvatarUrl = computed(() => {
  const photo = userStore.user?.photo;
  if (!photo) return '';
  if (photo.startsWith('data:') || photo.startsWith('http')) return photo;
  return `data:image/png;base64,${photo}`;
});

const chronologicalGroups = computed(() => {
  if (grouped.value) return [];
  const groups = [];
  for (const row of rows.value) {
    if (!matchesActivityType(row, selectedType.value)) continue;
    const label = formatDay(row.created_at);
    const key = label || 'unknown';
    const last = groups[groups.length - 1];
    if (last && last.key === key) {
      last.items.push(row);
    } else {
      groups.push({ key, label, items: [row] });
    }
  }
  return groups;
});

const hasVisibleItems = computed(() => (
  grouped.value ? rows.value.length > 0 : chronologicalGroups.value.length > 0
));

const onProjectChange = change => {
  if (change?.project_id === selected.value?.id) scheduleRefresh();
};
const onCheckpoints = () => {
  if (selected.value?.id === projectStore.activeProject?.id) scheduleRefresh();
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
const loadActorPhotos = items => {
  for (const item of items || []) {
    const actorId = item?.actor_id;
    if (!actorId || actorId === userStore.user?.id) continue;
    if (Object.prototype.hasOwnProperty.call(actorPhotos, actorId) || pendingActorPhotos.has(actorId)) continue;
    pendingActorPhotos.add(actorId);
    DashboardService.GetUserPhoto(actorId)
      .then(photo => {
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
const eventIcon = event => getAppIcon(activityEntryIconName({ kind: event.kind, summary: event.summary }));
const formatTime = value => value ? new Date(value).toLocaleString(locale.value) : '';
const formatDay = value => value ? new Date(value).toLocaleDateString(locale.value, { month: 'long', day: 'numeric', year: 'numeric' }) : '';
const formatRelativeTime = isoDate => {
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
  return date.toLocaleDateString(locale.value, { month: 'long', day: 'numeric', year: 'numeric' });
};
const isCursorError = err => {
  const message = String(err?.message || err || '');
  return message.includes('invalid or outdated activity cursor') || message.includes('(409)');
};
const request = (mode, actor = '', next = '') => {
  const item = selected.value;
  const remote = item.has_remote ? item.remote || (projectStore.getStudioUrl ? `${projectStore.getStudioUrl}/${item.name}` : '') : '';
  return CheckpointService.GetProjectActivity(item.uri || '', remote, mode, actor, search.value, next);
};

async function loadPage() {
  if (!selected.value?.id || loading.value) return;
  const current = generation;
  const sentCursor = cursor.value;
  loading.value = true;
  try {
    const page = await request(grouped.value ? 'actors' : 'events', '', sentCursor);
    if (generation !== current) return;
    if (page.project_id !== selected.value.id) throw new Error(t('panes.timelineTargetUnavailable'));
    const nextRows = grouped.value ? page.groups || [] : page.items || [];
    rows.value.push(...nextRows);
    loadActorPhotos(nextRows);
    cursor.value = page.next_cursor;
  } catch (err) {
    if (generation !== current) return;
    if (sentCursor && isCursorError(err)) {
      refresh();
      return;
    }
    error.value = String(err?.message || err);
    legacy.value = error.value.includes('unavailable on this host');
  } finally {
    if (generation === current) loading.value = false;
  }
}

function refresh() {
  clearTimeout(searchTimer);
  generation++;
  rows.value = [];
  expanded.value = {};
  cursor.value = '';
  error.value = '';
  legacy.value = false;
  loading.value = false;
  loadPage();
}

function scheduleRefresh() {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(refresh, 250);
}

async function loadActor(row) {
  const current = generation;
  const state = expanded.value[row.actor_id];
  if (!state || state.loading) return;
  const sentCursor = state.cursor;
  state.loading = true;
  try {
    const page = await request('events', row.actor_id, sentCursor);
    if (generation !== current || expanded.value[row.actor_id] !== state) return;
    if (page.project_id !== selected.value.id) throw new Error(t('panes.timelineTargetUnavailable'));
    state.items.push(...(page.items || []));
    state.cursor = page.next_cursor;
  } catch (err) {
    if (generation !== current) return;
    if (sentCursor && isCursorError(err)) {
      refresh();
      return;
    }
    notifications.errorNotification(t('common.error'), err);
  } finally {
    state.loading = false;
  }
}

function toggleActor(row) {
  if (expanded.value[row.actor_id]) {
    delete expanded.value[row.actor_id];
    return;
  }
  expanded.value[row.actor_id] = { items: [], cursor: '', loading: false };
  loadActor(row);
}

function canJump(event) {
  return Boolean(
    event.target_id
    && ['asset', 'collection'].includes(event.target_type)
    && (platform.isWeb || (selected.value?.uri && (!selected.value?.has_remote || selected.value?.is_downloaded)))
    && !selected.value?.is_closed,
  );
}

async function jump(event) {
  if (!canJump(event)) return;
  const project = selected.value;
  const account = userStore.user?.id;
  try {
    if (projectStore.activeProject?.id !== project.id || stage.activeStage !== 'browser') {
      if (await projectStore.gotoProject(project) === false) return;
    }
    if (userStore.user?.id !== account || projectStore.activeProject?.id !== project.id) return;
    const found = await navigateToBrowserItemById(event.target_id, event.target_type, { projectUri: project.uri, switchStage: true, scroll: true });
    if (!found) throw new Error(t('panes.timelineTargetUnavailable'));
  } catch (err) {
    notifications.errorNotification(t('common.error'), err);
  }
}

watch([() => selected.value?.id, () => selected.value?.uri, () => userStore.user?.id, grouped], refresh, { immediate: true });
watch(search, scheduleRefresh);
onMounted(() => {
  stopReplica = Events.On('replica-updated', event => onProjectChange(event.data));
  stopRevoked = Events.On('replica-access-revoked', event => onProjectChange(event.data));
  emitter.on(projectDataChangedEvent, onProjectChange);
  emitter.on('activity-subscription-changed', onProjectChange);
  emitter.on('update-checkpoints', onCheckpoints);
  emitter.on('refresh-browser', onCheckpoints);
  emitter.on('update-root-data', onCheckpoints);
});
onUnmounted(() => {
  generation++;
  clearTimeout(searchTimer);
  stopReplica?.();
  stopRevoked?.();
  emitter.off(projectDataChangedEvent, onProjectChange);
  emitter.off('activity-subscription-changed', onProjectChange);
  emitter.off('update-checkpoints', onCheckpoints);
  emitter.off('refresh-browser', onCheckpoints);
  emitter.off('update-root-data', onCheckpoints);
});
</script>

<style scoped>
.project-timeline {
  --dashboard-row-height: 44px;
  color: var(--text);
  display: flex;
  flex-direction: column;
  height: 100%;
  min-height: 0;
  width: 100%;
  box-sizing: border-box;
  overflow: hidden;
}
.timeline-controls {
  box-sizing: border-box;
  flex-shrink: 0;
  height: 50px;
  padding: .5rem .65rem;
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: .35rem;
}
.timeline-search {
  flex: 1;
  min-width: 0;
}
.timeline-settings-row {
  box-sizing: border-box;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: .5rem;
  padding: 0 .65rem .45rem;
}
.timeline-type-filter {
  flex: 1;
  min-width: 0;
}
.timeline-body {
  flex: 1;
  min-height: 0;
  width: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.timeline-skeleton-wrap {
  flex: 1;
  min-height: 0;
  width: 100%;
  box-sizing: border-box;
  overflow: hidden;
  padding: .35rem .25rem;
}
.timeline-list {
  flex: 1;
  width: 100%;
  box-sizing: border-box;
  scrollbar-gutter: stable;
  display: flex;
  flex-direction: column;
  gap: .5rem;
  overflow-y: auto;
  min-height: 0;
  padding: .35rem .25rem .75rem;
}
.activity-group {
  display: flex;
  flex-direction: column;
}
.timeline-card {
  background-color: var(--surface-2);
  border-radius: var(--large-radius);
  outline: var(--transparent-line);
  outline-offset: -1px;
  padding: .45rem .65rem;
  transition: border-radius .2s ease-in-out, background-color .2s ease-in-out;
}
.timeline-card:hover,
.timeline-card:focus-within {
  border-radius: var(--normal-radius);
  background-color: var(--surface-3);
}
.activity-actor-name {
  font-weight: 600;
}
.activity-actor-avatar {
  width: 26px;
  height: 26px;
  border-radius: 50%;
  object-fit: cover;
  flex-shrink: 0;
  border: 1px solid var(--surface-4);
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
.activity-group-collapse {
  display: grid;
  grid-template-rows: 0fr;
  opacity: 0;
  transition: grid-template-rows var(--motion-duration-layout) var(--motion-easing-layout),
    opacity var(--motion-duration-standard) ease;
}
.activity-group-collapse.is-expanded {
  grid-template-rows: 1fr;
  opacity: 1;
}
.activity-group-clip {
  min-height: 0;
  overflow: hidden;
}
.activity-group-items {
  margin: .45rem 0 .15rem .9rem;
  padding-left: .9rem;
  border-left: 2px solid var(--surface-4);
  display: flex;
  flex-direction: column;
  gap: .4rem;
}
.timeline-day-group {
  display: flex;
  flex-direction: column;
  gap: .4rem;
}
.timeline-rail-chronological {
  margin-left: .45rem;
  padding-left: .9rem;
  border-left: 2px solid var(--surface-4);
  display: flex;
  flex-direction: column;
  gap: .4rem;
}
.timeline-rail-item {
  position: relative;
}
.timeline-rail-item::before {
  content: '';
  position: absolute;
  top: 50%;
  left: calc(-.9rem - 5px);
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background-color: var(--surface-4);
  transform: translateY(-50%);
}
.activity-group-count {
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 500;
  color: var(--text-muted);
  font-variant-numeric: tabular-nums;
  background: var(--surface-3);
  border-radius: var(--pill-radius);
  min-width: 1rem;
  padding: .15rem .35rem;
  text-align: center;
}
[data-theme="dark"] .activity-group-count {
  background: var(--bg);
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
.timeline-notice {
  font-size: var(--font-size-interface);
  color: var(--text-muted);
  padding: .25rem .35rem;
}
.load-more-row {
  display: flex;
  justify-content: center;
  padding: .35rem 0;
}
</style>
