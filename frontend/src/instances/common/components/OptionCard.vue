<template>
  <div class="option-card" :class="{ 'option-card-selected': selected, 'option-card-expanded': isExpanded }" @click="handleClick">
    <div class="option-card-main">

      <div v-if="selectable" class="option-radio" :class="{ 'option-radio-selected': selected }">
        <div v-if="selected" class="option-radio-dot"></div>
      </div>

      <div v-if="icon" class="option-icon-container">
        <img :src="icon" class="large-icons option-icon" />
      </div>

      <div class="option-content">
        <div class="option-title display-font">{{ title }}</div>
        <div class="option-description">{{ description }}</div>
      </div>

      <div class="option-action" :class="{ 'is-loading': loading }">
        <ActionButton v-if="loading" :icon="loadingIcon" :isLoading="true" :showLabel="false" :noFilter="true" />
        <div v-else-if="expandable && selected" @click.stop="isExpanded = !isExpanded">
          <ActionButton :isInactive="true" :icon="isExpanded ? expandIcon : collapseIcon" />
        </div>
        <ActionButton v-else :isInactive="true" :icon="chevronIcon" />
      </div>

    </div>

    <div v-if="expandable && isExpanded && selected" class="option-expand" @click.stop>
      <slot name="details"></slot>
    </div>
  </div>
</template>

<script setup>
// imports
import { ref, watch } from 'vue';

// components
import ActionButton from '@/instances/desktop/components/ActionButton.vue';

// stores
import { useIconStore } from '@/stores/icons';
const iconStore = useIconStore();

// props
const props = defineProps({
  icon: { type: String, default: '' },
  title: { type: String, required: true },
  description: { type: String, default: '' },
  selectable: { type: Boolean, default: false },
  selected: { type: Boolean, default: false },
  expandable: { type: Boolean, default: false },
  autoExpand: { type: Boolean, default: false },
  loading: { type: Boolean, default: false },
});

// emits
const emit = defineEmits(['select']);

// refs
const isExpanded = ref(props.expandable && props.autoExpand && props.selected);

// computed icons
const chevronIcon = iconStore.getAppIcon('chevron-right');
const collapseIcon = iconStore.getAppIcon('chevron-up');
const expandIcon = iconStore.getAppIcon('chevron-down');
const loadingIcon = iconStore.getAppIcon('loading');

// methods

// Handles clicking the card.
const handleClick = () => {
  if (props.selectable) {
    if (!props.selected) {
      isExpanded.value = false;
      emit('select');
    }
  } else {
    emit('select');
  }
};

// watchers
watch(() => props.selected, (val) => {
  isExpanded.value = Boolean(val && props.expandable && props.autoExpand);
});
</script>

<style scoped>
.option-card {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  border-radius: var(--very-large-radius);
  background-color: var(--bg);
  outline: var(--transparent-line);
  outline-offset: -1px;
  cursor: pointer;
  transition: border-color 0.2s, background-color 0.2s, border-radius 0.2s;
  overflow: hidden;
}

.option-card:hover {
  border-color: var(--accent);
  border-radius: var(--large-radius);
  box-shadow: 0 0px 4px rgba(0, 0, 0, 0.1);
}

.option-card-selected {
  outline: 1px solid var(--accent);
  border-radius: var(--large-radius);
}

.option-card-main {
  display: flex;
  align-items: center;
  gap: 1rem;
  padding: 1rem 1.25rem;
}

.option-radio {
  width: 16px;
  height: 16px;
  min-width: 16px;
  border-radius: 50%;
  border: 2px solid var(--surface-4);
  display: flex;
  align-items: center;
  justify-content: center;
  transition: border-color 0.2s;
}

.option-radio-selected {
  border-color: var(--accent);
}

.option-radio-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background-color: var(--accent);
}

.option-icon-container {
  display: flex;
  align-items: center;
  justify-content: center;
  min-width: 40px;
  min-height: 40px;
  max-width: 40px;
  max-height: 40px;
}

.option-icon {
  width: 32px;
  height: 32px;
  opacity: .5;
}

.option-content {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 0.15rem;
  min-width: 0;
}

.option-title {
  font-size: 0.95rem;
  font-weight: 600;
  color: var(--text);
  line-height: 120%;
}

.option-description {
  font-size: 0.8rem;
  color: var(--text);
  opacity: 0.55;
  font-weight: 300;
  line-height: 130%;
}

.option-action {
  display: flex;
  align-items: center;
  opacity: 0;
  transition: opacity .5s;
}

.option-card:hover .option-action,
.option-action.is-loading {
  opacity: 1;
}

.option-expand {
  padding: 0 1.25rem 1rem;
  cursor: default;
}
</style>
