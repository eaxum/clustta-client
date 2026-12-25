<template>
  <div v-if="studio" class="header-widget">
    <div
      class="widget-circle"
      :class="{ 'studio-circle': studio.hosting_mode !== 'shared_personal' }"
      :style="studio.hosting_mode === 'shared_personal' ? { backgroundColor: profileColor(studio.owner_id) } : null"
      aria-hidden="true"
    >
      <img v-if="studioAvatarUrl" :class="{ 'no-filter': studio.hosting_mode !== 'shared_personal' }" :src="studioAvatarUrl" alt="" />
      <span v-else class="studio-initial">{{ studio.name?.charAt(0).toUpperCase() }}</span>
    </div>
    <div class="widget-copy">
      <h1 class="widget-hero" v-tooltip="studio.name">{{ studio.name }}</h1>
      <p class="widget-subtext">{{ $t('components.sidePane.projects') }}</p>
    </div>
  </div>
  <div v-else class="header-widget">
    <button v-if="widget.state.widget === 'message'" class="widget-circle avatar-button" type="button"
      :aria-label="$t('dashboard.openProfile')" v-tooltip="$t('dashboard.viewProfile')" @click="openProfile">
      <img :src="avatarUrl" alt="" />
    </button>
    <div v-else-if="widget.state.widget === 'date'" class="widget-circle date-circle" aria-hidden="true">{{ shortWeekday }}</div>
    <button v-else type="button" class="widget-circle timer-circle" :style="{ '--progress': `${widget.progress * 100}%` }"
      :aria-label="$t(widget.running ? 'dashboardWidgets.pause' : 'dashboardWidgets.start')"
      v-tooltip="$t(widget.running ? 'dashboardWidgets.pause' : 'dashboardWidgets.start')" @click="widget.toggleTimer()">
      <span class="timer-circle-inner"><img class="large-icons" :src="iconStore.getAppIcon('play-pause')" alt="" /></span>
    </button>
    <div class="widget-copy">
      <h1 class="widget-hero" :class="{ 'timer-hero': widget.state.widget === 'timer' }" v-tooltip="widget.state.widget === 'message' ? hero : ''">{{ hero }}</h1>
      <p class="widget-subtext" v-tooltip="widget.state.widget === 'message' ? subtext : ''">{{ subtext }}</p>
    </div>
    <div class="widget-actions">
      <ActionButton v-if="widget.state.widget === 'timer'" :icon="iconStore.getAppIcon('refresh')" :ariaLabel="$t('dashboardWidgets.reset')"
        v-tooltip="$t('dashboardWidgets.reset')" :buttonFunction="widget.resetTimer" :allowDeactivate="true" />
      <ActionButton :icon="iconStore.getAppIcon('plus-circle')" :ariaLabel="$t('dashboardWidgets.chooseWidget')"
        v-tooltip="$t('dashboardWidgets.chooseWidget')" :buttonFunction="openPicker" :allowDeactivate="true" />
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useDashboardWidgetStore } from '@/stores/dashboardWidget';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { usePlatformStore } from '@/stores/platform';
import { useProjectStore } from '@/stores/projects';
import { useUserStore } from '@/stores/users';
import { generateAvatar, generateStudioAvatar } from '@/lib/avatar';
import { formatDashboardDate, formatFocusTime } from '@/lib/dashboardWidgets';

const props = defineProps({
  studio: { type: Object, default: null },
});

const widget = useDashboardWidgetStore();
const users = useUserStore();
const projects = useProjectStore();
const platform = usePlatformStore();
const iconStore = useIconStore();
const modals = useDesktopModalStore();
const { t, locale } = useI18n();

const profileColor = (uuid) => {
  if (!uuid) return 'var(--surface-3)';
  return '#' + uuid.split('-')[0];
};

