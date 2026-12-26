<template>
  <span
    class="radial-progress"
    role="progressbar"
    aria-valuemin="0"
    aria-valuemax="100"
    :aria-valuenow="indeterminate ? undefined : clampedProgress"
    :aria-label="ariaLabel || undefined"
    :style="rootStyle"
  >
    <span class="radial-progress-ring" :class="{ 'is-indeterminate': indeterminate }" aria-hidden="true"></span>
    <span v-if="active && !indeterminate" class="radial-progress-sheen" aria-hidden="true"></span>
    <span class="radial-progress-inner">
      <slot />
    </span>
  </span>
</template>

<script setup>
import { computed } from 'vue';

const props = defineProps({
  progress: { type: Number, default: 0 },
  size: { type: [Number, String], default: 20 },
  thickness: { type: Number, default: 3 },
  indeterminate: { type: Boolean, default: false },
  active: { type: Boolean, default: false },
  color: { type: String, default: 'var(--accent)' },
  indeterminateColor: { type: String, default: 'var(--warning)' },
  trackColor: { type: String, default: 'var(--surface-4)' },
  innerBg: { type: String, default: 'transparent' },
  ariaLabel: { type: String, default: '' },
});

const clampedProgress = computed(() => Math.min(100, Math.max(0, Number(props.progress) || 0)));

const sizeValue = computed(() => (typeof props.size === 'number' ? `${props.size}px` : props.size));

const rootStyle = computed(() => ({
  '--radial-size': sizeValue.value,
  '--radial-thickness': `${props.thickness}px`,
  '--radial-progress': `${clampedProgress.value}%`,
  '--radial-color': props.color,
  '--radial-indeterminate-color': props.indeterminateColor,
  '--radial-track': props.trackColor,
  '--radial-inner-bg': props.innerBg,
}));
</script>

<style>
@property --radial-indeterminate-start {
  syntax: '<angle>';
  inherits: false;
  initial-value: 0deg;
}

@property --radial-indeterminate-end {
  syntax: '<angle>';
  inherits: false;
  initial-value: 105deg;
}
</style>

<style scoped>
.radial-progress {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: var(--radial-size);
  height: var(--radial-size);
  border-radius: 50%;
  flex-shrink: 0;
  box-sizing: border-box;
}

.radial-progress-ring,
.radial-progress-sheen {
  position: absolute;
  inset: 0;
  border-radius: 50%;
  -webkit-mask: radial-gradient(farthest-side, transparent calc(100% - var(--radial-thickness) - 0.5px), #000 calc(100% - var(--radial-thickness)));
  mask: radial-gradient(farthest-side, transparent calc(100% - var(--radial-thickness) - 0.5px), #000 calc(100% - var(--radial-thickness)));
}

.radial-progress-ring {
  background: conic-gradient(var(--radial-color) var(--radial-progress), var(--radial-track) 0);
}

.radial-progress-sheen {
  pointer-events: none;
  background: conic-gradient(rgba(255, 255, 255, 0.25) 0deg 84deg, transparent 84deg 360deg);
  animation: radial-progress-sheen 2.2s linear infinite;
}

.radial-progress-ring.is-indeterminate {
  background: conic-gradient(
    var(--radial-track) 0deg var(--radial-indeterminate-start, 0deg),
    var(--radial-indeterminate-color) var(--radial-indeterminate-start, 0deg) var(--radial-indeterminate-end, 105deg),
    var(--radial-track) var(--radial-indeterminate-end, 105deg) 360deg
  );
  animation: radial-progress-spin 2s linear infinite, radial-progress-sweep 2s ease-in-out infinite;
}

.radial-progress-inner {
  position: relative;
  z-index: 1;
  display: grid;
  place-items: center;
  width: calc(100% - var(--radial-thickness) * 2);
  height: calc(100% - var(--radial-thickness) * 2);
  border-radius: 50%;
  background: var(--radial-inner-bg);
}

@keyframes radial-progress-spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(388deg);
  }
}

@keyframes radial-progress-sweep {
  0% {
    --radial-indeterminate-start: 0deg;
    --radial-indeterminate-end: 28deg;
  }
  50% {
    --radial-indeterminate-start: 0deg;
    --radial-indeterminate-end: 240deg;
  }
  100% {
    --radial-indeterminate-start: 332deg;
    --radial-indeterminate-end: 360deg;
  }
}

@keyframes radial-progress-sheen {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}

@media (prefers-reduced-motion: reduce) {
  .radial-progress-ring.is-indeterminate {
    animation: none;
    --radial-indeterminate-start: 0deg;
    --radial-indeterminate-end: 105deg;
  }

  .radial-progress-sheen {
    display: none;
  }
}
</style>
