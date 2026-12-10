<template>
  <div class="progress-bar-container">
    <div  v-if="assetProgress === 0" class="loaderBar"></div>
    <div v-if="assetProgress === 0" class="queued" :style="{ width: '100%' }"></div>
    <div v-else-if="hasSplit" class="progress-bar-split">
      <span class="progress-bar-saved" :style="{ width: savedProgress + '%' }" v-tooltip="savedTooltip"></span>
      <span v-if="downloadedProgress > 0" class="progress-bar-downloaded" :style="{ width: downloadedProgress + '%' }" v-tooltip="downloadedTooltip"></span>
    </div>
    <div v-else class="progress-bar" :style="{ width: assetProgress + '%' }"></div>
  </div>
</template>

<script setup>
import { computed } from 'vue';

const props = defineProps({

  assetProgress: {
    type: Number,
    required: true,
  },
  savedProgress: {
    type: Number,
    default: 0,
  },
  savedTooltip: {
    type: String,
    default: '',
  },
  downloadedTooltip: {
    type: String,
    default: '',
  },

})

const hasSplit = computed(() => props.savedProgress > 0);
const downloadedProgress = computed(() => Math.max(0, props.assetProgress - props.savedProgress));

</script>

<style scoped>
  @import "@/assets/tray.css";

  

.loaderBar { 
  position:absolute;
  top:0;
  right:100%;
  bottom:0;
  left:0;
  background: crimson; 
  width:0;
  animation:borealisBar 2s linear infinite;
  z-index: 1;
  background-color: rgb(255, 229, 201);
}

@keyframes borealisBar {
  0% {
    left:0%;
    right:100%;
    width:0%;
  }
  2.5% {
    left:0%;
    right:75%;
    width:40%;
  }
  22.5% {
    right:0%;
    left:75%;
    width:40%;
  }
  25% {
    left:100%;
    right:0%;
    width:0%;
  }
}

.progress-bar-container {
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  height: 100%;
  background-color: rgb(24, 24, 24);
  background-color: var(--surface-4);
  /* opacity: .2; */
  cursor: not-allowed !important;
  border-radius: var(--small-radius);
  overflow: hidden;
}

.progress-bar {
  position: relative;
  height: 100%;
  background-color: rgb(67, 210, 67);
  opacity: 1;
  border-radius: var(--small-radius);
}

.progress-bar-split {
  display: flex;
  width: 100%;
  height: 100%;
}

.progress-bar-split span {
  height: 100%;
  border-radius: var(--small-radius);
}

.progress-bar-saved {
  background-color: var(--info);
}

.progress-bar-downloaded {
  background-color: rgb(67, 210, 67);
}

.progress-bar-saved + .progress-bar-downloaded {
  margin-left: .2rem;
  box-sizing: border-box;
}

.queued {
  position: relative;
  height: 100%;
  background-color: rgb(205, 210, 67);
  opacity: 1;
  border-radius: var(--small-radius);
}

.progress-bar::before {
  content: '';
  position: absolute;
  top: 0;
  left: 0;
  height: 100%;
  width: 100%;
  background-color: rgba(255, 255, 255, 0.5);
  border-radius: var(--small-radius);
  opacity: 0;
  transition: opacity 0.5s ease-in-out;
  pointer-events: none;
}

.progress-bar.active::before {
  opacity: 1;
  pointer-events: none;
}
</style>