const studioAvatarUrl = computed(() => {
  if (!props.studio) return '';
  if (props.studio.hosting_mode === 'shared_personal') {
    return generateAvatar(props.studio.owner_id || props.studio.id);
  }
  return props.studio.logo || generateStudioAvatar(props.studio.id || props.studio.name) || '';
});

const avatarUrl = computed(() => {
  const photo = users.user?.photo;
  if (!photo) return generateAvatar(users.user?.id);
  return photo.startsWith('data:') || photo.startsWith('http') ? photo : `data:image/png;base64,${photo}`;
});

const date = computed(() => new Date(widget.now));
const shortWeekday = computed(() => new Intl.DateTimeFormat(locale.value, { weekday: 'short' }).format(date.value));
const hero = computed(() => {
  if (widget.state.widget === 'date') return formatDashboardDate(date.value, locale.value);
  if (widget.state.widget === 'timer') return formatFocusTime(widget.remaining);
  const name = users.user?.first_name || users.user?.username;
  return widget.state.message || (name ? t('dashboard.welcome', { name }) : t('dashboard.welcomeFallback'));
});

const subtext = computed(() => {
  if (widget.state.widget === 'date') {
    const month = new Intl.DateTimeFormat(locale.value, { month: 'long' }).format(date.value);
    const year = new Intl.DateTimeFormat(locale.value, { year: 'numeric' }).format(date.value);
    return `${month} · ${year}`;
  }
  if (widget.state.widget === 'timer') {
    const phase = t(widget.state.phase === 'focus' ? 'dashboardWidgets.focus' : 'dashboardWidgets.break');
    return `${phase} · ${t('dashboardWidgets.sessions', { count: widget.state.completed })}`;
  }
  return widget.state.subtext || t(platform.isWeb && !projects.hasWebAccessibleStudios ? 'dashboard.subtitleWebOnly' : 'dashboard.subtitle');
});

const openProfile = () => modals.setModalVisibility('userProfileModal', true);
const openPicker = () => modals.setModalVisibility('dashboardWidgetModal', true);
</script>

<style scoped>
.header-widget {
  display: flex;
  align-items: center;
  gap: .85rem;
  min-width: 0;
  flex: 1;
}

.widget-circle {
  width: 44px;
  height: 44px;
  border-radius: 50%;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--surface-1);
  border: 2px solid var(--surface-3);
  color: var(--text);
  padding: 0;
  flex-shrink: 0;
  overflow: hidden;
}

.avatar-button, .timer-circle {
  cursor: pointer;
}

.avatar-button:hover, .timer-circle:hover {
  border-color: var(--accent);
}

.avatar-button img,
.widget-circle img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.studio-circle {
  border-radius: var(--normal-radius);
}

.studio-initial {
  font-size: calc(var(--font-size-interface) + 4px);
  font-weight: 600;
}

.date-circle {
  font-size: var(--font-size-compact);
  font-weight: 600;
  text-transform: uppercase;
}

.timer-circle {
  background: conic-gradient(var(--accent) var(--progress), var(--surface-4) 0);
}

.timer-circle-inner {
  width: 34px;
  height: 34px;
  display: grid;
  place-items: center;
  border-radius: 50%;
  background: var(--surface-1);
}

.widget-copy {
  min-width: 0;
}

.widget-hero {
  margin: 0;
  font-size: calc(var(--font-size-interface) + 8px);
  font-weight: 600;
  line-height: 1.35;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.timer-hero {
  font-variant-numeric: tabular-nums;
}

.widget-subtext {
  margin: .15rem 0 0;
  font-size: var(--font-size-compact);
  font-weight: 400;
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.widget-actions {
  display: flex;
  align-items: center;
  flex-shrink: 0;
  opacity: 0;
  pointer-events: none;
  transition: opacity var(--motion-duration-fast) ease;
}

.header-widget:hover .widget-actions,
.header-widget:focus-within .widget-actions {
  opacity: 1;
  pointer-events: auto;
}

@media (hover: none) {
  .widget-actions {
    opacity: 1;
    pointer-events: auto;
  }
}
</style>
