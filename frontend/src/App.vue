<template>
    <div class="app-root">
        <router-view />
    </div>
</template>

<script setup>

import { ref, onMounted, onBeforeUnmount, computed, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useNotificationStore } from './stores/notifications';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useSyncConflictStore } from '@/stores/syncConflict';
import { useAgentApprovalStore } from '@/stores/agentApproval';
import { useAgentScriptActions } from '@/composables/useAgentScriptActions';
import { Events } from "@wailsio/runtime";
import emitter from '@/lib/mitt';
import { navigateToBrowserItem, navigateToBrowserItemById } from '@/lib/itemNavigation';
import { pullData, refreshFromReplica } from '@/lib/sync';
import { isActiveProjectChange, projectDataChangedEvent } from '@/lib/projectDataChanges';

import { useAssetStore } from '@/stores/assets';
import { useCollectionStore } from '@/stores/collections';
import { useCommonStore } from '@/stores/common';
import { usePaneStore } from '@/stores/panes';
import { useProjectStore } from './stores/projects';
import { useStudioStore } from './stores/studio';
import { AppService, AssetService, AuthService, CollectionService, ProjectService, SyncService } from "@/services";
import { System } from "@wailsio/runtime";
import { LogService } from '@/services';
import { useStageStore } from './stores/stages';
import { useMenu } from '@/stores/menu';
import { useAccountStore } from '@/stores/accounts';
import { useEntitlementStore } from '@/stores/entitlements';
import { useSettingsStore } from '@/stores/settings';
import { useThemeStore } from '@/stores/theme';
import { usePlatformStore } from '@/stores/platform';
import { useIntegrationStore } from '@/stores/integrations';
import { useUserStore } from '@/stores/users';
import { useDashboardWidgetStore } from '@/stores/dashboardWidget';
import { prepareNotificationAudio } from '@/lib/notificationSounds';

// Platform detection
const menu = useMenu();
const router = useRouter();
const platformStore = usePlatformStore();
const projectStore = useProjectStore();
const integrationStore = useIntegrationStore();
const assetStore = useAssetStore();
const collectionStore = useCollectionStore();
const commonStore = useCommonStore();
const paneStore = usePaneStore();
const notificationStore = useNotificationStore();
const modals = useDesktopModalStore();
const syncConflictStore = useSyncConflictStore();
const agentApprovalStore = useAgentApprovalStore();
const agentScriptActions = useAgentScriptActions();
const themeStore = useThemeStore();
const settingsStore = useSettingsStore();
const stageStore = useStageStore();
const studioStore = useStudioStore();
const userStore = useUserStore();
watch(() => userStore.user?.id, notificationStore.loadAlertSound, { immediate: true, flush: 'sync' });
useDashboardWidgetStore();

const enableNotificationAudio = () => {
    void prepareNotificationAudio();
    window.removeEventListener('click', enableNotificationAudio, true);
    window.removeEventListener('keydown', enableNotificationAudio, true);
};
window.addEventListener('click', enableNotificationAudio, true);
window.addEventListener('keydown', enableNotificationAudio, true);

let stopAlertSoundEvents;
if (platformStore.isWeb) {
    emitter.on('add_message', notificationStore.handleAlertSound);
    stopAlertSoundEvents = () => emitter.off('add_message', notificationStore.handleAlertSound);
} else {
    stopAlertSoundEvents = Events.On('add_message', ({ data }) => notificationStore.handleAlertSound(data));
}
onBeforeUnmount(() => {
    stopAlertSoundEvents?.();
    emitter.off('use-update-sync-changed', updateReplicaWatch);
    if (!platformStore.isWeb && typeof SyncService.StopReplicaWatch === 'function') {
        SyncService.StopReplicaWatch().catch(() => {});
    }
    window.removeEventListener('click', enableNotificationAudio, true);
    window.removeEventListener('keydown', enableNotificationAudio, true);
});

watch(
    [
        () => projectStore.activeProject?.uri || null,
        () => projectStore.activeProjectCanQuery,
    ],
    () => integrationStore.initializeForActiveProject(),
    { immediate: true }
);
const accountStore = useAccountStore();
const replicaWatchActive = ref(false);
let replicaWatchChange = Promise.resolve();
let replicaWatchRevision = 0;

