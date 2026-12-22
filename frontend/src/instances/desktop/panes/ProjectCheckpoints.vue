<template>
  <div class="general-pane-header checkpoints-header">
    <SearchBar class="checkpoints-search" v-model="searchQuery" :placeholder="$t('placeholders.searchByMessageOrAuthor')" @clear="clearSearch" />
    <ActionButton
      :icon="getAppIcon('refresh')"
      :ariaLabel="$t('common.refresh')"
      v-tooltip="$t('common.refresh')"
      :buttonFunction="handleRefresh"
    />
  </div>

  <div class="general-pane-root">
    <CheckpointListSkeleton v-if="projectCheckpointsLoading" />

    <div v-else-if="groupedCheckpoints.length" ref="checkpointList" id="checkpointList" class="checkpoint-list-container"
      v-stop-propagation>
      <TimelineGroup v-for="(group, groupIndex) in groupedCheckpoints" :key="group.key" :group="group"
        :expandedId="expandedId" :isFirstGroup="groupIndex === 0"
        :isLastGroup="groupIndex === groupedCheckpoints.length - 1"
        @updateExpanded="updateExpanded" />
      <div v-if="hasMoreCheckpoints" class="load-more-row">
        <ActionButton
          :icon="getAppIcon('chevron-down')"
          :label="$t('panes.timelineMore')"
          :useOutline="true"
          :useBackground="false"
          :buttonFunction="loadMoreCheckpoints"
        />
      </div>
    </div>

    <PageState v-else :message="message()" :illustration="illustration()" />

  </div>
</template>

<script setup>
// imports
import { computed, onUnmounted, ref, watch, watchEffect } from 'vue';
import { useI18n } from 'vue-i18n';
import { v4 as uuidv4 } from 'uuid';

// services
import { CheckpointService } from '@/services';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import CheckpointListSkeleton from '@/instances/common/components/CheckpointListSkeleton.vue';
import PageState from '@/instances/common/components/PageState.vue';
import SearchBar from '@/instances/desktop/components/SearchBar.vue';
import TimelineGroup from '@/instances/desktop/components/TimelineGroup.vue';

// store imports
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useUserStore } from '@/stores/users';

const props = defineProps({ project: { type: Object, default: null } });
const emit = defineEmits(['refresh']);

// stores
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const userStore = useUserStore();

const { t, locale } = useI18n();
const getAppIcon = name => iconStore.getAppIcon(name);
const targetUri = computed(() => props.project?.uri || projectStore.activeProject?.uri || '');
let requestGeneration = 0;

const CHECKPOINT_PAGE_SIZE = 50;

// refs
const checkpointList = ref(null);
const expandedId = ref('');
const modalContainer = ref(null);
const projectCheckpoints = ref([]);
const projectCheckpointsLoading = ref(true);
const searchQuery = ref('');
const visibleCount = ref(CHECKPOINT_PAGE_SIZE);

// methods

// Clears the search query.
const clearSearch = () => {
  searchQuery.value = '';
};

// Returns the group key label for a given checkpoint date.
const getGroupKey = (dateStr, now) => {
  const date = new Date(dateStr);
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  const diffDays = Math.floor((today - new Date(date.getFullYear(), date.getMonth(), date.getDate())) / (1000 * 60 * 60 * 24));

  if (diffDays === 0) return { key: 'today', label: t('checkpointGroups.today') };
  if (diffDays === 1) return { key: 'yesterday', label: t('checkpointGroups.yesterday') };
  if (diffDays < 5) {
    const dayName = date.toLocaleDateString(locale.value, { weekday: 'long' });
    return { key: `day-${diffDays}`, label: dayName };
  }
  if (diffDays < 12) return { key: 'last-week', label: t('checkpointGroups.lastWeek') };
  if (diffDays < 19) return { key: '2-weeks-ago', label: t('checkpointGroups.twoWeeksAgo') };
  if (diffDays < 26) return { key: '3-weeks-ago', label: t('checkpointGroups.threeWeeksAgo') };

  const monthYear = date.toLocaleDateString(locale.value, { month: 'long', year: 'numeric' });
  return { key: `month-${date.getFullYear()}-${date.getMonth()}`, label: monthYear };
};

// Returns the illustration path for the empty state.
const illustration = () => '/page-states/checkpoints.png';

// Returns the message for the empty state.
const message = () => {
  if (searchQuery.value) return t('panes.noCheckpointsMatchSearch');
  return t('panes.noCheckpointsInProject');
};

// Updates the expanded checkpoint ID.
const updateExpanded = (id) => {
  expandedId.value = id;
};

