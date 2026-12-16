<template>
    <div @click="enterCheckpoint" class="checkpoint-item" v-esc="closeAllCheckpoints"
        :class="{ 'checkpoint-item-recent': justViewed === checkpoint.checkpoint_id, 'checkpoint-active': checkpoint.hash === assetHash }"
        :style="{ animationDelay: '0s' }">

        <div class="checkpoint-item-content" :class="{ 'checkpoint-item-content-active': isItemExpanded }">
            <div class="checkpoint-item-profile">
                <div class="profile-picture" :style="{ backgroundColor: checkpoint.avatarColor }"
                    v-tooltip="checkpoint.author">
                    <img class="profile-img"
                        :src="checkpoint.author_profile ? checkpoint.author_profile : generateAvatar(checkpoint.author_id)">
                </div>
            </div>
            <div class="checkpoint-item-data">
                <div class="checkpoint-item-header" :class="{ 'checkpoint-item-header-active': isItemExpanded }">
                    <span v-if="versionLabel" class="checkpoint-item-version">{{ versionLabel }}</span>
                    <div class="checkpoint-item-meta checkpoint-item-message-scroll"
                        :class="{ 'checkpoint-item-meta-active': isItemExpanded }"
                        @mouseenter="trayStates.handleHover($event)" @mouseleave="trayStates.resetScroll($event)">
                        <div class="checkpoint-item-label-text checkpoint-item-message"
                            style="overflow: hidden; text-overflow: ellipsis;">
                            {{ commentText }}
                        </div>
                    </div>
                </div>
                <div class="checkpoint-item-meta">
                    <p class="checkpoint-item-label-text">{{ utils.formatDate(checkpoint.created_at, locale) }}</p>
                </div>
            </div>

            <div v-if="isItemExpanded" class="checkpoint-item-actions close-button">
                <ActionButton :plainBackground="true" :icon="getAppIcon('close')" v-tooltip="$t('components.checkpointItem.close')"
                    @click="leaveCheckpoint" />
            </div>
        </div>

        <div v-if="checkpoint.preview && isItemExpanded" class="checkpoint-item-thumb"
            :class="{ 'checkpoint-item-thumb-active': isItemExpanded }">

            <div class="checkpoint-item-snapshot">
                <img v-if="checkpoint.preview" class="thumbs" :src='checkpoint.preview'>
                <img v-else class="thumbs" src='/page-states/no_image.png'>
            </div>

        </div>

        <div v-if="checkpoint.preview && !isItemExpanded" class="checkpoint-item-attachment">
            <ActionButton :icon="getAppIcon('paper-clip')" v-tooltip="$t('components.checkpointItem.viewAttachment')"/>
        </div>

        <div v-if="isItemExpanded && (checkpoint.tags?.length || checkpoint.pin_count)"
            class="checkpoint-selector-indicators">
            <span v-if="checkpoint.pin_count" class="checkpoint-pin"
                v-tooltip="`Pinned by ${checkpoint.pin_count} ${checkpoint.pin_count === 1 ? 'dependency' : 'dependencies'}`">
                <img class="checkpoint-pin-icon" :src="getAppIcon('dependency')">
                {{ checkpoint.pin_count }}
            </span>
            <span v-for="tag in visibleCheckpointTags" :key="tag.id" class="checkpoint-tag"
                v-tooltip="tag.name">{{ tag.name }}</span>
            <span v-if="overflowCheckpointTags.length" class="checkpoint-tag checkpoint-tag-overflow"
                v-tooltip="overflowCheckpointTags.map(tag => tag.name).join(', ')">
                +{{ overflowCheckpointTags.length }}
            </span>
        </div>

        <div v-if="isItemExpanded" class="menu-divider"></div>

        <div v-if="!isItemExpanded" class="checkpoint-item-actions">
            <ActionButton v-if="!platformStore.isWeb" :icon="getAppIcon('revert')" v-tooltip="$t('components.checkpointItem.revertToCheckpoint')"
                @click="revertToVersion(checkpoint.ownerId, checkpoint.checkpoint_id)" />
            <template v-if="!platformStore.isWeb" >
                <ActionButton v-if="!checkpoint.is_downloaded" :icon="getAppIcon('cloud-down')"
                    v-tooltip="$t('components.checkpointItem.downloadCheckpoint')" @click="downloadCheckpoint(checkpoint.checkpoint_id)" />
                <ActionButton v-else :icon="getAppIcon('launch')" v-tooltip="$t('components.checkpointItem.openCheckpoint')"
                    @click="viewVersion(checkpoint.ownerId, checkpoint.checkpoint_id)" />
            </template>
        </div>

        <div v-else class="full-checkpoint-item-actions">
            <ActionButton v-if="canEditCheckpoint" :icon="getAppIcon('edit')"
                v-tooltip="'Edit checkpoint'" :buttonFunction="openEditCheckpoint" />
            <ActionButton v-if="canManageCheckpointTags" :icon="getAppIcon('tag')"
                v-tooltip="'Manage checkpoint tags'" @click="openCheckpointTagMenu" />
            <ActionButton v-if="!platformStore.isWeb" :icon="getAppIcon('revert')" v-tooltip="$t('components.checkpointItem.revertToCheckpoint')"
                @click="revertToVersion(checkpoint.ownerId, checkpoint.checkpoint_id)" />
            <ActionButton v-if="!platformStore.isWeb && !checkpoint.is_downloaded" :icon="getAppIcon('cloud-down')"
                v-tooltip="$t('components.checkpointItem.downloadCheckpoint')" @click="downloadCheckpoint(checkpoint.checkpoint_id)" />
            <ActionButton v-if="!platformStore.isWeb && checkpoint.is_downloaded" :icon="getAppIcon('launch')"
                v-tooltip="$t('components.checkpointItem.openCheckpoint')" @click="viewVersion(checkpoint.ownerId, checkpoint.checkpoint_id)" />
            <ActionButton v-if="entitlementStore.canShareLink && userStore.canDo('manage_share_links') && checkpoint.synced && !accountStore.isStudioAuth" :icon="getAppIcon('data-upload')" v-tooltip="$t('components.checkpointItem.shareCheckpoint')" @click="openShareModal" />
            <ActionButton v-if="userStore.canDo('delete_checkpoint')" :icon="getAppIcon('trash')" v-tooltip="$t('components.checkpointItem.deleteCheckpoint')"
                @click="prepDeletePopUpModal(checkpoint.checkpoint_id)" />
        </div>

        <div v-if="!isItemExpanded && (checkpoint.tags?.length || checkpoint.pin_count)"
            class="checkpoint-selector-indicators">
            <span v-if="checkpoint.pin_count" class="checkpoint-pin"
                v-tooltip="`Pinned by ${checkpoint.pin_count} ${checkpoint.pin_count === 1 ? 'dependency' : 'dependencies'}`">
                <img class="checkpoint-pin-icon" :src="getAppIcon('dependency')">
                {{ checkpoint.pin_count }}
            </span>
            <span v-for="tag in visibleCheckpointTags" :key="tag.id" class="checkpoint-tag"
                v-tooltip="tag.name">{{ tag.name }}</span>
            <span v-if="overflowCheckpointTags.length" class="checkpoint-tag checkpoint-tag-overflow"
                v-tooltip="overflowCheckpointTags.map(tag => tag.name).join(', ')">
                +{{ overflowCheckpointTags.length }}
            </span>
        </div>

    </div>
