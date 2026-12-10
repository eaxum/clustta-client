<template>
    <div ref="containerRef" class="asset-skeleton-container" :class="{ 'asset-skeleton-container-cards': cardView }">

    <div v-for="(skeleton, index) in skeletonArray" :key="index" class="asset-skeleton-item" 
    :class="{ 'asset-skeleton-item-cards': cardView }"
    :style="getAnimationStyle(index)">
        
        <!-- Preview image skeleton (only in card view) -->
        <div v-if="cardView" class="preview-skeleton-container">
          <div class="preview-skeleton"></div>
        </div>
        
        <!-- Footer section -->
        <div class="footer-skeleton">
          <!-- Thumbnail for list view -->
          <div v-if="!cardView" class="thumb-skeleton"></div>
          
          <!-- Project name skeleton -->
          <div class="name-skeleton"></div>
          
          <!-- Action buttons skeleton -->
          <div class="actions-skeleton">
            <div class="icon-skeleton"></div>
            <div class="icon-skeleton"></div>
            <div class="icon-skeleton"></div>
          </div>
        </div>
    </div>
    
    </div>
</template>

<script setup>

import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue';

const MINIMUM_SKELETON_COUNT = 13;
const BASE_ANIMATION_DURATION_SECONDS = 3;
const ROW_ANIMATION_DELAY_SECONDS = 0.2;

const containerRef = ref(null);
const columnCount = ref(1);
const visibleRowCount = ref(1);
const totalRowCount = computed(() => {
  const minimumRowCount = Math.ceil(MINIMUM_SKELETON_COUNT / columnCount.value);
  return Math.max(minimumRowCount, visibleRowCount.value);
});
const skeletonArray = computed(() => {
  const skeletonCount = totalRowCount.value * columnCount.value;
  return Array.from({ length: skeletonCount }, (_, index) => index + 1);
});
let resizeObserver = null;

const props = defineProps({
    cardView: { type: Boolean, default: false },
});

const updateGridMetrics = () => {
  if (!containerRef.value) return;

  const containerStyles = getComputedStyle(containerRef.value);
  const gridColumns = containerStyles.gridTemplateColumns
    .trim()
    .split(/\s+/)
    .filter(Boolean);
  columnCount.value = Math.max(gridColumns.length, 1);

  const firstSkeleton = containerRef.value.querySelector('.asset-skeleton-item');
  const parentElement = containerRef.value.parentElement;
  if (!firstSkeleton || !parentElement) return;

  const parentStyles = getComputedStyle(parentElement);
  const parentRect = parentElement.getBoundingClientRect();
  const containerRect = containerRef.value.getBoundingClientRect();
  const availableHeight = parentRect.bottom
    - containerRect.top
    - parseFloat(parentStyles.paddingBottom);
  const contentHeight = availableHeight
    - parseFloat(containerStyles.paddingTop)
    - parseFloat(containerStyles.paddingBottom);
  const itemHeight = firstSkeleton.getBoundingClientRect().height;
  const rowGap = parseFloat(containerStyles.rowGap);
  if (contentHeight <= 0 || itemHeight <= 0) return;

  visibleRowCount.value = Math.max(
    Math.ceil((contentHeight + rowGap) / (itemHeight + rowGap)),
    1,
  );
};

const getAnimationStyle = (index) => {
  const rowIndex = Math.floor(index / columnCount.value);
  const animationDuration = Math.max(
    BASE_ANIMATION_DURATION_SECONDS,
    (totalRowCount.value + 1) * ROW_ANIMATION_DELAY_SECONDS,
  );
  return {
    animationDelay: `${rowIndex * ROW_ANIMATION_DELAY_SECONDS}s`,
    animationDuration: `${animationDuration}s`,
  };
};

onMounted(() => {
  updateGridMetrics();
  resizeObserver = new ResizeObserver(updateGridMetrics);
  resizeObserver.observe(containerRef.value);
  resizeObserver.observe(containerRef.value.parentElement);
});

onUnmounted(() => {
  resizeObserver?.disconnect();
});

watch(() => props.cardView, async () => {
  await nextTick();
  updateGridMetrics();
});

</script>
  



<style scoped>

.asset-skeleton-container{
  padding: .5rem;
	box-sizing: border-box;
	height: max-content;
	display: grid;
	grid-template-columns: repeat(auto-fill, minmax(500px, 1fr));
	gap: 10px;
	width: 100%;
}
.asset-skeleton-container-cards{
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 10px;
  width: 100%;
}

.asset-skeleton-item{
    display: flex;
    flex-direction: column;
    gap: .2rem;
    color: white;
    align-items: center;
    box-sizing: border-box;
    width: 100%;
    height: min-content;
    justify-content: flex-start;
    /* background-color: var(--surface-2); */
    border-radius: var(--large-radius);
    overflow: hidden;
    min-width: 500px;
    min-height: 50px;
    opacity: 0;
    animation: fadeInFadeOut infinite  3s ease-in-out;
    box-sizing: border-box;
    outline: var(--transparent-line);
    outline-offset: -1px;
}

.asset-skeleton-item-cards{
    min-width: 300px;
    height: 200px;
    gap: 0;
}

.preview-skeleton-container{
    box-sizing: border-box;
    width: 100%;
    aspect-ratio: 16/9;
    padding: .3rem;
    height: 50%;
    height: 150px;
}

.preview-skeleton{
    box-sizing: border-box;
    outline: var(--transparent-line);
    outline-offset: -1px;
    width: 100%;
    aspect-ratio: 16/9;
    border-radius: var(--normal-radius);
    height: 100%;
}

.footer-skeleton{
    display: flex;
    gap: .5rem;
    align-items: center;
    padding: .4rem;
    box-sizing: border-box;
    width: 100%;
    height: 50px;
    justify-content: space-between;
}

.thumb-skeleton{
    box-sizing: border-box;
    background-color: var(--surface-3);
    height: 100%;
    aspect-ratio: 16/9;
    border-radius: var(--normal-radius);
    min-width: 60px;
}

/* Project name skeleton */
.name-skeleton{
    box-sizing: border-box;
    background-color: var(--surface-3);
    width: 100%;
    height: 30px;
    border-radius: var(--normal-radius);
}

/* Action buttons container */
.actions-skeleton{
    display: flex;
    gap: .7rem;
    align-items: center;
    justify-content: space-between;
    min-width: max-content;
}

.icon-skeleton{
    box-sizing: border-box;
    background-color: var(--surface-3);
    width: 20px;
    height: 20px;
    border-radius: var(--small-radius);
}


@keyframes fadeInFadeOut {
  from {
    opacity: 0;
  }
  20% {
    opacity: 1;
  }
  70% { 
    opacity: 1;
  }
  80% { 
    opacity: 0;
  }
  to {  
    opacity: 0;
  }
}

  </style>
  
  
  