function updateReplicaWatch() {
    if (platformStore.isWeb) return;
    const project = projectStore.activeProject;
    const remoteUrl = project ? projectStore.getActiveProjectUrl : null;
    const canWatch = Boolean(
        project?.uri &&
        project?.id &&
        projectStore.getActiveProject?.is_downloaded &&
        projectStore.activeProjectCanQuery &&
        remoteUrl &&
        userStore.isUserAuthenticated &&
        !accountStore.isOfflineMode &&
        projectStore.selectedStudio &&
        (projectStore.selectedStudio.name !== "Personal" || projectStore.isCloudHosted)
    );
    const revision = ++replicaWatchRevision;
    replicaWatchActive.value = false;
    replicaWatchChange = replicaWatchChange.then(async () => {
        if (revision !== replicaWatchRevision) return;
        if (!canWatch) {
            await SyncService.StopReplicaWatch();
            return;
        }
        const started = await SyncService.StartReplicaWatch(project.uri, remoteUrl, project.id);
        if (revision === replicaWatchRevision) replicaWatchActive.value = started;
    }).catch((error) => console.error('Failed to update replica watch:', error));
}

watch(
    [
        () => projectStore.selectedStudio?.api,
        () => userStore.user?.id,
        () => projectStore.activeProject?.uri || null,
        () => projectStore.activeProject?.id || null,
        () => projectStore.activeProject ? projectStore.getActiveProjectUrl : null,
        () => projectStore.getActiveProject?.is_downloaded || false,
        () => projectStore.activeProjectCanQuery,
        () => userStore.isUserAuthenticated,
        () => accountStore.isOfflineMode,
    ],
    () => updateReplicaWatch()
);
const entitlementStore = useEntitlementStore();



const disableMenu = () => {
    // Only disable context menu on desktop
    if (platformStore.isWeb || System.IsDebug) {
        return
    }

    // prevent context menu
    document.addEventListener('contextmenu', e => {
        e.preventDefault();
        return false;
    }, { capture: true })

    // prevent drag click selection
    document.addEventListener('selectstart', e => {
        e.preventDefault();
        return false;
    }, { capture: true })
}

const handleProgressUpdate = (progressData) => {
    notificationStore.updateProgress(progressData);
};

const handleProjectDataChanged = (change) => {
    const activeProject = projectStore.activeProject;
    if (!isActiveProjectChange(change, activeProject)) return;
    emitter.emit('refresh-browser', {
        assetIds: change.asset_ids || [],
        changes: change.changes || [],
    });
};

const handleSyncConflict = (conflictData) => {
    console.log('Sync conflict detected:', conflictData);
    syncConflictStore.setConflicts(
        conflictData.projectPath,
        conflictData.remoteURL,
        conflictData.conflicts
    );
    modals.setModalVisibility('syncConflictModal', true);
};

const handleIntegrationPushComplete = (result) => {
    const integrationName = result?.integration?.toUpperCase() || 'integration';
    notificationStore.addNotification(
        `Preview sent to ${integrationName}`,
        `${result?.pushed || 1} asset preview uploaded successfully.`,
        'success'
    );
};

const handleIntegrationPushFailed = (result) => {
    const integrationName = result?.integration?.toUpperCase() || 'integration';
    notificationStore.errorNotification(
        `Failed to send preview to ${integrationName}`,
        result?.error
    );
};

const handleAgentApprovalRequest = (payload) => {
    if (!payload || !payload.id) return;
    agentApprovalStore.enqueueRequest(payload);
    modals.setModalVisibility('agentApprovalModal', true);
};

const handleAgentTerminated = () => {
    agentApprovalStore.clear();
    modals.setModalVisibility('agentApprovalModal', false);
};

const handleopenClusttaFile = async (filePath) => {
    if (!filePath) return;

    try {
        const fileInfo = await ProjectService.InspectClusttaFile(filePath);
        if (!fileInfo || !fileInfo.valid) {
            notificationStore.errorNotification("Invalid Project", "The selected file is not a valid Clustta project.");
            return;
        }

        await projectStore.openClusttaFile(fileInfo);
    } catch (error) {
        console.error('Failed to open project file:', error);
        notificationStore.errorNotification("Failed to Open Project", error);
    }
};

const handleExtensionPackage = (filePath) => {
    if (!filePath) return;
    settingsStore.pendingExtensionPackagePath = filePath;
    settingsStore.pendingTab = 'extensions';
    stageStore.setStageVisibility('settings', true);
};

