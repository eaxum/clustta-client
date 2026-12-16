<template>
  <div class="modal-container profile-modal-container" v-esc="closeModal" v-return="handleSave">
    <div class="profile-modal-header">
      <ActionButton
        :icon="getAppIcon(isEditing ? 'close' : 'edit')"
        :showLabel="false"
        :isActive="isEditing"
        v-tooltip="isEditing ? $t('modals.userProfile.cancelEdit') : $t('modals.userProfile.editProfile')"
        :buttonFunction="toggleEditMode"
      />
      <ActionButton
        v-if="profileUsername"
        :icon="getAppIcon('square-arrow-right-up')"
        :showLabel="false"
        v-tooltip="$t('modals.userProfile.openInWeb')"
        :buttonFunction="openInWeb"
      />
      <ActionButton
        v-if="profileUsername"
        :icon="getAppIcon('copy')"
        :showLabel="false"
        v-tooltip="$t('modals.userProfile.copyProfileLink')"
        :buttonFunction="copyProfileLink"
      />
    </div>

    <div class="profile-modal-body">
      <div class="profile-summary-top">
        <div
          class="modal-avatar-wrap"
          :class="{ 'is-editable': isEditing }"
          @click="isEditing ? triggerPhotoUpload() : null"
          v-tooltip="isEditing ? $t('modals.userProfile.changePhotoTooltip') : ''"
        >
          <img v-if="avatarPreview" class="modal-avatar-img" :src="avatarPreview" alt="Profile" />
          <img v-else class="modal-avatar-img" :src="generateAvatar(userStore.user?.id)" alt="Profile" />
        </div>
        <input
          ref="photoInput"
          type="file"
          accept="image/*"
          class="hidden-file-input"
          @change="handlePhotoSelected"
        />
        <div class="profile-identity">
          <div class="profile-name">{{ displayName }}</div>
          <div v-if="profileUsername" class="profile-handle">@{{ profileUsername }}</div>
          <div v-if="userStore.user?.email" class="profile-email">{{ userStore.user.email }}</div>
        </div>
      </div>

      <div class="profile-details-section">
        <div class="profile-detail-row">
          <div class="profile-detail-key">{{ $t('modals.userProfile.availability') }}</div>
          <div v-if="!isEditing" class="profile-detail-value availability-pill" :class="`status-${availability}`">
            {{ formatAvailability(availability) }}
          </div>
          <DropDownBox
            v-else
            :items="availabilityOptions"
            :selectedItem="formatAvailability(availability)"
            :onSelect="selectAvailability"
            :useFilter="false"
            :fullWidth="false"
            :minHeight="28"
          />
        </div>

        <div v-if="!accountStore.isStudioAuth" class="profile-detail-row">
          <div class="profile-detail-key">{{ $t('modals.userProfile.profileVisibility') }}</div>
          <div v-if="!isEditing" class="profile-detail-value">
            {{ isPublic ? $t('modals.userProfile.public') : $t('modals.userProfile.private') }}
          </div>
          <ToggleSwitch
            v-else
            :switchValueProp="isPublic"
            @click="isPublic = !isPublic"
          />
        </div>

        <div class="profile-detail-row bio-row">
          <div class="profile-detail-key">{{ $t('modals.userProfile.bio') }}</div>
          <div v-if="!isEditing" class="profile-detail-value bio-value">
            {{ bio || $t('modals.userProfile.noBio') }}
          </div>
          <textarea
            v-else
            v-model="bio"
            rows="3"
            class="bio-input"
            :placeholder="$t('modals.userProfile.bioPlaceholder')"
          ></textarea>
        </div>
      </div>

      <div class="profile-modal-actions">
        <ActionButton
          :icon="getAppIcon('person')"
          :label="$t('modals.userProfile.goToFullProfile')"
          :showLabel="true"
          :useOutline="true"
          :buttonFunction="goToFullProfile"
        />
        <ActionButton
          v-if="isEditing"
          :icon="getAppIcon('check')"
          :label="isSaving ? $t('modals.userProfile.saving') : $t('modals.userProfile.save')"
          :showLabel="true"
          :useOutline="true"
          :isActive="true"
          :isLoading="isSaving"
          :buttonFunction="handleSave"
        />
        <ActionButton
          v-else
          :icon="getAppIcon('close')"
          :label="$t('common.close') || 'Close'"
          :showLabel="true"
          :useOutline="true"
          :buttonFunction="closeModal"
        />
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { Browser, Clipboard } from '@wailsio/runtime';
import ActionButton from '@/instances/desktop/components/ActionButton.vue';
import DropDownBox from '@/instances/common/components/DropDownBox.vue';
import ToggleSwitch from '@/instances/common/components/ToggleSwitch.vue';
import { ProfileService } from '@/services';
import { useAccountStore } from '@/stores/accounts';
import { useDesktopModalStore } from '@/stores/desktopModals';
import { useIconStore } from '@/stores/icons';
import { useNotificationStore } from '@/stores/notifications';
import { usePlatformStore } from '@/stores/platform';
import { useStageStore } from '@/stores/stages';
import { useUserStore } from '@/stores/users';
import { generateAvatar } from '@/lib/avatar';

