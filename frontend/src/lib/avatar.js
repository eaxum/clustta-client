// DiceBear avatar generation utilities.
import { Avatar, Style } from '@dicebear/core';
import bigSmileDefinition from '@dicebear/styles/big-smile.json';
import skylineDefinition from '@dicebear/styles/skyline.json';

const bigSmileStyle = new Style(bigSmileDefinition);
const skylineStyle = new Style(skylineDefinition);

const avatarCache = new Map();
const studioAvatarCache = new Map();

// Generates a DiceBear big-smile avatar SVG data URI from a seed string.
export function generateAvatar(seed) {
  if (!seed) return null;

  if (avatarCache.has(seed)) {
    return avatarCache.get(seed);
  }

  const dataUri = new Avatar(bigSmileStyle, { seed }).toDataUri();

  avatarCache.set(seed, dataUri);
  return dataUri;
}

// Generates a DiceBear skyline avatar SVG data URI from a studio seed string.
export function generateStudioAvatar(seed) {
  if (!seed) return null;

  if (studioAvatarCache.has(seed)) {
    return studioAvatarCache.get(seed);
  }

  const dataUri = new Avatar(skylineStyle, { seed }).toDataUri();
  studioAvatarCache.set(seed, dataUri);
  return dataUri;
}

export function clearAvatarCache() {
  avatarCache.clear();
  studioAvatarCache.clear();
}