// Resolves a reactive predicate to truthy or rejects on timeout.
const waitForReactive = (predicate, { timeout = 60000 } = {}) =>
    new Promise((resolve, reject) => {
        if (predicate()) return resolve();
        let timer;
        const stop = watch(predicate, (ready) => {
            if (!ready) return;
            clearTimeout(timer);
            stop();
            resolve();
        });
        timer = setTimeout(() => { stop(); reject(new Error('timeout')); }, timeout);
    });

// Navigates the browser to the deep-link target and opens the details pane.
const resolveDeepLinkTarget = async ({ assetId, collectionId, collectionPath }) => {
    const projectUri = projectStore.activeProject?.uri;
    if (!projectUri) return;

    try {
        if (assetId) {
            await navigateToBrowserItemById(assetId, 'asset', { projectUri, scroll: true });
            return;
        }
        if (collectionId) {
            await navigateToBrowserItemById(collectionId, 'collection', { projectUri });
            return;
        }
        if (collectionPath) {
            try {
                const collection = await CollectionService.GetCollectionByPath(projectUri, collectionPath);
                if (collection?.id) {
                    await navigateToBrowserItem(collection, { itemType: 'collection', projectUri });
                    return;
                }
            } catch (_) { /* fall through to notification */ }
            notificationStore.addNotification(
                "Not Found",
                `Could not find collection "${collectionPath}" in this project.`,
                "warning"
            );
        }
    } catch (error) {
        console.error('Deep link target resolution failed:', error);
        notificationStore.addNotification(
            "Deep Link Failed",
            `Could not open the requested item: ${error?.message || error}`,
            "warning"
        );
    }
};

// Processes a clustta:// URL. Grammars:
// clustta://sso-complete | clustta://invite?studio=<name>
// clustta://open?studio=<name>&project=<id>[&asset=<id>|&collection=<id>|&collectionPath=<path>]
const handleDeepLink = async (rawUrl) => {
    if (!rawUrl) return;
    let url;
    try {
        url = new URL(rawUrl);
    } catch (error) {
        console.error('Failed to parse deep link:', error);
        return;
    }
    if (url.protocol !== 'clustta:') return;

    const action = url.hostname || url.pathname.replace(/^\/+/, '');
    if (action === 'sso-complete') {
        return;
    }
    if (action === 'invite') {
        const serverUrl = url.searchParams.get('server');
        const inviteToken = url.searchParams.get('token');
        const studioName = url.searchParams.get('studio');
        if (serverUrl && inviteToken) {
            router.push({
                path: '/auth/studio-setup',
                query: {
                    type: 'self-hosted',
                    mode: 'invite',
                    url: serverUrl,
                    token: inviteToken,
                    name: studioName || ''
                }
            });
            return;
        }
        if (!studioName) return;
        const matchingStudio = projectStore.studios.find(
            (s) => s.name.toLowerCase() === studioName.toLowerCase()
        );
        if (matchingStudio) {
            projectStore.selectStudio(matchingStudio);
            notificationStore.successNotification(
                "Studio Invitation",
                `Switched to studio "${matchingStudio.name}"`
            );
        } else {
            notificationStore.addNotification(
                "Studio Not Found",
                `Studio "${studioName}" was not found. You may need to sync first.`,
                "warning"
            );
        }
        return;
    }
    if (action === 'reset-password') {
        const serverUrl = url.searchParams.get('server') || '';
        const resetToken = url.searchParams.get('token') || '';
        const studioName = url.searchParams.get('studio') || '';
        router.push({
            path: '/auth/forgot-password',
            query: {
                mode: 'studio',
                studioUrl: serverUrl,
                token: resetToken,
                name: studioName,
                mailConfigured: '0'
            }
        });
        return;
    }
    if (action === 'open') {
        const studioName = url.searchParams.get('studio');
        const projectId = url.searchParams.get('project');
        if (!projectId) {
            notificationStore.addNotification(
                "Invalid Deep Link",
                "Missing project identifier.",
                "warning"
            );
            return;
        }

        if (studioName) {
            const studio = projectStore.studios.find(
                (s) => s.name.toLowerCase() === studioName.toLowerCase()
            );
            if (!studio) {
                notificationStore.addNotification(
                    "Studio Not Found",
                    `Studio "${studioName}" was not found. You may need to sync first.`,
                    "warning"
                );
                return;
            }
            if (projectStore.selectedStudio?.name !== studio.name) {
                await projectStore.selectStudio(studio);
            }
        }

        const project = projectStore.projects.find((p) => p.id === projectId);
        if (!project) {
            notificationStore.addNotification(
                "Project Not Found",
                "This project isn't available locally. Sync the studio or open the project once to use this link.",
                "warning"
            );
            return;
        }

        if (projectStore.activeProject?.id !== projectId) {
            await projectStore.gotoProject(project);
        }
        if (!projectStore.activeProjectCanQuery) return;
        stageStore.setStageVisibility('browser', true);

        const assetId = url.searchParams.get('asset');
        const collectionId = url.searchParams.get('collection');
        const collectionPath = url.searchParams.get('collectionPath');
        if (!assetId && !collectionId && !collectionPath) return;

        try {
            await waitForReactive(
                () => projectStore.activeProject?.id === projectId && assetStore.assetsLoaded
            );
        } catch (_) {
            notificationStore.addNotification(
                "Deep Link Timeout",
                "Project did not finish loading in time.",
                "warning"
            );
            return;
        }

        await resolveDeepLinkTarget({ assetId, collectionId, collectionPath });
    }
};

