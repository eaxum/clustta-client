<template>
  <div class="modal-container dashboard-widget-modal" v-stop-propagation>
    <HeaderArea :title="$t('dashboardWidgets.chooseWidget')" icon="squares-plus" />
    <div class="general-container widget-options">
      <OptionCard v-for="option in options" :key="option.id" :title="$t(`dashboardWidgets.${option.id}`)"
        :description="$t(`dashboardWidgets.${option.id}Description`)" :icon="iconStore.getAppIcon(option.icon)"
        :selectable="true" :selected="selected === option.id" tabindex="0" role="button"
        @select="selected = option.id" @keydown.enter.self.prevent="selected = option.id" />
      <div v-if="selected === 'message'" class="widget-fields">
        <label>{{ $t('dashboardWidgets.message') }}<input v-model="message" :placeholder="$t('dashboardWidgets.defaultMessage')" maxlength="100" /></label>
        <label>{{ $t('dashboardWidgets.subtext') }}<input v-model="subtext" :placeholder="$t('dashboardWidgets.defaultSubtext')" maxlength="180" /></label>
      </div>
      <div v-if="selected === 'timer'" class="widget-fields timer-fields">
        <label>{{ $t('dashboardWidgets.focusMinutes') }}<input v-model.number="focusMinutes" type="number" min="1" :max="MAX_FOCUS_MINUTES" :disabled="widget.running" /></label>
        <label>{{ $t('dashboardWidgets.breakMinutes') }}<input v-model.number="breakMinutes" type="number" min="1" :max="MAX_BREAK_MINUTES" :disabled="widget.running" /></label>
      </div>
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
import { useDashboardWidgetStore } from '@/stores/dashboardWidget';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { MAX_FOCUS_MINUTES, MAX_BREAK_MINUTES } from '@/lib/dashboardWidgets';

const widget = useDashboardWidgetStore();
const modals = useDesktopModalStore();
const iconStore = useIconStore();
const selected = ref(widget.state.widget);
const message = ref(widget.state.message);
const subtext = ref(widget.state.subtext);
const focusMinutes = ref(widget.state.focusMinutes);
const breakMinutes = ref(widget.state.breakMinutes);
const options = [{ id: 'message', icon: 'person' }, { id: 'date', icon: 'clock' }, { id: 'timer', icon: 'play-pause' }];
const valid = computed(() => selected.value !== 'timer' || Number.isInteger(focusMinutes.value) && focusMinutes.value >= 1 && focusMinutes.value <= MAX_FOCUS_MINUTES
  && Number.isInteger(breakMinutes.value) && breakMinutes.value >= 1 && breakMinutes.value <= MAX_BREAK_MINUTES);

const close = () => modals.disableAllModals();
const save = () => {
  if (!valid.value) return;
  widget.configure(selected.value, { message: message.value, subtext: subtext.value, focusMinutes: focusMinutes.value, breakMinutes: breakMinutes.value });
  close();
};
</script>

<style scoped>
@import '@/assets/desktop.css';

.dashboard-widget-modal {
  max-width: 480px;
}

.widget-options {
  gap: .6rem;
}

.widget-fields {
  display: flex;
  flex-direction: column;
  gap: .6rem;
  padding: .6rem 0;
}

.widget-fields label {
  display: flex;
  flex-direction: column;
  gap: .3rem;
  min-width: 0;
  font-size: var(--font-size-compact);
  color: var(--text-muted);
}

.widget-fields input {
  width: 100%;
  box-sizing: border-box;
  border: 1px solid var(--border);
  border-radius: var(--normal-radius);
  background: var(--surface-2);
  color: var(--text);
  font: inherit;
  padding: .65rem;
}

.timer-fields {
  display: grid;
  grid-template-columns: 1fr 1fr;
}
</style>
