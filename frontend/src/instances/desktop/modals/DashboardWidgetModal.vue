<template>
  <div class="modal-container dashboard-widget-modal" v-stop-propagation>
    <HeaderArea :title="$t('dashboardWidgets.chooseWidget')" icon="squares-plus" />
    <div class="general-container widget-options">
      <OptionCard
        v-for="option in options"
        :key="option.id"
        :title="$t(`dashboardWidgets.${option.id}`)"
        :description="$t(`dashboardWidgets.${option.id}Description`)"
        :icon="iconStore.getAppIcon(option.icon)"
        :selectable="true"
        :selected="selected === option.id"
        :expandable="option.id === 'timer'"
        :autoExpand="option.id === 'timer'"
        tabindex="0"
        role="button"
        @select="selected = option.id"
        @keydown.enter.self.prevent="selected = option.id"
      >
        <template v-if="option.id === 'timer'" #details>
          <div class="timer-carousel">
            <div class="timer-carousel-row">
              <ActionButton
                :icon="iconStore.getAppIcon('chevron-left')"
                :ariaLabel="$t('dashboardWidgets.previousPreset')"
                v-tooltip="$t('dashboardWidgets.previousPreset')"
                :buttonFunction="() => stepPreset(-1)"
                :allowDeactivate="true"
              />
              <div class="timer-carousel-slide">
                <div class="timer-preset-title">{{ $t(activePreset.labelKey) }}</div>
                <div v-if="activePreset.id !== 'custom'" class="timer-preset-summary">
                  {{ $t('dashboardWidgets.timerPresetSummary', { focus: activePreset.focusMinutes, break: activePreset.breakMinutes }) }}
                </div>
                <div v-else class="timer-fields">
                  <label>
                    <span>{{ $t('dashboardWidgets.focusMinutes') }}</span>
                    <input v-model.number="focusMinutes" type="number" min="1" :max="MAX_FOCUS_MINUTES" />
                  </label>
                  <label>
                    <span>{{ $t('dashboardWidgets.breakMinutes') }}</span>
                    <input v-model.number="breakMinutes" type="number" min="1" :max="MAX_BREAK_MINUTES" />
                  </label>
                </div>
              </div>
              <ActionButton
                :icon="iconStore.getAppIcon('chevron-right')"
                :ariaLabel="$t('dashboardWidgets.nextPreset')"
                v-tooltip="$t('dashboardWidgets.nextPreset')"
                :buttonFunction="() => stepPreset(1)"
                :allowDeactivate="true"
              />
            </div>
            <div class="timer-carousel-dots" role="tablist">
              <button
                v-for="(preset, index) in FOCUS_TIMER_PRESETS"
                :key="preset.id"
                type="button"
                class="timer-carousel-dot"
                :class="{ 'is-active': index === presetIndex }"
                :aria-label="$t(preset.labelKey)"
                :aria-selected="index === presetIndex"
                role="tab"
                @click="selectPreset(index)"
              />
            </div>
          </div>
        </template>
      </OptionCard>
      <div class="pop-up-actions">
        <GeneralButton :label="$t('common.cancel')" :colored="false" :buttonFunction="close" />
        <GeneralButton :label="$t('common.save')" :buttonFunction="save" :isActive="valid" />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, ref } from 'vue';
import HeaderArea from '@/instances/common/components/HeaderArea.vue';
import OptionCard from '@/instances/common/components/OptionCard.vue';
import GeneralButton from '@/instances/common/components/GeneralButton.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useDashboardWidgetStore } from '@/stores/dashboardWidget';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import {
  FOCUS_TIMER_PRESETS,
  MAX_FOCUS_MINUTES,
  MAX_BREAK_MINUTES,
  findFocusPresetIndex,
} from '@/lib/dashboardWidgets';

