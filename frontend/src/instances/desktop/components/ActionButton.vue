<template>
  <span v-stop-propagation @click="handleClick" @keydown.enter.prevent="handleClick" @keydown.space.prevent="handleClick"
    @mouseleave="handleMouseLeave" :style="{ backgroundColor: color }" :class="{
    'button-background': useBackground, 'alert-background': isAlert, 'full-width': fullWidth, 'outline': useOutline, 'icon-after': iconAfter, 'centered':
      centered, 'button-active': isActive, 'is-inactive': isInactive, 'is-disabled': isDead, 'plain-background' : plainBackground, 'use-alert': useAlert, 'use-danger': useDanger, 'use-go': useGo,
    'force-light': forceIconColor === 'light', 'force-dark': forceIconColor === 'dark', 'has-custom-icon': (emoji || customIconUrl) && iconAfter, 'has-shortcut': shortcut, 'is-mini': isMini,
    'inline-confirm': confirming,
  }" class="action-button" ref="buttonRef" role="button" :tabindex="isDead ? -1 : 0"
    :aria-label="ariaLabel || label" :aria-disabled="isDead || isInactive">
    <Teleport to="#app">
      <div v-if="showIndicator && buttonPosition" class="filter-button-indicator" :style="indicatorStyle"></div>
    </Teleport>
    <span v-if="emoji" class="button-emoji no-cursor no-filter">{{ decodeEmoji(emoji) }}</span>
    <img v-else-if="customIconUrl" class="small-icons no-cursor"  :class="{ 'no-filter' : noFilter}" :src="customIconUrl" @error="handleIconError">
    <img v-else-if="showIcon && !iconAfter" class="small-icons no-cursor" :class="{ 'no-filter' : noFilter, 'loading-icon' : isLoading, 'loading-icon-reverse' : reverseLoading }" :src="displayedIcon" @error="handleIconError">
    <div v-if="showLabel || label" class="small-icons button-label no-cursor" :class="{ 'label-force-light': forceIconColor === 'light', 'label-force-dark': forceIconColor === 'dark' }">{{ displayedLabel }}</div>
    <slot name="trailing">
      <ShortcutBadge v-if="shortcut && (showLabel || label)" :shortcut="shortcut" />
    </slot>
    <img v-if="showIcon && iconAfter" class="small-icons no-cursor" :class="{ 'no-filter' : noFilter }" :src="displayedIcon" @error="handleIconError">
  </span>
</template>

<script setup>
import { computed, ref, onMounted, onBeforeUnmount, watch } from 'vue';
import { decodeEmoji } from '@/services/utils';
import { useI18n } from 'vue-i18n';
import { useStageStore } from '@/stores/stages';
import { useNotificationStore } from '@/stores/notifications';
import { useMenu } from '@/stores/menu';
import ShortcutBadge from '@/instances/desktop/components/ShortcutBadge.vue';
import { useIconStore } from '@/stores/icons';

const stage = useStageStore();
const notificationStore = useNotificationStore();
const menu = useMenu();
const { t } = useI18n();
const iconStore = useIconStore();

const handleIconError = (event) => {
  const target = event?.target;
  if (!target) return;
  const fallbackSrc = iconStore.getAppIcon('tag');
  if (target.getAttribute('src') === fallbackSrc) return;
  target.src = fallbackSrc;
};


const props = defineProps({
  icon: String,
  confirmIcon: { type: String, default: '' },
  label: String,
  color: String,
  emoji: { type: String, default: '' },
  customIconUrl: { type: String, default: '' },
  buttonFunction: Function,
  confirmInline: { type: Boolean, default: false },
  confirmationId: { type: String, default: '' },
  confirmLabel: { type: String, default: '' },
  noFilter: { type: Boolean, default: false },
  showIcon: { type: Boolean, default: true },
  smallIcons: { type: Boolean, default: false },
  showLabel: { type: Boolean, default: false },
  iconAfter: { type: Boolean, default: false },
  plainBackground: { type: Boolean, default: false },
  useOutline: { type: Boolean, default: false },
  centered: { type: Boolean, default: false },
  useBackground: { type: Boolean, default: false },
  isAlert: { type: Boolean, default: false },
  isLoading: { type: Boolean, default: false },
  reverseLoading: { type: Boolean, default: false },
  useAlert: { type: Boolean, default: false },
  useDanger: { type: Boolean, default: false },
  useGo: { type: Boolean, default: false },
  isInactive: { type: Boolean, default: false },
  isDisabled: { type: Boolean, default: false },
  isActive: { type: Boolean, default: false },
  isMini: { type: Boolean, default: false },
  fullWidth: { type: Boolean, default: false },
  allowDeactivate: { type: Boolean, default: false },
  showIndicator: { type: Boolean, default: false },
  shortcut: { type: [String, Array], default: '' },
  forceIconColor: { type: String, default: '', validator: (value) => ['', 'light', 'dark'].includes(value) },
  ariaLabel: { type: String, default: '' },

});