// computed properties

// Filters checkpoints by search query.
const filteredCheckpoints = computed(() => {
  const now = new Date();
  if (!searchQuery.value) return projectCheckpoints.value;
  const query = searchQuery.value.toLowerCase();
  return projectCheckpoints.value.filter(checkpoint => {
    const { label } = getGroupKey(checkpoint.created_at, now);
    return checkpoint.comment?.toLowerCase().includes(query) ||
      checkpoint.author_name?.toLowerCase().includes(query) ||
      label.toLowerCase().includes(query);
  });
});

const hasMoreCheckpoints = computed(() => filteredCheckpoints.value.length > visibleCount.value);

const loadMoreCheckpoints = () => {
  visibleCount.value += CHECKPOINT_PAGE_SIZE;
};

// Groups the visible page of checkpoints by date tier.
const groupedCheckpoints = computed(() => {
  const now = new Date();
  const items = filteredCheckpoints.value.slice(0, visibleCount.value);

  const groups = new Map();
  for (const cp of items) {
    const { key, label } = getGroupKey(cp.created_at, now);
    if (!groups.has(key)) {
      groups.set(key, { key, label, items: [] });
    }
    groups.get(key).items.push(cp);
  }
  return [...groups.values()];
});

watch(searchQuery, () => {
  visibleCount.value = CHECKPOINT_PAGE_SIZE;
});

// watchers
watchEffect(() => {
  if (modalContainer.value) {
    menu.clickOutsideMask = modalContainer.value;
  }
});

const loadCheckpoints = async (uri) => {
  const current = ++requestGeneration;
  projectCheckpoints.value = [];
  visibleCount.value = CHECKPOINT_PAGE_SIZE;
  if (!uri) {
    projectCheckpointsLoading.value = false;
    return;
  }
  projectCheckpointsLoading.value = true;
  try {
    const response = await CheckpointService.GetTimeline(uri);
    if (requestGeneration !== current) return;
    const timelineData = [];
    const userCache = {};
    for (const item of response || []) {
      const authorId = item.author_id;
      if (!userCache[authorId]) {
        userCache[authorId] = await userStore.getUserData(authorId);
        if (requestGeneration !== current) return;
      }
      const author = userCache[authorId];
      if (!author) continue;
      timelineData.push({
        created_at: item.created_at,
        asset_paths: item.asset_paths ?? [],
        extensions: item.extensions ?? [],
        group_id: item.group_id,
        tags: item.tags ?? [],
        follower_count: item.follower_count ?? 0,
        comment: item.comment,
        author_id: item.author_id,
        preview: item.preview,
        author_name: `${author.first_name} ${author.last_name}`,
        author_profile: author.photo || '',
        avatarColor: userStore.userProfileColor(authorId),
      });
    }
    if (requestGeneration !== current) return;
    projectCheckpoints.value = timelineData;
    projectCheckpointsLoading.value = false;
  } catch (error) {
    if (requestGeneration !== current) return;
    projectCheckpointsLoading.value = false;
    notificationStore.errorNotification(
      t('notifications.errorLoadingTimeline'), error
    );
  }
};

const handleRefresh = () => {
  loadCheckpoints(targetUri.value);
  emit('refresh');
};

watch(targetUri, (uri) => {
  loadCheckpoints(uri);
}, { immediate: true });

onUnmounted(() => {
  requestGeneration++;
});

</script>

<style scoped>

.checkpoints-header {
  box-sizing: border-box;
  flex-shrink: 0;
  padding: .5rem .65rem;
  gap: .35rem;
}

.checkpoints-search {
  flex: 1;
  min-width: 0;
}

.checkpoint-list-container {
  width: 100%;
  height: 100%;
  box-sizing: border-box;
  scrollbar-gutter: stable;
  display: flex;
  flex-direction: column;
  gap: 0;
  overflow: hidden;
  overflow-y: scroll;
  border-radius: var(--small-radius);
  padding-right: 5px;
  padding-bottom: 1rem;
  /* background-color: red; */
}

.checkpoint-list-container::-webkit-scrollbar {
  width: 4px;
}

.checkpoint-list-container::-webkit-scrollbar-thumb {
  border-radius: var(--small-radius);
  background-color: rgba(255, 255, 255, 0.295);
}

.checkpoint-list-container::-webkit-scrollbar-track {
  border-radius: var(--small-radius);
  /* background-color: rgba(0, 0, 0, 0.295); */
}

.load-more-row {
  display: flex;
  justify-content: center;
  padding: .5rem 0;
}
</style>


