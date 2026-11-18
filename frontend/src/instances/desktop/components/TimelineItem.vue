<template>
    
    <div  class="timeline-item-container">
        <div class="timeline-item">
            <div @click="toggleVersions" class="timeline-item-meta">
                <div class="profile-picture" :style="{ backgroundColor: timelineItem.avatarColor }"
                    v-tooltip="timelineItem.author_name">
                    <img class="profile-img"
                        :src="timelineItem.author_profile ? timelineItem.author_profile : generateAvatar(timelineItem.author_id)">
                </div>
                <div ref="timeline_name" class="meta">
                    <div class="timeline-item-name" @mouseenter="trayStates.handleHover($event)"
                        @mouseleave="trayStates.resetScroll($event)">
                        <div class="checkpoint-item-label-text" style="font-weight: 400;">
                            {{ timelineItem.comment.replace(/_/g, " ") }}
                        </div>
                    </div>
                    <div class="timeline-item-name" @mouseenter="trayStates.handleHover($event)"
                        @mouseleave="trayStates.resetScroll($event)">
                        <div class="checkpoint-item-label-text" style="overflow: hidden; font-size: 12px; text-overflow: ellipsis;">{{
                            utils.formatDate(timelineItem.created_at, locale) }}</div>
                    </div>
                </div>
                <div v-if="timelineItem.tags?.length" class="timeline-tags">
                    <span v-for="tag in visibleTimelineTags" :key="tag.id" class="timeline-tag"
                        v-tooltip="tag.name">{{ tag.name }}</span>
                    <span v-if="overflowTimelineTags.length" class="timeline-tag timeline-tag-overflow"
                        v-tooltip="overflowTimelineTags.map(tag => tag.name).join(', ')">
                        +{{ overflowTimelineTags.length }}
                    </span>
                    <span v-if="timelineItem.follower_count" class="timeline-followers">
                        {{ timelineItem.follower_count }} followers
                    </span>
                </div>
            </div>

            <div v-if="!isItemExpanded" class="checkpoint-item-actions">

                <span @click="revertProject(timelineItem.created_at)" class="single-action-button" v-tooltip="$t('components.timelineItem.revert')">
                    <img class="small-icons" :src="getAppIcon('revert')">
                </span>

                <span @click="toggleVersions" class="single-action-button" v-tooltip="$t('components.timelineItem.expand')">
                    <img class="small-icons" src="/icons/chevron_down_white_slim.svg"
                        :class="{ 'is-active': isItemExpanded }">
                </span>
            </div>

            <div v-else class="checkpoint-item-actions">

                <span @click="revertProject(timelineItem.created_at)" class="single-action-button" v-tooltip="$t('components.timelineItem.revert')">
                    <img class="small-icons" :src="getAppIcon('revert')">
                </span>

                <span @click="toggleVersions" class="single-action-button" v-tooltip="$t('components.timelineItem.close')">
                    <img class="small-icons" :src="getAppIcon('close')"
                        :class="{ 'is-active': isItemExpanded }">
                </span>
            </div>

        </div>

        <transition name="expand" appear>
            <div v-if="timelineItem.asset_paths.length" v-show="isItemExpanded"
                class="timeline-checkpoints-root">
                <div class="timeline-checkpoints">
                    <AssetItem
                        v-for="(assetPath, index) in timelineItem.asset_paths"
                        :key="`${assetPath}-${index}`"
                        :assetPath="assetPath"
                        :name="getAssetName(assetPath, index)"
                        :extension="getAssetExtension(index)"
                        :fullPath="getAssetDisplayPath(assetPath, index)"
                        :showBadge="false"
                        :showNavigate="true"
                        :navigateTooltip="$t('components.changeItem.goToItem')"
                        variant="compact"
                        @navigate="selectItem(assetPath, getAssetExtension(index))"
                    />
                </div>
            </div>
        </transition>

    </div>
</template>