const WEB_APP_ORIGIN = 'https://app.clustta.com';

const accountStore = useAccountStore();
const iconStore = useIconStore();
const modals = useDesktopModalStore();
const notificationStore = useNotificationStore();
const platformStore = usePlatformStore();
const stage = useStageStore();
const userStore = useUserStore();
const { t } = useI18n();

const photoInput = ref(null);
const isEditing = ref(false);
const isSaving = ref(false);
const availability = ref('available');
const isPublic = ref(true);
const bio = ref('');
const pendingPhotoBase64 = ref('');

const AVAILABILITY_KEY_MAP = {
  available: 'modals.userProfile.availabilityAvailable',
  busy: 'modals.userProfile.availabilityBusy',
  not_looking: 'modals.userProfile.availabilityNotLooking',
  unavailable: 'modals.userProfile.availabilityNotLooking',
};

const availabilityOptions = computed(() => [
  t('modals.userProfile.availabilityAvailable'),
  t('modals.userProfile.availabilityBusy'),
  t('modals.userProfile.availabilityNotLooking'),
]);

const getAppIcon = (name) => iconStore.getAppIcon(name);

const formatAvailability = (val) => {
  const key = String(val || 'available').toLowerCase();
  const mappedKey = AVAILABILITY_KEY_MAP[key];
  if (mappedKey) return t(mappedKey);
  const label = key.replaceAll('_', ' ');
  return label ? label.charAt(0).toUpperCase() + label.slice(1) : '';
};

const displayName = computed(() => {
  const user = userStore.user;
  if (!user) return t('modals.userProfile.title');
  return `${user.first_name || ''} ${user.last_name || ''}`.trim() || user.username || t('modals.userProfile.title');
});

const profileUsername = computed(() => userStore.user?.username || '');

const avatarPreview = computed(() => {
  if (pendingPhotoBase64.value) {
    return pendingPhotoBase64.value.startsWith('data:')
      ? pendingPhotoBase64.value
      : `data:image/png;base64,${pendingPhotoBase64.value}`;
  }
  const photo = userStore.user?.photo;
  if (!photo) return '';
  if (photo.startsWith('data:') || photo.startsWith('http')) return photo;
  return `data:image/png;base64,${photo}`;
});

const publicProfileUrl = computed(() => {
  const origin = platformStore.isWeb ? window.location.origin : WEB_APP_ORIGIN;
  return `${origin}/user/${encodeURIComponent(profileUsername.value)}`;
});

const closeModal = () => {
  modals.setModalVisibility('userProfileModal', false);
};

const toggleEditMode = () => {
  isEditing.value = !isEditing.value;
};

const selectAvailability = (label) => {
  if (label === t('modals.userProfile.availabilityBusy')) {
    availability.value = 'busy';
    return;
  }
  if (label === t('modals.userProfile.availabilityNotLooking')) {
    availability.value = 'not_looking';
    return;
  }
  if (label === t('modals.userProfile.availabilityAvailable')) {
    availability.value = 'available';
    return;
  }
  availability.value = String(label || 'available').trim().toLowerCase().replaceAll(' ', '_');
};

const triggerPhotoUpload = () => {
  photoInput.value?.click();
};

const handlePhotoSelected = (event) => {
  const file = event.target?.files?.[0];
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => {
    const result = String(reader.result || '');
    pendingPhotoBase64.value = result.includes(',') ? result.split(',')[1] : result;
  };
  reader.readAsDataURL(file);
};

const goToFullProfile = () => {
  closeModal();
  stage.setStageVisibility('account', true);
};

const openInWeb = () => {
  if (!profileUsername.value) return;
  if (platformStore.isWeb) {
    window.open(publicProfileUrl.value, '_blank', 'noopener');
    return;
  }
  Browser.OpenURL(publicProfileUrl.value);
};