</template>

<script setup>
import { useIconStore } from '@/stores/icons';
const iconStore = useIconStore();

const getAppIcon = (iconName) => {
    const icon = iconStore.getAppIcon(iconName);
    return icon
};
// imports
import { ref, onMounted, onBeforeUnmount, computed, nextTick, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import utils from '@/services/utils';
import { generateAvatar } from '@/lib/avatar';
import { checkpointCommentText, formatCheckpointVersion } from '@/lib/checkpointVersion';
import { canActOnAsset, canCreateCheckpointForItem } from '@/lib/permissions';

// services
import { SyncService } from "@/services";
import { CheckpointService } from "@/services";

// stores/state imports
import { useTrayStates } from '@/stores/TrayStates';
import { useUserStore } from '@/stores/users';
import { useAssetStore } from '@/stores/assets';
import { useNotificationStore } from '@/stores/notifications';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { usePlatformStore } from '@/stores/platform';
import { useAccountStore } from '@/stores/accounts';
import { useEntitlementStore } from '@/stores/entitlements';
import { useMenu } from '@/stores/menu';

const { t, locale } = useI18n();

// components
import CheckpointListSkeleton from '@/instances/common/components/CheckpointListSkeleton.vue';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import { useProjectStore } from '@/stores/projects';
import { FSService, AssetService } from '@/services';

// props
const props = defineProps({
    checkpoint: {
        type: Object,
        required: true
    },
    assetHash: {
        type: String,
        default: ''
    },
    expandedId: {
        type: String,
        default: ''
    }
});

// emits
const emit = defineEmits(['refreshCheckpoints', 'update-asset-hash', 'update-expanded']);

// stores/states
const modals = useDesktopModalStore();
const userStore = useUserStore();
const trayStates = useTrayStates();
const assetStore = useAssetStore();
const notificationStore = useNotificationStore();
const projectStore = useProjectStore();
const platformStore = usePlatformStore();
const accountStore = useAccountStore();
const entitlementStore = useEntitlementStore();
const menu = useMenu();

// refs
const itemVersionId = ref(null);
const elements = ref([]);
const justViewed = ref('');
const MAX_VISIBLE_TAGS = 3;
const checkpointFileInUseCode = 'checkpoint_file_in_use';
const checkpointFilePermissionCode = 'checkpoint_file_permission_denied';
const checkpointFileReplaceCode = 'checkpoint_file_replace_failed';

// computed properties
const isItemExpanded = computed(() => props.expandedId === props.checkpoint.checkpoint_id);
const versionLabel = computed(() => formatCheckpointVersion(props.checkpoint.version_number));
const commentText = computed(() => checkpointCommentText(props.checkpoint.comment, props.checkpoint.version_number));
const checkpointTags = computed(() => Array.isArray(props.checkpoint.tags) ? props.checkpoint.tags : []);
const visibleCheckpointTags = computed(() => checkpointTags.value.slice(0, MAX_VISIBLE_TAGS));
const overflowCheckpointTags = computed(() => checkpointTags.value.slice(MAX_VISIBLE_TAGS));
const canEditCheckpoint = computed(() => canCreateCheckpointForItem(assetStore.selectedAsset));
const openEditCheckpoint = () => {
    if (!canEditCheckpoint.value) return;
    modals.editCheckpoint = props.checkpoint;
    modals.setModalVisibility('editCheckpointModal', true);
};
const canManageCheckpointTags = computed(() => canActOnAsset('manage_dependencies', assetStore.selectedAsset));

// methods
const openCheckpointTagMenu = (event) => {
    if (!canManageCheckpointTags.value) return;
    menu.checkpointTagMenuData = { checkpoint: props.checkpoint };
    menu.showContextMenu(event, 'checkpointTagMenu', true);
};

const downloadCheckpoint = async (checkpointId) => {
    try {
        await SyncService.DownloadCheckpoint(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, checkpointId);
        emit('refreshCheckpoints');
    } catch (error) {
        notificationStore.errorNotification(t('components.checkpointItem.errorDownloading'), error);
    }
};

const getRevertErrorNotification = (error) => {
    const message = error?.message || String(error);
    if (message.includes(checkpointFileInUseCode)) {
        return {
            title: t('components.checkpointItem.fileInUseTitle'),
            message: t('components.checkpointItem.fileInUseMessage'),
        };
    }
    if (message.includes(checkpointFilePermissionCode)) {
        return {
            title: t('components.checkpointItem.filePermissionTitle'),
            message: t('components.checkpointItem.filePermissionMessage'),
        };
    }
    if (message.includes(checkpointFileReplaceCode)) {
        return {
            title: t('components.checkpointItem.fileReplaceTitle'),
            message: t('components.checkpointItem.fileReplaceMessage'),
        };
    }
    return {
        title: t('components.checkpointItem.errorReverting'),
        message,
    };
};

const revertToVersion = (id, checkpointId) => {
    notificationStore.cancleFunction = SyncService.CancelSync
    notificationStore.canCancel = true
    CheckpointService.RevertToCheckpoint(projectStore.activeProject.uri, projectStore.getActiveProjectUrl, id, checkpointId)
        .then((response) => {
            emit('update-asset-hash');
            emit('refreshCheckpoints');
            assetStore.refreshDisplayedFilesStatus()
        })
        .catch((error) => {
            const notification = getRevertErrorNotification(error);
            notificationStore.addNotification(
                notification.title,
                notification.message,
                "error",
                false
            )
        });
    trayStates.navigateBack();
};

const viewVersion = (id, checkpointId) => {
    CheckpointService.ViewCheckpoint(projectStore.activeProject.uri, checkpointId, id, assetStore.selectedAsset.name, assetStore.selectedAsset.extension)
        .then((response) => {
        })
        .catch((error) => {
            notificationStore.addNotification(
                t('components.checkpointItem.errorReverting'),
                error.message,
                "error",
                false
            )
        });
};

let timeoutId;

const enterCheckpoint = (event) => {
    if (!isItemExpanded.value) {
        emit('update-expanded', props.checkpoint.checkpoint_id)

        nextTick(() => {
            const element = event.target.closest('.checkpoint-item');
            if (element) element.scrollIntoView({ behavior: 'smooth', block: 'start' });
        });
    };
};

// Collapses the current checkpoint.
const leaveCheckpoint = (event) => {
    emit('update-expanded', '')
    nextTick(() => {
        const element = event.target.closest('.checkpoint-item');
        if (element) element.scrollIntoView({ behavior: 'smooth', block: 'center' });
    });
};

// Closes all expanded checkpoints.
const closeAllCheckpoints = () => {
    emit('update-expanded', '')
}

const deleteVersion = async () => {
    let checkpoint_id = itemVersionId.value;
    CheckpointService.DeleteCheckpoint(projectStore.activeProject.uri, checkpoint_id)
        .then((response) => {
            emit('refreshCheckpoints');
            projectStore.refreshActiveProject();
        })
        .catch((error) => {
            notificationStore.addNotification(
                t('components.checkpointItem.errorDeleting'),
                error.message,
                "error",
                false
            )
        });

    modals.setModalVisibility('popUpModal', false);
    modals.setModalVisibility('projectMenu', false);
};

// Opens the share modal with this checkpoint's ID.
const openShareModal = () => {
    trayStates.shareModalData = {
        checkpointIds: [props.checkpoint.checkpoint_id],
        label: props.checkpoint.comment || '',
    };
    modals.setModalVisibility('shareModal', true);
};

const prepDeletePopUpModal = (checkpointId) => {
    trayStates.popUpModalTitle = t('components.checkpointItem.deleteCheckpointTitle');
    trayStates.popUpModalMessage = t('components.checkpointItem.deleteCheckpointConfirm');
    trayStates.popUpModalIcon = 'trash';
    itemVersionId.value = checkpointId;
    trayStates.popUpModalFunction = deleteVersion;
    modals.setModalVisibility('popUpModal', true);
};

onMounted(() => {
    // Access the list elements
    elements.value = document.querySelectorAll('.checkpoint-item-meta');
});

onBeforeUnmount(() => {
});

</script>

<style scoped>
@import "@/assets/desktop.css";

.checkpoint-item {
    z-index: 1;
    box-sizing: border-box;
    display: flex;
    flex-direction: row;
    align-items: center;
    justify-content: center;
    width: 100%;
    padding: .2rem .5rem ;
    flex-wrap: wrap;
    opacity: 0;
    animation: fadeIn .4s ease-in-out forwards;
    border-radius: var(--normal-radius);
    outline: var(--transparent-line);
    outline-offset: -1px;
    background-color: var(--surface-2);
    border-radius: var(--large-radius);
    transition: all .2s ease-in-out;
}

@keyframes fadeIn {
    from {
        opacity: 0;
    }

    to {
        opacity: 1;
    }
}

.checkpoint-item-attachment{
    display: flex;
    /* background-color: crimson; */
}

.checkpoint-item:hover .checkpoint-item-attachment {
    display: none;
}

.menu-divider{
	height: 5px;
	margin-top: 10px;
    border-bottom: 1px solid var(--border-strong);
}

.checkpoint-item-recent {
    background-color: rgba(0, 0, 0, 0.185);
    border-radius: var(--small-radius);
    outline: var(--solid-line);
}

.checkpoint-item-thumb {
    box-sizing: border-box;
    position: relative;
    width: 96px;
    aspect-ratio: 16/9;
    overflow: hidden;
    padding-left: .4rem;
}

.checkpoint-item-snapshot {
    position: relative;
    overflow: hidden;
    box-sizing: border-box;
    /* background-color: rgb(92, 92, 92); */
    height: 100%;
    width: 30%;
    width: 100%;
    aspect-ratio: 16/9;
    border-radius: var(--small-radius);
}


.thumbs {
    width: 100%;
    box-sizing: border-box;
    height: 100%;
    overflow: hidden;
    display: flex;
    align-items: center;
    object-fit: cover;
}

.checkpoint-item-thumb-active {
    width: 100%;
    aspect-ratio: 16/9;
    padding-left: .0;
}

.checkpoint-item:focus-within .checkpoint-item-thumb:hover {
    background-color: darkorange;
    width: 100%;
    height: 200px;
}

.checkpoint-item-static {
    position: absolute;
    background-color: darkkhaki;
    width: 333px;
    height: 200px;
    display: flex;
    justify-content: end;
    align-items: center;
}

.checkpoint-actions {
    z-index: 1;
    box-sizing: border-box;
    background-color: coral;
    overflow: hidden;
    width: 333px;
    width: max-content;
    height: 80%;
    height: 100%;
    display: flex;
    flex-direction: column;
    gap: 1rem;
    align-items: center;
    justify-content: space-evenly;
}

.checkpoint-item-content {
    width: 100%;
    box-sizing: border-box;
    height: 100%;
    overflow: hidden;
    display: flex;
    flex-direction: row;
    overflow: hidden;
    align-items: center;
    padding: .2rem .2rem;
    padding-left: .4rem;
    flex: 1;
    height: max-content;
    /* background-color: indigo; */
    gap: .5rem;
    position: relative;
}

.checkpoint-item-content-active {
    padding-top: .5rem;
    flex: auto;
    align-items: flex-start;
}

.checkpoint-item-profile {
    box-sizing: border-box;
    display: flex;
    flex-direction: row;
    align-items: center;
    justify-content: center;
    min-width: min-content;
    height: 100%;
    /* background-color: goldenrod; */
}

.checkpoint-item-data {
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    width: 100%;
    min-width: 0;
    height: 100%;
    /* background-color: royalblue; */
}

.checkpoint-item-header {
    box-sizing: border-box;
    display: flex;
    align-items: center;
    gap: .4rem;
    width: 100%;
    min-width: 0;
}

.checkpoint-item-header-active {
    align-items: flex-start;
}

.checkpoint-item-message-scroll {
    flex: 1;
    min-width: 0;
}

.checkpoint-item-meta {
    box-sizing: border-box;
    overflow: hidden;
    display: flex;
    height: 100%;
    width: 100%;
    white-space: nowrap;
    align-items: center;
    height: 20px;
    text-overflow: ellipsis;
}

.checkpoint-item-meta-active {
    width: 100%;
    display: flex;
    white-space: pre-wrap;
    height: min-content;
    /* margin-bottom: 10px; */
    /* border-bottom: var(--transparent-line); */
    transition: all 0.2s linear;

}

.checkpoint-item-label-text {
    /* background-color: indianred; */
    font-family: var(--font-family-interface);
    font-size: 12px;
    color: var(--text-muted);
    width: 100%;
    max-width: 100%;
    /* display: flex; */
}

.checkpoint-item-message {
    font-weight: 400;
    text-overflow: ellipsis;
    font-size: 14px;

}

.checkpoint-item-version {
    display: inline-flex;
    align-items: center;
    flex-shrink: 0;
    box-sizing: border-box;
    padding: 1px 6px;
    border: 1px solid color-mix(in oklch, var(--accent) 45%, var(--border-strong));
    border-radius: var(--tiny-radius);
    background-color: color-mix(in oklch, var(--accent) 10%, transparent);
    color: var(--text);
    font-size: 11px;
    font-weight: 600;
    line-height: 1.25;
    font-variant-numeric: tabular-nums;
    letter-spacing: 0.02em;
}

.checkpoint-item-header-active .checkpoint-item-version {
    margin-top: 1px;
}

.large {
    font-size: 14px;
}

.checkpoint-item-actions {
    box-sizing: border-box;
    display: none;
    /* display: flex; */
    flex-direction: column;
    flex-direction: row;
    max-width: 100%;
    align-self: stretch;
    align-items: center;
    justify-content: space-evenly;
    gap: 2%;
}


.checkpoint-item:hover {
    /* outline: var(--solid-line); */
    border-radius: var(--normal-radius);
    background-color: var(--surface-3);
}

.checkpoint-item:hover .checkpoint-item-actions {
    display: flex;
}

.close-button{
    position: absolute;
    top: 3;
    right: 0;
}

.full-checkpoint-item-actions {
    padding: .3rem .2rem;
    box-sizing: border-box;
    display: flex;
    flex-direction: column;
    flex-direction: row;
    max-width: 100%;
    width: 100%;
    align-self: stretch;
    align-items: center;
    justify-content: space-evenly;
}

.checkpoint-active {
    background-color: var(--selected);
}

.checkpoint-active:hover {
    background-color: var(--selected);
}

.checkpoint-active .checkpoint-item-label-text {
    color: var(--accent-fg);
}

.checkpoint-active .checkpoint-tag,
.checkpoint-active .checkpoint-pin {
    color: var(--accent-fg);
}

.checkpoint-active .checkpoint-tag {
    border-color: color-mix(in oklch, var(--accent-fg) 65%, transparent);
}

.checkpoint-active .checkpoint-item-version {
    background-color: color-mix(in oklch, var(--accent-fg) 10%, transparent);
    border-color: color-mix(in oklch, var(--accent-fg) 55%, transparent);
    color: var(--accent-fg);
}

.checkpoint-active .menu-divider {
    border-bottom-color: color-mix(in oklch, var(--accent-fg) 55%, transparent);
}

.profile-picture {
    background-color: red;
    height: 24px;
    min-width: 24px;
    overflow: hidden;
    display: flex;
    align-items: center;
    border-radius: 50%;
    /* padding: 5px; */
}

.profile-img {
    width: 100%;
    height: 100%;
}

.checkpoint-selector-indicators {
    display: flex;
    flex: 0 0 100%;
    flex-wrap: nowrap;
    align-items: center;
    gap: .25rem;
    width: 100%;
    padding: .15rem .4rem .25rem 2.3rem;
    box-sizing: border-box;
    background-color: transparent;
    overflow: hidden;
}

.checkpoint-tag {
    display: inline-flex;
    max-width: 108px;
    padding: .1rem .3rem;
    border: 1px solid var(--border-strong);
    border-radius: var(--pill-radius);
    color: var(--text);
    font-size: .72rem;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

.checkpoint-tag-overflow {
    flex-shrink: 0;
}

.checkpoint-pin {
    display: inline-flex;
    align-items: center;
    gap: .2rem;
    color: var(--text-muted);
    font-size: .72rem;
}

.checkpoint-pin-icon {
    width: .9rem;
    height: .9rem;
}
</style>