if (platformStore.isWeb) {
    emitter.on('progress-update', handleProgressUpdate);
    emitter.on('sync-conflict', handleSyncConflict);
    emitter.on(projectDataChangedEvent, handleProjectDataChanged);
} else {
    Events.On('progress-update', async (message) => {
        handleProgressUpdate(message.data);
    });
    Events.On('sync-conflict', async (message) => {
        handleSyncConflict(message.data);
    });
    Events.On(projectDataChangedEvent, async (message) => {
        handleProjectDataChanged(message.data);
    });
    Events.On('integration-push-complete', async (message) => {
        handleIntegrationPushComplete(message.data);
    });
    Events.On('integration-push-failed', async (message) => {
        handleIntegrationPushFailed(message.data);
    });
    Events.On('open-project-file', async (message) => {
        const filePath = message.data;
        console.log('Opening project file:', filePath);
        await handleopenClusttaFile(filePath);
    });
    Events.On('open-extension-file', (message) => {
        const filePath = message.data;
        console.log('Opening extension package:', filePath);
        handleExtensionPackage(filePath);
    });
    Events.On('deep-link', async (message) => {
        const rawUrl = message.data;
        console.log('Deep link received:', rawUrl);
        handleDeepLink(rawUrl);
    });
    Events.On('agent-editor-action', agentScriptActions.handleEditorAction);
    Events.On('agent-tool-approval-request', async (message) => {
        handleAgentApprovalRequest(message.data);
    });
    Events.On('agent-cancelled', async () => {
        handleAgentTerminated();
    });
    Events.On('agent-done', async () => {
        // Drain any stale approval requests when the run finishes.
        if (agentApprovalStore.pendingCount > 0) handleAgentTerminated();
    });
    emitter.on('handle-deep-link', handleDeepLink);
}

disableMenu();

async function updateFileStates() {
    if (!projectStore.projects.length) {
        return
    }
    try {
        await assetStore.refreshDisplayedFilesStatus()
    } catch (err) {
        console.log(err)
        LogService.LogError("error procesing file status: " + err.message)
    }
}

const operationsActive = computed(() => {
    return stageStore.operationActive 
    || !!modals.activeModal || !!notificationStore.getProgress.running
    || !!menu.activeMenu || !assetStore.assetsLoaded || stageStore.activeStage !== 'browser'
});

// Periodically checks studio reachability when offline.
// Retries every 5 minutes until the server is reachable again.
function startConnectivityCheckInterval() {
    const RETRY_INTERVAL = 5 * 1000 * 60

    function run() {
        if (studioStore.appOnline) {
            setTimeout(run, RETRY_INTERVAL);
            return;
        }
        studioStore.checkStudioReachability().finally(() => {
            setTimeout(run, RETRY_INTERVAL);
        });
    }

    run();
}

