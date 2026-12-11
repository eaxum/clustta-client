<template>
  <button
    type="button"
    class="theme-preview-card"
    :class="{ 'theme-preview-card-selected': selected }"
    role="radio"
    :aria-checked="selected"
    @click="$emit('select', themeId)"
  >
    <div class="theme-preview-frame">
      <template v-if="themeId === 'system'">
        <div class="theme-mock theme-mock-left" :style="lightPalette">
          <div class="theme-mock-sidebar">
            <div class="theme-mock-nav-row">
              <span class="theme-mock-dot theme-mock-dot-accent"></span>
              <span class="theme-mock-nav-bar"></span>
            </div>
            <div class="theme-mock-nav-row">
              <span class="theme-mock-dot"></span>
              <span class="theme-mock-nav-bar theme-mock-nav-bar-short"></span>
            </div>
            <div class="theme-mock-nav-row">
              <span class="theme-mock-dot"></span>
              <span class="theme-mock-nav-bar"></span>
            </div>
          </div>
          <div class="theme-mock-panel">
            <div class="theme-mock-heading"></div>
            <div class="theme-mock-row">
              <span class="theme-mock-check-box theme-mock-check-box-filled"></span>
              <span class="theme-mock-line"></span>
            </div>
            <div class="theme-mock-row">
              <span class="theme-mock-check-box"></span>
              <span class="theme-mock-line theme-mock-line-short"></span>
            </div>
            <div class="theme-mock-pill">
              <span class="theme-mock-pill-dot"></span>
              <span class="theme-mock-pill-bar"></span>
            </div>
          </div>
        </div>

        <div class="theme-mock theme-mock-right" :style="darkPalette">
          <div class="theme-mock-sidebar">
            <div class="theme-mock-nav-row">
              <span class="theme-mock-dot theme-mock-dot-accent"></span>
              <span class="theme-mock-nav-bar"></span>
            </div>
            <div class="theme-mock-nav-row">
              <span class="theme-mock-dot"></span>
              <span class="theme-mock-nav-bar theme-mock-nav-bar-short"></span>
            </div>
            <div class="theme-mock-nav-row">
              <span class="theme-mock-dot"></span>
              <span class="theme-mock-nav-bar"></span>
            </div>
          </div>
          <div class="theme-mock-panel">
            <div class="theme-mock-heading"></div>
            <div class="theme-mock-row">
              <span class="theme-mock-check-box theme-mock-check-box-filled"></span>
              <span class="theme-mock-line"></span>
            </div>
            <div class="theme-mock-row">
              <span class="theme-mock-check-box"></span>
              <span class="theme-mock-line theme-mock-line-short"></span>
            </div>
            <div class="theme-mock-pill">
              <span class="theme-mock-pill-dot"></span>
              <span class="theme-mock-pill-bar"></span>
            </div>
          </div>
        </div>

        <div class="theme-mock-split-divider" aria-hidden="true"></div>
      </template>

      <div v-else class="theme-mock" :style="themePalette">
        <div class="theme-mock-sidebar">
          <div class="theme-mock-nav-row">
            <span class="theme-mock-dot theme-mock-dot-accent"></span>
            <span class="theme-mock-nav-bar"></span>
          </div>
          <div class="theme-mock-nav-row">
            <span class="theme-mock-dot"></span>
            <span class="theme-mock-nav-bar theme-mock-nav-bar-short"></span>
          </div>
          <div class="theme-mock-nav-row">
            <span class="theme-mock-dot"></span>
            <span class="theme-mock-nav-bar"></span>
          </div>
        </div>
        <div class="theme-mock-panel">
          <div class="theme-mock-heading"></div>
          <div class="theme-mock-row">
            <span class="theme-mock-check-box theme-mock-check-box-filled"></span>
            <span class="theme-mock-line"></span>
          </div>
          <div class="theme-mock-row">
            <span class="theme-mock-check-box"></span>
            <span class="theme-mock-line theme-mock-line-short"></span>
          </div>
          <div class="theme-mock-pill">
            <span class="theme-mock-pill-dot"></span>
            <span class="theme-mock-pill-bar"></span>
          </div>
        </div>
      </div>

      <span v-if="selected" class="theme-preview-check" aria-hidden="true">
        <svg viewBox="0 0 12 12" fill="none">
          <path
            d="M2.5 6.2L4.9 8.6L9.5 3.6"
            stroke="currentColor"
            stroke-width="1.8"
            stroke-linecap="round"
            stroke-linejoin="round"
          />
        </svg>
      </span>
    </div>

    <span class="theme-preview-label">{{ label }}</span>
  </button>
</template>

<script setup>
import { computed } from 'vue';
import { buildPalette } from '@/theme/palette';