const copyProfileLink = async () => {
  if (!profileUsername.value) return;
  try {
    await Clipboard.SetText(publicProfileUrl.value);
  } catch {
    await navigator.clipboard?.writeText(publicProfileUrl.value);
  }
  notificationStore.addNotification(t('modals.userProfile.profileLinkCopied'), publicProfileUrl.value, 'success');
};

const handleSave = async () => {
  if (!isEditing.value) return;
  const userId = userStore.user?.id;
  if (!userId || isSaving.value) return;
  isSaving.value = true;
  try {
    if (pendingPhotoBase64.value) {
      await ProfileService.UpdateUserPhoto(pendingPhotoBase64.value);
      userStore.user.photo = pendingPhotoBase64.value;
    }
    await ProfileService.UpdateUserProfile(userId, {
      first_name: userStore.user.first_name || '',
      last_name: userStore.user.last_name || '',
      username: userStore.user.username || '',
      bio: bio.value,
      availability: availability.value,
      is_public: isPublic.value,
    });
    pendingPhotoBase64.value = '';
    isEditing.value = false;
    notificationStore.addNotification(t('modals.userProfile.profileUpdated'), '', 'success');
  } catch (error) {
    notificationStore.errorNotification(t('modals.userProfile.updateFailed'), error);
  } finally {
    isSaving.value = false;
  }
};

onMounted(async () => {
  const userId = userStore.user?.id;
  if (!userId) return;
  try {
    const profile = await ProfileService.GetUserProfile(userId);
    if (profile) {
      bio.value = profile.bio || '';
      availability.value = profile.availability || 'available';
      if (typeof profile.is_public === 'boolean') {
        isPublic.value = profile.is_public;
      }
    }
  } catch (error) {
    console.warn('Unable to load user profile:', error);
  }
});
</script>

<style scoped>
@import "@/assets/desktop.css";
@import "@/assets/modals.css";

.profile-modal-container {
  width: 572px;
  max-width: 92vw;
  box-sizing: border-box;
  color: var(--text);
  background-color: var(--surface-1);
}

.profile-modal-header {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 0.35rem;
  padding: 0.85rem 1.25rem 0.25rem;
}

.profile-modal-body {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  gap: 1.15rem;
  padding: 0.6rem 1.5rem 1.5rem;
  color: var(--text);
}

.profile-summary-top {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  gap: 0.9rem;
}

.modal-avatar-wrap {
  width: 56px;
  height: 56px;
  border-radius: 50%;
  overflow: hidden;
  border: 2px solid var(--surface-3);
  flex-shrink: 0;
}

.modal-avatar-wrap.is-editable {
  cursor: pointer;
  border-color: var(--accent);
}

.modal-avatar-img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}

.hidden-file-input {
  display: none;
}

.profile-identity {
  min-width: 0;
  flex: 1;
}

.profile-name {
  font-size: var(--font-size-emphasis);
  font-weight: 600;
  color: var(--text);
}

.profile-handle,
.profile-email {
  font-size: calc(var(--font-size-interface) - 1px);
  color: var(--text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.profile-details-section {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  flex-direction: column;
  gap: 0.65rem;
  padding-top: 0.5rem;
  border-top: 1px solid var(--border);
}

.profile-detail-row {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
}

.profile-detail-key {
  font-size: var(--font-size-compact);
  font-weight: 500;
  color: var(--text-muted);
  flex-shrink: 0;
}

.profile-detail-value {
  font-size: var(--font-size-interface);
  color: var(--text);
  min-width: 0;
  text-align: right;
}

.availability-pill {
  padding: 0.15rem 0.55rem;
  border-radius: var(--pill-radius);
  font-size: calc(var(--font-size-interface) - 2px);
  font-weight: 500;
  color: var(--text);
  background-color: var(--surface-2);
  border: 1px solid var(--border);
}

.availability-pill.status-available {
  border-color: var(--accent);
}

.bio-row {
  align-items: flex-start;
}

.bio-value {
  max-width: 70%;
  line-height: 1.45;
  white-space: pre-wrap;
  word-break: break-word;
}

.bio-input {
  flex: 1;
  min-width: 0;
  box-sizing: border-box;
  border-radius: var(--small-radius);
  border: 1px solid var(--border);
  background-color: var(--surface-2);
  color: var(--text);
  padding: 0.45rem 0.6rem;
  font-family: inherit;
  font-size: var(--font-size-compact);
  resize: vertical;
}

.profile-modal-actions {
  width: 100%;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.75rem;
  padding-top: 0.35rem;
}
</style>