<script setup>
import { computed, nextTick, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { CheckpointService, CollectionService, AssetService, TrashService } from "@/services";
import emitter from '@/lib/mitt';
import utils from '@/services/utils';
import { generateAvatar } from '@/lib/avatar';
import { useCollectionStore } from '@/stores/collections';

import { useTrayStates } from '@/stores/TrayStates';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { useProjectStore } from '@/stores/projects';
import { useAssetStore } from '@/stores/assets';
import { useStageStore } from '@/stores/stages';
import { useCommonStore } from '@/stores/common';
import AssetItem from '@/instances/desktop/components/AssetItem.vue';

const props = defineProps({
    timelineItem: Object,
    expandedId: {
        type: String,
        default: ''
    }
});

const emit = defineEmits(['updateExpanded']);

const trayStates = useTrayStates();
const iconStore = useIconStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const assetStore = useAssetStore();
const stage = useStageStore();
const collectionStore = useCollectionStore();
const commonStore = useCommonStore();

const { t, locale } = useI18n();
const MAX_VISIBLE_TAGS = 3;

const timelineTags = computed(() => Array.isArray(props.timelineItem.tags) ? props.timelineItem.tags : []);
const visibleTimelineTags = computed(() => timelineTags.value.slice(0, MAX_VISIBLE_TAGS));
const overflowTimelineTags = computed(() => timelineTags.value.slice(MAX_VISIBLE_TAGS));

const getAppIcon = (iconName) => {
    const icon = iconStore.getAppIcon(iconName);
    return icon
};

// Returns whether this item is currently expanded.
const timelineIdentity = computed(() => props.timelineItem.group_id || props.timelineItem.created_at);
const isItemExpanded = computed(() => props.expandedId === timelineIdentity.value);

// Toggles the expanded state of this timeline item.
const toggleVersions = () => {
    if (!isItemExpanded.value) {
        emit('updateExpanded', timelineIdentity.value);
    } else {
        emit('updateExpanded', '');
    }
};

const formatName = (name, type) => {
    // return name
    return utils.formatDate(name.slice(-20), locale.value);

    if (type.includes('checkpoint')) {
        // return name.slice(0, -20);
        return utils.formatDate(name.slice(-20), locale.value);
    } else return name;

}

const handleHover = (event) => {
    let element = event.target;
    const elementChild = event.target.children[0];

    const isOverflowing = element.scrollWidth > element.offsetWidth;
    const scrollDist = element.scrollWidth - element.offsetWidth;
    if (isOverflowing) {

        elementChild.style.transform = 'translateX(' + -(scrollDist) + 'px)';
        elementChild.style.transition = (scrollDist / 12) + 's linear';
        // //console.log(elementChild.style.transition);

    }
};
const resetScroll = (event) => {
    let element = event.target;
    const elementChild = event.target.children[0];

    elementChild.style.transform = 'translateX(0px)';
    elementChild.style.transition = 0 + 's linear';

}

const revertProject = async (createdAt) => {
    CheckpointService.RevertProject(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, createdAt)
        .then(async (response) => {
            notificationStore.addNotification(
                t('components.timelineItem.projectReverted'),
                "",
                "success",
                false
            )
            assetStore.refreshAllFilesStatus()
        })
        .catch((error) => {
            console.log(error)
            notificationStore.errorNotification(t('components.timelineItem.errorRevertingProject'), error)
        });
};

const selectedAssetId = ref('');

const selectItem = async (assetPath, extension) => {
    await findItem(assetPath, extension);
}

const getAssetExtension = (index) => props.timelineItem.extensions?.[index] ?? '';

const getAssetDisplayPath = (assetPath, index) => {
    const extension = getAssetExtension(index);
    if (!extension || assetPath.toLowerCase().endsWith(extension.toLowerCase())) return assetPath;
    return `${assetPath}${extension}`;
};

const getAssetName = (assetPath, index) => {
    const fullPath = getAssetDisplayPath(assetPath, index).replace(/\\/g, '/');
    const fileName = fullPath.split('/').filter(Boolean).pop() || fullPath;
    const extension = getAssetExtension(index);
    if (!extension || !fileName.toLowerCase().endsWith(extension.toLowerCase())) return fileName;
    return fileName.slice(0, -extension.length);
};

const findItem = async (assetPath, extension) => {
    try {
        const asset = await AssetService.GetAssetByPath(projectStore.activeProject.uri, assetPath, extension);
        if (!asset?.id) return;
        const assetParent = asset.collection_id
            ? await CollectionService.GetCollectionByID(projectStore.activeProject.uri, asset.collection_id)
            : null;

        collectionStore.navigateToCollection(assetParent);
        commonStore.navigatorMode = true;
        stage.selectItem(asset, 'asset', true);
        stage.selectedItem = asset;
        stage.selectedItems = [asset];
        stage.firstSelectedItemId = asset.id;
        stage.lastSelectedItemId = '';
        stage.markedItems = [asset.id];
        stage.markedAssets = [asset.id];
        selectedAssetId.value = asset.id;
        emitter.emit('view-details');
        emitter.emit('refresh-browser');
    } catch (error) {
        notificationStore.errorNotification(t('notifications.errorNavigatingToItem'), error);
    }
};

const scrollIntoView = () => {
    
    const assetId = selectedAssetId.value;

    const item_class = 'virtua-item-header';
    const allElements = Array.from(document.querySelectorAll(`.${item_class}`));
    const allItemsIds = allElements.map((item) => item.id);
    const currentIndex = allItemsIds.indexOf(assetId);
    const selectedElement = allElements[currentIndex];

    nextTick(() => {
        selectedElement.scrollIntoView({
            behavior: 'auto',
            block: 'center'
        });
    });

};


onMounted(() => {
});

</script>

<style scoped>
@import "@/assets/desktop.css";

.is-active {
    transform: rotate(180deg);

}

.timeline-item-container {
    position: relative;
    cursor: auto;
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    width: 100%;
    gap: .5rem;
    display: flex;
    gap: .2rem;
    color: var(--text);
    align-items: center;
    box-sizing: border-box;
    width: 100%;
    border-radius: 10px;
    overflow: hidden;
    min-height: 60px;
    min-height: max-content;
    border-radius: var(--large-radius);
    outline: var(--transparent-line);
    outline-offset: -1px;
    background-color: var(--surface-2);
    transition: all .2s ease-in-out;
}


.timeline-item {
    position: relative;
    cursor: auto;
    box-sizing: border-box;
    display: flex;
    flex-direction: row;
    align-items: center;
    justify-content: center;
    width: 100%;
    padding-right: .5rem;
    overflow: hidden;
}

.checkpoint-item-children {
    position: relative;
    cursor: auto;
    box-sizing: border-box;
    display: flex;
    flex-direction: row;
    align-items: center;
    justify-content: center;
    width: 100%;
    gap: 2rem;
    overflow: hidden;
}

.timeline-item-container:hover {
    border-radius: var(--normal-radius);
    background-color: var(--surface-3);
}

.timeline-checkpoints-root {
    box-sizing: border-box;
    position: relative;
    height: max-content;
    width: 100%;
    overflow: hidden;
    padding: 0 .3rem;
    padding-bottom: .3rem;
}

.timeline-checkpoints{
    border-radius: var(--normal-radius);
    background-color: var(--surface-4);
    padding: .2rem ;
    display: flex;
    flex-direction: column;
}

.timeline-checkpoints-root-closed {
    position: relative;
    background-color: rgb(51, 51, 51);
    border-bottom-left-radius: 10px;
    border-bottom-right-radius: 10px;
    transition: height 0.2s ease-in-out;
    height: 100px;
    width: 100%;
    overflow: hidden;
}

.timeline-item-meta {
    padding-left: .5rem;
    box-sizing: border-box;
    overflow: hidden;
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: .5rem;
    width: 100%;
}

.tree {
    position: absolute;
    top: 0px;
    left: 19.6px;
    width: 1px;
    height: 100%;
    background-color: var(--surface-inverse);
}

.status-pill {
    box-sizing: border-box;
    background-color: rgb(81, 224, 100);
    width: 15px;
    height: 15px;
    border-radius: 20px;
    margin: 0px 5px;
    overflow: hidden;
    display: flex;
    align-items: center;
    justify-content: center;
}

.status-line {
    box-sizing: border-box;
    background-color: rgb(81, 224, 100);
    width: .3rem;
    height: 50%;
    border-radius: 20px;
    margin: 0px 5px;
    overflow: hidden;
    display: flex;
    align-items: center;
    justify-content: center;
}

.status-pill-text {
    font-family: var(--font-family-interface);
    font-size: 12px;
    font-weight: 200;
    color: rgb(15, 15, 15);
}

.timeline-item-label {
    align-items: center;
    overflow: hidden;
    width: 100%;
    display: flex;
    display: none;
    white-space: nowrap;
    overflow: hidden;
    display: flex;
}

.meta {
    flex-direction: column;
    align-items: flex-start;
    flex: 1;
    min-width: 0;
    min-height: min-content;
    padding: .5rem 0;
    justify-content: center;
    gap: .2rem;
    overflow: hidden;
    width: auto;
    display: flex;
    display: none;
    white-space: nowrap;
    overflow: hidden;
    display: flex;
}

.timeline-item-name {
    color: rgb(224, 224, 224);
    height: min-content;
    width: 100%;
}

.timeline-item-collection {
    color: rgb(219, 219, 219);
    background-color: rgba(0, 0, 0, 0.216);
    padding: .3rem;
    border-radius: 5px;
    font-size: 12px;
    transition: all 0.2s ease-in-out;
}

.timeline-item-label-text {
    font-family: var(--font-family-interface);
    font-size: 14px;
    /* font-weight: 200; */
    color: var(--text);
    text-overflow: ellipsis;
}

.timeline-item-label-text:hover {
    text-decoration: underline;
}

.checkpoint-item-label-text {
    color: var(--text);
    font-size: 14px;
    height: min-content;
    overflow: hidden;
    width: 100%;
    text-overflow: ellipsis;
}

.checkpoint-item-actions{
    display: none;
}

.timeline-item-container:hover .checkpoint-item-actions {
    display: flex;
}

.profile-picture {
    background-color: red;
    height: 24px;
    min-width: 24px;
    overflow: hidden;
    display: flex;
    align-items: center;
    border-radius: 24px;
}

.profile-img {
    width: 100%;
    height: 100%;
}

.timeline-tags,
.checkpoint-selector-indicators {
    display: flex;
    flex-shrink: 0;
    flex-wrap: nowrap;
    align-items: center;
    gap: .25rem;
    overflow: hidden;
}

.timeline-tag,
.timeline-followers {
    display: inline-flex;
    flex-shrink: 0;
    max-width: 108px;
    padding: .1rem .3rem;
    border: 1px solid var(--border-strong);
    border-radius: .3rem;
    color: var(--text);
    font-size: .62rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

.timeline-tag-overflow {
    flex-shrink: 0;
}
</style>