const widget = useDashboardWidgetStore();
const modals = useDesktopModalStore();
const iconStore = useIconStore();
const selected = ref(widget.state.widget);
const focusMinutes = ref(widget.state.focusMinutes);
const breakMinutes = ref(widget.state.breakMinutes);
const presetIndex = ref(findFocusPresetIndex(focusMinutes.value, breakMinutes.value));
const options = [
  { id: 'message', icon: 'person' },
  { id: 'date', icon: 'clock' },
  { id: 'timer', icon: 'play-pause' },
];

const activePreset = computed(() => FOCUS_TIMER_PRESETS[presetIndex.value]);
const valid = computed(() => (
  selected.value !== 'timer'
  || (Number.isInteger(focusMinutes.value)
    && focusMinutes.value >= 1
    && focusMinutes.value <= MAX_FOCUS_MINUTES
    && Number.isInteger(breakMinutes.value)
    && breakMinutes.value >= 1
    && breakMinutes.value <= MAX_BREAK_MINUTES)
));

const selectPreset = (index) => {
  const total = FOCUS_TIMER_PRESETS.length;
  const wrapped = ((index % total) + total) % total;
  presetIndex.value = wrapped;
  const preset = FOCUS_TIMER_PRESETS[wrapped];
  if (preset.focusMinutes !== null && preset.breakMinutes !== null) {
    focusMinutes.value = preset.focusMinutes;
    breakMinutes.value = preset.breakMinutes;
  }
};

const stepPreset = (delta) => selectPreset(presetIndex.value + delta);

const close = () => modals.disableAllModals();
const save = () => {
  if (!valid.value) return;
  widget.configure(selected.value, {
    focusMinutes: focusMinutes.value,
    breakMinutes: breakMinutes.value,
  });
  close();
};
</script>

<style scoped>

.dashboard-widget-modal {
  max-width: 480px;
  font-weight: 400;
}

.widget-options {
  width: 100%;
  align-items: stretch;
  color: var(--text);
  gap: .6rem;
}

.widget-options :deep(.option-title) {
  font-size: var(--font-size-emphasis);
  font-weight: 600;
}

.widget-options :deep(.option-description) {
  font-size: var(--font-size-interface);
  font-weight: 400;
}

.timer-carousel {
  display: flex;
  flex-direction: column;
  gap: .6rem;
  padding: .75rem;
  background: var(--surface-2);
  border: 1px solid var(--border);
  border-radius: var(--normal-radius);
}

.timer-carousel-row {
  display: flex;
  align-items: center;
  gap: .5rem;
}

.timer-carousel-slide {
  flex: 1;
  min-width: 0;
  text-align: center;
}

.timer-preset-title {
  font-size: var(--font-size-interface);
  font-weight: 600;
  color: var(--text);
}

.timer-preset-summary {
  margin-top: .2rem;
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 400;
  color: var(--text-muted);
}

.timer-fields {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: .6rem;
  margin-top: .5rem;
  text-align: left;
}

.timer-fields label {
  display: flex;
  flex-direction: column;
  gap: .25rem;
  min-width: 0;
  font-size: calc(var(--font-size-interface) - 2px);
  color: var(--text-muted);
}

.timer-fields input {
  width: 100%;
  box-sizing: border-box;
  border: 1px solid var(--border);
  border-radius: var(--small-radius);
  background: var(--surface-1);
  color: var(--text);
  font: inherit;
  padding: .45rem .55rem;
}

.timer-fields input:focus {
  outline: 1px solid var(--accent);
  border-color: var(--accent);
}

.timer-carousel-dots {
  display: flex;
  justify-content: center;
  align-items: center;
  gap: .4rem;
}

.timer-carousel-dot {
  width: 7px;
  height: 7px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: var(--surface-4);
  cursor: pointer;
  transition: background-color var(--motion-duration-fast) ease, transform var(--motion-duration-fast) ease;
}

.timer-carousel-dot.is-active {
  background: var(--accent);
  transform: scale(1.2);
}

.pop-up-actions {
  width: 100%;
}
</style>
