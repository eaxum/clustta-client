export const DEFAULT_NOTIFICATION_SOUND = 'confirmation-2';
export const DEFAULT_ALERT_SOUND = 'glass';
export const SILENT_NOTIFICATION_SOUND = 'none';

export const NOTIFICATION_SOUNDS = [
  { id: 'confirmation-1', labelKey: 'settings.soundConfirmation1', url: new URL('../assets/sounds/chime-1.wav', import.meta.url).href },
  { id: 'confirmation-2', labelKey: 'settings.soundConfirmation2', url: new URL('../assets/sounds/chime-2.wav', import.meta.url).href },
  { id: 'confirmation-3', labelKey: 'settings.soundConfirmation3', url: new URL('../assets/sounds/chime-3.wav', import.meta.url).href },
  { id: 'confirmation-4', labelKey: 'settings.soundConfirmation4', url: new URL('../assets/sounds/chime-4.wav', import.meta.url).href },
  { id: 'glass', labelKey: 'settings.soundGlass', url: new URL('../assets/sounds/glass.wav', import.meta.url).href },
  { id: 'question', labelKey: 'settings.soundQuestion', url: new URL('../assets/sounds/question.wav', import.meta.url).href },
  { id: 'bong', labelKey: 'settings.soundBong', url: new URL('../assets/sounds/bong.wav', import.meta.url).href },
  { id: SILENT_NOTIFICATION_SOUND, labelKey: 'common.none', url: null },
];

export function resolveNotificationSound(id, fallback = DEFAULT_NOTIFICATION_SOUND) {
  return NOTIFICATION_SOUNDS.find(sound => sound.id === id)
    || NOTIFICATION_SOUNDS.find(sound => sound.id === fallback);
}

let audioContext;
let activeSource;
let audioElement;
let playbackRequest = 0;

export async function prepareNotificationAudio() {
  try {
    audioContext ??= new AudioContext();
    if (audioContext.state !== 'running') await audioContext.resume();
  } catch (error) {
    console.warn('Unable to prepare notification audio:', error);
  }
}

export async function playNotificationSound(id) {
  const { url } = resolveNotificationSound(id);
  if (!url) return;
  const request = ++playbackRequest;
  try {
    activeSource?.stop();
    activeSource = null;
    audioElement?.pause();
    if (audioContext?.state !== 'running') {
      // Notifications may arrive before the first user gesture.
      audioElement ??= new Audio();
      audioElement.src = url;
      await audioElement.play();
      return;
    }

    const response = await fetch(url);
    if (!response.ok) throw new Error(`Sound fetch failed: ${response.status}`);
    const buffer = await audioContext.decodeAudioData(await response.arrayBuffer());
    if (request !== playbackRequest) return;
    const source = audioContext.createBufferSource();
    source.buffer = buffer;
    source.connect(audioContext.destination);
    source.start();
    activeSource = source;
    source.onended = () => {
      source.disconnect();
      if (activeSource === source) activeSource = null;
    };
  } catch (error) {
    console.warn('Unable to play notification sound:', error);
  }
}