// Polls for sync token changes when online.
// Only runs when a non-Personal studio is selected and the app is online.
function startCheckSycnTokenInterval() {
    async function run() {
        await replicaWatchChange;
        if (replicaWatchActive.value) {
            setTimeout(run, 5000);
            return
        }
        if (!userStore.isUserAuthenticated || accountStore.isOfflineMode) {
            setTimeout(run, 5000);
            return
        }
        if (!studioStore.appOnline) {
            setTimeout(run, 5000);
            return
        }
        if (operationsActive.value) {
            setTimeout(run, 1000);
            return
        }
        if (!projectStore.selectedStudio || (projectStore.selectedStudio.name == "Personal" && !projectStore.isCloudHosted)) {
            setTimeout(run, 1000);
            return
        }
        if (!projectStore.activeProject) {
            setTimeout(run, 1000);
            return
        }
        if (!projectStore.getActiveProject.is_downloaded) {
            setTimeout(run, 1000);
            return
        }
        if (!projectStore.activeProjectCanQuery) {
            setTimeout(run, 5000);
            return;
        }
        const revision = replicaWatchRevision;
        const polledProject = projectStore.activeProject;
        const polledRemote = projectStore.getActiveProjectUrl;
        ProjectService.GetSyncToken(polledRemote)
            .then(async (token) => {
                if (projectStore.activeProject?.uri !== polledProject.uri || projectStore.getActiveProjectUrl !== polledRemote) return;
                studioStore.appOnline = true;
                if (!token) return
                let syncToken = projectStore.activeProject.sync_token
                if (syncToken == token) return

                const localToken = await ProjectService.GetSyncToken(projectStore.activeProject.uri)
                projectStore.activeProject.sync_token = localToken
                if (localToken == token) return

                await projectStore.refreshActiveProject()
                if (!projectStore.getActiveProject.is_downloaded) return

                if (replicaWatchActive.value || revision !== replicaWatchRevision || projectStore.getActiveProject.is_unsynced) return;
                stageStore.operationActive = true;
                try {
                    await pullData();
                } finally {
                    stageStore.operationActive = false;
                }
            }).catch(async () => {
                try {
                    const [isAuthenticated] = await AuthService.IsAuthenticated();
                    if (!isAuthenticated) {
                        userStore.isUserAuthenticated = false;
                        studioStore.appOnline = true;
                        return;
                    }
                } catch {
                    // Authentication could not be checked because the server is unreachable.
                }
                if (projectStore.selectedStudio?.name !== 'Personal') {
                    studioStore.appOnline = false;
                }
            }).finally(() => {
                setTimeout(run, 5000);
            });

    }

    run();
}



onMounted(async () => {
    await platformStore.initialize();
    if (!settingsStore.startupPreferencesLoaded) {
        await settingsStore.initializeStartupView();
        await settingsStore.initializeInterfaceFont();
        await settingsStore.initializeInterfaceTextSize();
        await settingsStore.initializeMotionPreference();
        await settingsStore.initializeShowTypeIcons();
        await settingsStore.initializeShowFileTypeIcons();
        await settingsStore.initializeOverwriteDroppedFiles();
        await settingsStore.initializeOpenTextFilesInClustta();
    }
    if (!platformStore.isWeb) {
        Events.On('replica-updated', async (event) => {
            const payload = event?.data?.[0] || event?.data || {};
            if (payload.project_id && projectStore.activeProject?.id && payload.project_id !== projectStore.activeProject.id) {
                return;
            }
            await refreshFromReplica();
        });
        Events.On('replica-auth-required', () => {
            userStore.isUserAuthenticated = false;
        });
        Events.On('replica-access-revoked', async (event) => {
            const payload = event?.data?.[0] || event?.data || {};
            if (payload.project_id && projectStore.activeProject?.id && payload.project_id !== projectStore.activeProject.id) {
                return;
            }
            await projectStore.reloadActiveProject();
        });
        emitter.on('use-update-sync-changed', updateReplicaWatch);
        updateReplicaWatch();
        startCheckSycnTokenInterval();
        startConnectivityCheckInterval();
        settingsStore.refreshLocationsHealth();
        window.addEventListener('focus', () => settingsStore.refreshLocationsHealth());
        if (!userStore.isUserAuthenticated) {
            try {
                const pendingDeepLink = await AppService.GetPendingDeepLink();
                if (pendingDeepLink) {
                    await handleDeepLink(pendingDeepLink);
                }
            } catch (error) {
                console.error('Failed to process pending deep link:', error);
            }
        }
    }
});
</script>


<style scoped>
@import "@/assets/tray.css";

.app-root {
  width: 100vw;
  height: 100vh;
  overflow: hidden;
  position: fixed;
  top: 0;
  left: 0;
}
</style>


