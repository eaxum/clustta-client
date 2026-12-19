<template>
  <div class="dashboard-splitter" :class="orientation" role="separator" tabindex="0"
    :aria-orientation="orientation" :aria-label="label" v-tooltip="label" @pointerdown="startResize" @keydown="resizeWithKeyboard" />
</template>

<script setup>
import { onBeforeUnmount } from 'vue';

const props = defineProps({
  orientation: { type: String, default: 'horizontal' },
  label: String,
});
const emit = defineEmits(['resize']);
const KEYBOARD_STEP = 16;
let releasePointer = null;

const startResize = (event) => {
  if (event.button !== 0) return;
  const target = event.currentTarget;
  const pointerId = event.pointerId;
  const coordinate = props.orientation === 'vertical' ? 'clientX' : 'clientY';
  let previous = event[coordinate];
  const move = (nextEvent) => {
    const delta = nextEvent[coordinate] - previous;
    previous = nextEvent[coordinate];
    emit('resize', delta);
  };
  releasePointer = () => {
    target.removeEventListener('pointermove', move);
    target.removeEventListener('lostpointercapture', releasePointer);
    if (target.hasPointerCapture(pointerId)) target.releasePointerCapture(pointerId);
    releasePointer = null;
  };
  target.setPointerCapture(pointerId);
  target.addEventListener('pointermove', move);
  target.addEventListener('lostpointercapture', releasePointer);
};

const resizeWithKeyboard = (event) => {
  const keys = props.orientation === 'vertical' ? ['ArrowLeft', 'ArrowRight'] : ['ArrowUp', 'ArrowDown'];
  if (!keys.includes(event.key)) return;
  event.preventDefault();
  emit('resize', event.key === keys[0] ? -KEYBOARD_STEP : KEYBOARD_STEP);
};

onBeforeUnmount(() => releasePointer?.());
</script>

<style scoped>
.dashboard-splitter {
  position: relative;
  touch-action: none;
  flex-shrink: 0;
}

.dashboard-splitter.horizontal {
  height: 10px;
  cursor: row-resize;
}

.dashboard-splitter.vertical {
  width: 10px;
  cursor: col-resize;
}

.dashboard-splitter::after {
  content: '';
  position: absolute;
  inset: 0;
  margin: auto;
  border-radius: var(--tiny-radius);
  background: var(--surface-5);
}

.dashboard-splitter.horizontal::after {
  width: 26px;
  height: 2px;
}

.dashboard-splitter.vertical::after {
  width: 2px;
  height: 26px;
}

.dashboard-splitter:hover::after,
.dashboard-splitter:focus-visible::after {
  background: var(--accent);
}
</style>
