import { defineStore } from "pinia";
import { Events } from "@wailsio/runtime";
import { LogService } from "@/services";
import { useProjectStore } from "./projects";
import { usePlatformStore } from "./platform";
import emitter from "@/lib/mitt";
import { friendlyErrorMessage } from "@/lib/errors";
import { DEFAULT_ALERT_SOUND, SILENT_NOTIFICATION_SOUND, playNotificationSound, resolveNotificationSound } from '@/lib/notificationSounds';

const ALERT_SOUND_STORAGE_PREFIX = 'clustta.alertSound.';
const ALERT_SOUND_INTERVAL_MS = 750;

export const useNotificationStore = defineStore("notifications", {
  state: () => ({
    notifications: [],
    alertSound: DEFAULT_ALERT_SOUND,
    alertSoundAccountId: '',
    lastAlertSoundAt: null,
    progress: {
      running: false,
      title: "",
      message: "",
      percentage: 0,
      current: 0,
      total: 0,
      extra_message: "",
      isMinimized: false,
      operationType: null, // 'read' or 'write'
      operation: null,
      phase: null,
    },
    activeWriteOperation: null,
    cancleFunction: null,
    canCancel: false,
  }),
  getters: {
    getNotifications: (state) => state.notifications,
    getProgress: (state) => state.progress,
    canStartWriteOperation: (state) => {
      // Can start write operation if no write operation is currently active
      return state.activeWriteOperation === null;
    },
  },
  actions: {
    loadAlertSound(accountId) {
      this.alertSoundAccountId = accountId || '';
      this.alertSound = DEFAULT_ALERT_SOUND;
      this.lastAlertSoundAt = null;
      if (!accountId) return;
      try {
        const saved = localStorage.getItem(`${ALERT_SOUND_STORAGE_PREFIX}${accountId}`);
        this.alertSound = resolveNotificationSound(saved, DEFAULT_ALERT_SOUND).id;
      } catch (error) {
        console.warn('Unable to load alert sound:', error);
      }
    },
    setAlertSound(id) {
      this.alertSound = resolveNotificationSound(id, DEFAULT_ALERT_SOUND).id;
      if (this.alertSoundAccountId) {
        try {
          localStorage.setItem(`${ALERT_SOUND_STORAGE_PREFIX}${this.alertSoundAccountId}`, this.alertSound);
        } catch (error) {
          console.warn('Unable to save alert sound:', error);
        }
      }
      void playNotificationSound(this.alertSound);
    },
    playAlertSound() {
      if (this.alertSound === SILENT_NOTIFICATION_SOUND) return;
      const now = Date.now();
      // An activity completion can also produce a toast for the same operation.
      if (this.lastAlertSoundAt !== null && now - this.lastAlertSoundAt < ALERT_SOUND_INTERVAL_MS) return;
      this.lastAlertSoundAt = now;
      void playNotificationSound(this.alertSound);
    },
    handleAlertSound(payload) {
      try {
        const notification = typeof payload === 'string' ? JSON.parse(payload) : payload;
        if (notification && notification.playSound !== false) this.playAlertSound();
      } catch (error) {
        console.warn('Unable to read alert notification:', error);
      }
    },
    notifyMetadataUpdate(result, successMessage = "", notifyOnSuccess = true) {
      if (result?.requires_sync) {
        const message = successMessage || "Updated successfully";
        this.addNotification(
          `${message}: Saved locally, sync required`,
          "The remote update was deferred. Sync when the project server is available.",
          "warning"
        );
      } else if (successMessage && notifyOnSuccess) {
        this.addNotification(successMessage, "", "success");
      }
    },
    addNotification(message, longMessage, type, hasUndo = false, { playSound = true } = {}) {
      let notification = {
        message: message,
        longMessage: longMessage,
        type: type,
        hasUndo: hasUndo,
        read: false,
        playSound,
      };
      this.notifications.unshift(notification);
      if (type === "error") {
        this.resetProgress();
        LogService.LogError(longMessage);
      }
      
      // Use mitt for web mode, Wails Events for desktop
      const platformStore = usePlatformStore();
      if (platformStore.isWeb) {
        emitter.emit("add_message", notification);
      } else {
        Events.Emit("add_message", notification);
      }

      const projectStore = useProjectStore();
      projectStore.refreshActiveProject();
    },
    errorNotification(defaultMessage, error) {
      // remove "Error calling method:" from beginning of error message if present
      let errorMesage;
      if (!error) {
        errorMesage = defaultMessage || 'An unknown error occurred';
      } else if (typeof error === "string" || error instanceof String) {
        try {
          const parsed = JSON.parse(error);
          errorMesage = parsed.message || error;
        } catch {
          errorMesage = error;
        }
      } else {
        errorMesage = error.message || error.toString() || defaultMessage || 'An unknown error occurred';
      }

      // Extract message from JSON-encoded error strings (e.g. 'Error: {"message":"...","kind":"RuntimeError"}')
      if (errorMesage) {
        const jsonMatch = errorMesage.match(/\{.*"message"\s*:\s*".*".*\}/);
        if (jsonMatch) {
          try {
            const parsed = JSON.parse(jsonMatch[0]);
            errorMesage = parsed.message || errorMesage;
          } catch {
            // keep original errorMesage
          }
        }
      }

      if (errorMesage.startsWith("Error calling method:")) {
        errorMesage = errorMesage.replace("Error calling method: ", "");
      }
      this.resetProgress();
      
      if (errorMesage === "cancelled" || errorMesage === "context canceled") {
        return;
      }

      // Map known error codes and patterns to user-friendly messages
      const friendly = friendlyErrorMessage(errorMesage);
      if (friendly) {
        errorMesage = friendly;
      } else if (errorMesage === "database is locked") {
        errorMesage = "project is busy";
      }

      if (errorMesage.length < 100) {
        this.addNotification(errorMesage, errorMesage, "error");
      } else {
        this.addNotification(defaultMessage, errorMesage, "error");
      }

      const projectStore = useProjectStore();
      projectStore.refreshActiveProject();
      LogService.LogError(errorMesage.long_message);
    },
    updateProgress(progressData) {
      let current = progressData.current;
      let total = progressData.total;
      let message = progressData.message;
      let title = progressData.title;
      let extra_message = progressData.extra_message;
      let operation_type = progressData.operation_type;

      let percentage = progressData.percentage;
      if (total === 0 || (current === total && percentage == 100)) {
        this.resetProgress();
      } else {
        this.progress.running = true;
        this.progress.title = title;
        this.progress.message = message;
        this.progress.percentage = percentage;
        this.progress.current = current;
        this.progress.total = total;
        this.progress.extra_message = extra_message;
        this.progress.operationType = operation_type;
        this.progress.operation = progressData.operation || null;
        this.progress.phase = progressData.phase || null;
        
        // Track active write operations
        if (operation_type === 'write') {
          this.activeWriteOperation = title;
        }
      }
    },
    minimizeProgress() {
      this.progress.isMinimized = true;
    },
    restoreProgress() {
      this.progress.isMinimized = false;
    },
    resetProgress() {
      this.progress = {
        running: false,
        title: "",
        message: "",
        percentage: 0,
        current: 0,
        total: 0,
        extra_message: "",
        isMinimized: false,
        operationType: null,
        operation: null,
        phase: null,
      };
      this.activeWriteOperation = null;

      const projectStore = useProjectStore();
      projectStore.refreshActiveProject();
    },
  },
});