const isDead = computed(() => {
  // Check if write operation is active
  const writeOperationActive = notificationStore.progress.running && 
                                notificationStore.progress.operationType === 'write';
  
  // Button is disabled if:
  // 1. Explicitly disabled via prop, OR
  // 2. Stage operation is active, OR  
  // 3. Write operation is running (unless allowDeactivate is true)
  const notEnabled = props.isDisabled || 
                     stage.operationActive || 
                     writeOperationActive;
  
  return notEnabled && !props.allowDeactivate;
})

const confirmationId = computed(() => props.confirmationId || props.label);
const confirming = computed(() => (
  props.confirmInline && menu.inlineConfirmationId === confirmationId.value
));
const displayedLabel = computed(() => (
  confirming.value ? props.confirmLabel || t('common.confirm') : props.label
));
const displayedIcon = computed(() => (
  confirming.value && props.confirmIcon ? props.confirmIcon : props.icon
));

const handleClick = async (event) => {
  if (isDead.value || props.isInactive) return;
  if (props.confirmInline && !confirming.value) {
    menu.setInlineConfirmation(confirmationId.value);
    return;
  }
  try {
    await props.buttonFunction?.(event);
  } finally {
    menu.clearInlineConfirmation(confirmationId.value);
  }
};

const handleMouseLeave = () => {
  if (!confirming.value) return;
  menu.clearInlineConfirmation(confirmationId.value);
};

const buttonRef = ref(null);
const buttonPosition = ref(null);

const updatePosition = () => {
  if (buttonRef.value && props.showIndicator) {
    const rect = buttonRef.value.getBoundingClientRect();
    buttonPosition.value = {
      top: rect.top,
      right: window.innerWidth - rect.right + 1
    };
  }
};

const indicatorStyle = computed(() => {
  if (!buttonPosition.value) return {};
  return {
    top: `${buttonPosition.value.top}px`,
    right: `${buttonPosition.value.right}px`
  };
});

watch(() => props.showIndicator, (newVal) => {
  if (newVal) {
    updatePosition();
  }
});

onMounted(() => {
  if (props.showIndicator) {
    updatePosition();
    window.addEventListener('scroll', updatePosition, true);
    window.addEventListener('resize', updatePosition);
  }
});

onBeforeUnmount(() => {
  window.removeEventListener('scroll', updatePosition, true);
  window.removeEventListener('resize', updatePosition);
});

</script>

<style scoped>
@import "@/assets/desktop.css";

