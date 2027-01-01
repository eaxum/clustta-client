<template>
  <div ref="tabRoot" class="header-tab-root"
    :class="{ 'fullwidth-header-tab-root': fullWidth, 'icon-header-tab-root': iconsOnly,
      'responsive-header-tab-root': responsiveTabs, 'compact-header-tab-root': compactTabs }">

    <div
      class="selection-indicator"
      :class="{ 'selection-indicator-ready': isIndicatorReady }"
      :style="indicatorStyle"
      aria-hidden="true"
    ></div>

    <div v-for="(dataType, index) in dataTypes" ref="tabElements" :key="dataType.id || dataType.name"
      :data-tab-key="dataType.id || dataType.name"
      role="button"
      :aria-label="[dataType.nameKey ? $t(dataType.nameKey) : utils.capitalizeStr(dataType.name), dataType.badgeLabel].filter(Boolean).join(', ')"
      v-tooltip="getTabTooltip(dataType, index)"
      @click="filterList(index, dataType.id || dataType.name)" class="tab-button"
      :class="{
        'selected-tab-button': selectedTab === (dataType.id || dataType.name),
        'fullwidth-tab-button': fullWidth,
        'has-count-badge': dataType.badgeCount > 0,
      }">
      <div class="tab-content">
        <img class="small-icons" :class="dataType.iconClass" :src="getAppIcon(dataType.icon)">
        <div v-if="!iconsOnly && (selectedTab === (dataType.id || dataType.name) || (fullWidth && !compactTabs))" class="selected-tab-button-text"> {{
          dataType.nameKey ? $t(dataType.nameKey) : utils.capitalizeStr(dataType.name) }}</div>
      </div>
      <span v-if="dataType.badgeCount > 0" class="tab-count-badge" aria-hidden="true">{{ dataType.badgeCount }}</span>
      <span v-else-if="dataType.hasAlert && selectedTab !== (dataType.id || dataType.name)" class="tab-alert-dot" aria-hidden="true"></span>
    </div>
    
  </div>
</template>

<script setup>

import { useIconStore } from '@/stores/icons';
const iconStore = useIconStore();

const getAppIcon = (iconName) => {
  const formattedIconName = getIconName(iconName)
  const icon = iconStore.getAppIcon(formattedIconName);
  return icon
};

const getIconName = (path) => {
  if (!path.includes('/') && !path.includes('.svg')) {
    return path;
  }
  return path.split('/').pop().replace('.svg', '');
};

import { computed, ref, onMounted, watch, nextTick, onBeforeUnmount } from 'vue';
import { useI18n } from 'vue-i18n';
import utils from '@/services/utils';

const { t } = useI18n();
const emit = defineEmits(['filter']);

const props = defineProps({
  dataTypes: { type: Array, default: () => [] },
  alertItems: {
    type: Function,
    default: (dummy) => {
      return dummy = { item: 0 }
    }
  },
  criticalItems: {
    type: Function,
    default: (dummy) => {
      return dummy = { item: 0 }
    }
  },
  useFunctions: { type: Boolean, default: false },
  forWorkspace: { type: Boolean, default: false },
  displayCount: { type: Boolean, default: true },
  fullWidth: { type: Boolean, default: false },
  compactBelow: { type: Number, default: 0 },
  iconsOnly: { type: Boolean, default: false },
  useSelected: { type: Boolean, default: false },
  useTooltip: { type: Boolean, default: false },
  selectedTab: { type: String, default: '' },
});

const filterIndex = ref(0);
const indicatorStyle = ref({ opacity: 0 });
const isIndicatorReady = ref(false);
const tabElements = ref([]);
const tabRoot = ref(null);
const tabWidth = ref(0);
const responsiveTabs = computed(() => props.fullWidth && !props.iconsOnly && props.compactBelow > 0);
const compactTabs = computed(() => responsiveTabs.value && tabWidth.value < props.compactBelow);

let resizeObserver = null;
let observedTabElement = null;

const observeSelectedTab = (selectedElement) => {
  if (!resizeObserver || observedTabElement === selectedElement) return;

  if (observedTabElement) resizeObserver.unobserve(observedTabElement);
  if (selectedElement) resizeObserver.observe(selectedElement);
  observedTabElement = selectedElement;
};

const updateSelectionIndicator = () => {
  if (!tabRoot.value) return;

  const selectedElement = tabElements.value.find((element) => {
    return element?.dataset?.tabKey === props.selectedTab;
  });

  observeSelectedTab(selectedElement);

  if (!selectedElement) {
    indicatorStyle.value = { opacity: 0 };
    return;
  }

  indicatorStyle.value = {
    width: `${selectedElement.offsetWidth}px`,
    height: `${selectedElement.offsetHeight}px`,
    opacity: 1,
    transform: `translate3d(${selectedElement.offsetLeft}px, ${selectedElement.offsetTop}px, 0)`,
  };
};

const scheduleSelectionIndicatorUpdate = async () => {
  await nextTick();
  updateSelectionIndicator();
};

const updateTabLayout = () => {
  if (!tabRoot.value) return;
  tabWidth.value = tabRoot.value.clientWidth;
  return scheduleSelectionIndicatorUpdate();
};