const props = defineProps({
  themeId: {
    type: String,
    required: true,
  },
  label: {
    type: String,
    required: true,
  },
  selected: {
    type: Boolean,
    default: false,
  },
});

defineEmits(['select']);

const lightPalette = computed(() => buildPalette('light'));
const darkPalette = computed(() => buildPalette('dark'));
const themePalette = computed(() => buildPalette(props.themeId));
</script>

<style scoped>
.theme-preview-card {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 0.45rem;
  width: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
  color: inherit;
  font-family: inherit;
  text-align: center;
}

.theme-preview-card:focus-visible {
  outline: none;
}

.theme-preview-card:focus-visible .theme-preview-frame {
  outline: 2px solid var(--accent);
  outline-offset: 2px;
}

.theme-preview-frame {
  position: relative;
  width: 100%;
  aspect-ratio: 2 / 1;
  border-radius: var(--normal-radius);
  border: 1.5px solid var(--border);
  overflow: hidden;
  transition: border-color var(--motion-duration-fast) ease,
    box-shadow var(--motion-duration-fast) ease,
    transform var(--motion-duration-fast) ease;
}

.theme-preview-card:hover .theme-preview-frame {
  border-color: var(--border-strong);
  transform: translateY(-1px);
}

.theme-preview-card-selected .theme-preview-frame,
.theme-preview-card-selected:hover .theme-preview-frame {
  border-color: var(--accent);
  box-shadow: 0 0 0 1px var(--accent);
}

.theme-mock {
  position: absolute;
  inset: 0;
  display: flex;
  gap: 5px;
  padding: 5px;
  background-color: var(--bg);
  box-sizing: border-box;
}

.theme-mock-left {
  clip-path: inset(0 50% 0 0);
}

.theme-mock-right {
  clip-path: inset(0 0 0 50%);
}

.theme-mock-split-divider {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 50%;
  width: 1px;
  background-color: var(--border-strong);
  opacity: 0.6;
  pointer-events: none;
}

.theme-mock-sidebar {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 24%;
  padding: 5px 3px;
  box-sizing: border-box;
}

.theme-mock-nav-row {
  display: flex;
  align-items: center;
  gap: 4px;
}

.theme-mock-dot {
  flex: 0 0 auto;
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background-color: var(--text-muted);
  opacity: 0.72;
}

.theme-mock-dot-accent {
  background-color: var(--accent);
  opacity: 1;
}

.theme-mock-nav-bar {
  flex: 1;
  height: 4px;
  border-radius: var(--tiny-radius);
  background-color: var(--text-muted);
  opacity: 0.55;
}

.theme-mock-nav-bar-short {
  max-width: 72%;
}

.theme-mock-panel {
  flex: 1;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 5px;
  padding: 7px 8px;
  border-radius: var(--small-radius);
  border: 1px solid var(--border);
  background-color: var(--surface-1);
  box-sizing: border-box;
}

.theme-mock-heading {
  width: 48%;
  height: 6px;
  border-radius: var(--tiny-radius);
  background-color: var(--text);
  opacity: 0.92;
}

.theme-mock-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.theme-mock-check-box {
  flex: 0 0 auto;
  width: 8px;
  height: 8px;
  border-radius: var(--tiny-radius);
  border: 1.5px solid var(--text-muted);
  box-sizing: border-box;
  opacity: 0.85;
}

.theme-mock-check-box-filled {
  border-color: var(--accent);
  background-color: var(--accent);
  opacity: 1;
}

.theme-mock-line {
  width:78%;
  height: 4.5px;
  border-radius: var(--tiny-radius);
  background-color: var(--text-muted);
  opacity: 0.65;
}

.theme-mock-line-short {
  width: 78%;
}

.theme-mock-pill {
  display: flex;
  align-items: center;
  gap: 5px;
  width: 100%;
  padding: 4px 7px;
  border-radius: var(--tiny-radius);
  background-color: var(--selected-soft);
  box-sizing: border-box;
}

.theme-mock-pill-dot {
  flex: 0 0 auto;
  width: 5px;
  height: 5px;
  border-radius: 50%;
  background-color: var(--accent);
}

.theme-mock-pill-bar {
  flex: 1;
  height: 4.5px;
  border-radius: var(--tiny-radius);
  background-color: var(--accent);
  opacity: 0.9;
}

.theme-preview-check {
  position: absolute;
  top: 6px;
  right: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border-radius: var(--pill-radius);
  background-color: var(--accent);
  color: var(--accent-fg);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.28);
}

.theme-preview-check svg {
  width: 11px;
  height: 11px;
}

.theme-preview-label {
  font-size: var(--font-size-compact);
  font-weight: 400;
  color: var(--text-muted);
  line-height: 1.25;
}

.theme-preview-card-selected .theme-preview-label {
  color: var(--text);
  font-weight: 600;
}
</style>