@keyframes loadingRotate {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

.loading-icon {
  width: 20px;
  height: 20px;
  padding: 0;
  overflow: hidden;
  animation: loadingRotate .5s linear infinite;
}

@keyframes loadingRotateReverse {
  from {
    transform: rotate(360deg);
  }
  to {
    transform: rotate(0deg);
  }
}

.loading-icon-reverse {
  width: 20px;
  height: 20px;
  padding: 0;
  overflow: hidden;
  animation: loadingRotateReverse .5s linear infinite;
}

.chevron {
  pointer-events: none;
  height: 10px;
  min-width: 10px;
  transition: all .1s ease-in;
}

.action-button {
  overflow: hidden;
  background-color: transparent;
  text-align: center;
  font-size: var(--font-size-interface);
  line-height: 1;
  background-color: transparent;
  color: var(--text);
  position: relative;
  border-radius: var(--small-radius);
  border-radius: var(--small-radius);
  box-sizing: border-box;
  cursor: pointer;
  display: flex;
  align-items: center;
  padding: .3rem;
  height: max-content;
  width: max-content;
  min-width: max-content;
  min-height: max-content;
  transition: border-radius 0.3s ease;
  opacity: .8;
  border-radius: var(--normal-radius);
}

/* [data-theme="dark"] .action-button:hover{
  background-color: #ffffff15;
  background-color: var(--hover);
} */

[data-theme="dark"] .action-button:active {
  background-color: #00000013;
}

.action-button:hover {
  /* background-color: #09ff09bc; */
  background-color: var(--hover);
}

.action-button:active {
  background-color: rgba(0, 0, 0, 0.11);
}

.action-button-pressed {
  box-sizing: border-box;
  background-color: rgba(0, 0, 0, 0.216);
  outline: solid 1px var(--border-strong);
  outline-offset: -1px;
}

.button-background {
  background-color: rgb(44, 117, 226);
  /* padding: .3rem 1rem; */
  outline: var(--transparent-line);
  outline-offset: -1px;
}

.plain-background {
  background-color: var(--surface-3);
  background-color: rgba(0, 0, 0, 0.562);
  outline: 0px;
}

.button-background:hover {
  background-color: rgb(78, 137, 226);
  border-radius: var(--small-radius);
}

.alert-background {
  background-color: rgb(238, 92, 8);
}

.alert-background:hover {
  background-color: rgb(238, 101, 21);
}

.full-width {
  /* background-color: red; */
  /* padding: 1.2rem .5rem; */
  width: 100%;
}

.outline {
  outline: var(--transparent-line);
  outline-offset: -1px;
  padding-right: .5rem;
  padding-left: .5rem;

}

.icon-after {
  justify-content: space-between;
}

.has-custom-icon .button-label {
  flex: 1;
  text-align: left;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.centered {
  justify-content: space-around;
}

.button-active {
  background-color: var(--surface-3);
  outline: var(--transparent-line);
}

.button-active:hover {
  background-color: var(--surface-3);
  border-radius: var(--small-radius);
}

.no-cursor {
  pointer-events: none;
}

.button-label{
  font-weight: 350 ;
}

.has-shortcut .button-label {
  flex: 1;
  text-align: left;
}

[data-theme="dark"] .button-label{
  font-weight: 200 ;
}

.is-inactive {
  pointer-events: none;
}

.is-disabled{
  opacity: .5;
}

.is-mini {
  padding: 0;
}

.is-mini img {
  width: 12px;
  height: 12px;
  min-width: 12px;
  min-height: 12px;
}

.button-emoji {
  font-size: 18px;
  line-height: 1;
  min-width: 20px;
  text-align: center;
}

.button-custom-icon {
  width: 20px;
  min-width: 20px;
  height: 20px;
  border-radius: var(--tiny-radius);
  object-fit: cover;
}

[data-theme="dark"] .use-alert img {
  filter: brightness(0) saturate(100%) invert(88%) sepia(45%) saturate(566%) hue-rotate(359deg) brightness(97%) contrast(92%);
}

.use-alert img {
  filter: brightness(0) saturate(100%) invert(60%) sepia(72%) saturate(489%) hue-rotate(1deg) brightness(92%) contrast(90%);
}

[data-theme="dark"] .use-danger img {
  filter: brightness(0) saturate(100%) invert(18%) sepia(95%) saturate(7471%) hue-rotate(347deg) brightness(88%) contrast(93%);
}

.use-danger img {
  filter: brightness(0) saturate(100%) invert(18%) sepia(95%) saturate(7471%) hue-rotate(347deg) brightness(88%) contrast(93%);
}

[data-theme="dark"] .use-go img {
  filter: brightness(0) saturate(100%) invert(50%) sepia(74%) saturate(486%) hue-rotate(75deg) brightness(96%) contrast(87%);
}

.use-go img {
  filter: brightness(0) saturate(100%) invert(50%) sepia(74%) saturate(486%) hue-rotate(75deg) brightness(96%) contrast(87%);
}

.inline-confirm,
.inline-confirm:hover {
  background-color: var(--danger) !important;
  color: white !important;
  opacity: 1;
}

.inline-confirm .button-label {
  color: white !important;
}

.inline-confirm img,
[data-theme="dark"] .inline-confirm img {
  filter: none !important;
}

/* Force icon/label color regardless of theme */
.force-light img {
  filter: brightness(0) invert(1) !important;
}

.label-force-light {
  color: white !important;
}

.force-dark img {
  filter: brightness(0) !important;
}

.label-force-dark {
  color: var(--surface-1) !important;
}

</style>

<style>
.filter-button-indicator {
  overflow: hidden;
  width: 7px;
  height: 7px;
  position: fixed;
  border-radius: var(--small-radius);
  outline: solid 1px var(--attention);
  background-color: var(--attention);
  z-index: 1;
  pointer-events: none;
}
</style>