const getTabTooltip = (dataType, index) => {
  const showTooltip = props.selectedTab !== (dataType.id || dataType.name)
    || filterIndex.value !== index
    || props.iconsOnly
    || compactTabs.value;
  if (!showTooltip && !dataType.shortcut) return '';
  const text = dataType.nameKey ? t(dataType.nameKey) : utils.capitalizeStr(dataType.name);
  if (dataType.shortcut) return { text, shortcut: dataType.shortcut };
  return text;
};

const filterList = (index, dataType) => {
  highlightFilter(index);
  emit('filter', dataType);
};

const highlightFilter = (index) => {
  filterIndex.value = index;
};

watch(
  () => [props.selectedTab, props.fullWidth, props.iconsOnly, props.compactBelow],
  scheduleSelectionIndicatorUpdate,
);

watch(
  () => props.dataTypes,
  scheduleSelectionIndicatorUpdate,
  { deep: true },
);

onMounted(async () => {
  resizeObserver = new ResizeObserver(updateTabLayout);
  resizeObserver.observe(tabRoot.value);

  await updateTabLayout();

  requestAnimationFrame(() => {
    isIndicatorReady.value = true;
  });
});

onBeforeUnmount(() => {
  resizeObserver?.disconnect();
  observedTabElement = null;
});
</script>

<style scoped>
.header-tab-root {
  display: flex;
  flex-direction: row;
  box-sizing: border-box;
  width: 100%;
  justify-content: space-between;
  align-items: center;
  overflow: hidden;
  height: 34px;
  gap: .2rem;
  padding: .3rem 0;
  color: var(--text);
  position: relative;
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

.fullwidth-header-tab-root {
  width: max-content;
}

.icon-header-tab-root {
  width: min-content;
}

.responsive-header-tab-root {
  width: 100%;
  min-width: 0;
  flex: 1;
  justify-content: flex-start;
}

.compact-header-tab-root .tab-button:not(.selected-tab-button) {
  flex-shrink: 0;
}

.header-tab-container {
  align-items: center;
  display: flex;
  flex-direction: row;
  flex-wrap: wrap;
  flex-wrap: nowrap;
  box-sizing: border-box;
  /* width: 100%; */
  justify-content: space-evenly;
  overflow: hidden;
  border-radius: var(--small-radius);
  color: var(--text);
  padding: 1rem .3rem;
  gap: .5rem;
  overflow: hidden;
  background-color: goldenrod;
}

.fullwidth-header-tab-container {
  width: max-content;
}

.selected-tab-button-text {
  padding: .2rem .1rem;
  font-weight: 250;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.tab-button {
  position: relative;
  z-index: 1;
  box-sizing: border-box;
  cursor: pointer;
  display: flex;
  align-items: center;
  height: max-content;
  opacity: .5;
  justify-content: flex-start;
  padding: 5px .5rem;
  transition:
    background-color var(--motion-duration-layout) ease-out,
    opacity var(--motion-duration-layout) ease-out;
  border-radius: var(--large-radius);
  flex-shrink: 0;
}

.tab-button:not(.selected-tab-button):hover {
  background-color: var(--hover);
  opacity: 1;
}

.tab-button:active {
  /* background-color: #00000013; */
  opacity: 1;
}

.tab-button-pressed {
  box-sizing: border-box;
  background-color: rgba(0, 0, 0, 0.216);
  outline: solid 1px var(--border-strong);
  outline-offset: -1px;
}

.selected-tab-button {
  outline-offset: -1px;
  width: 100%;
  background-color: transparent;
  opacity: 1;
  transition: opacity var(--motion-duration-layout) ease-out;
  min-width: 0;
  flex-shrink: 1;
  overflow: hidden;
}

.fullwidth-tab-button {
  width: max-content;
}

.tab-content {
  display: flex;
  gap: .5rem;
  font-size: 14px;
  align-items: center;
  overflow: hidden;
}

.tab-alert-dot {
  width: 7px;
  height: 7px;
  flex-shrink: 0;
  margin-left: .35rem;
  border-radius: var(--pill-radius);
  background: var(--warning);
}

.tab-button.has-count-badge {
  opacity: 1;
}

.has-count-badge .tab-content {
  min-width: 0;
  transition: opacity var(--motion-duration-layout) ease-out;
}

.has-count-badge:not(.selected-tab-button):not(:hover) .tab-content {
  opacity: .5;
}

.tab-count-badge {
  flex-shrink: 0;
  margin-inline-start: .35rem;
  min-width: 1rem;
  padding: .15rem .35rem;
  border-radius: var(--pill-radius);
  background: var(--surface-2);
  color: var(--warning);
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  text-align: center;
}

[data-theme="dark"] .tab-count-badge {
  background: var(--bg);
}

.alert-items {
  overflow: hidden;
  width: 3px;
  height: 3px;
  background-color: #ecb603;
  border-radius: var(--tiny-radius);
  position: absolute;
  display: flex;
  align-items: center;
  justify-content: center;
  top: -3px;
  right: -3px;
  border-radius: var(--small-radius);
  padding: 3px;
  font-size: 12px;
  color: var(--text);
  /* outline-offset: -1px; */
}

.alert-items-with-text {
  outline: solid 1px rgb(236, 182, 3);
  width: 10px;
  height: 10px;
  top: -5px;
  right: -5px;

}

.critical-items {
  outline: solid 1px #bd2d2d;
  background-color: #bd2d2d;
}
</style>


