import test from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { basename } from 'node:path';
import { fileURLToPath } from 'node:url';
import { createI18n } from 'vue-i18n';
import { NOTIFICATION_SOUNDS } from '../lib/notificationSounds.js';

const localesDirectory = new URL('./locales/', import.meta.url);
const messages = Object.fromEntries(readdirSync(localesDirectory)
  .filter(filename => filename.endsWith('.json'))
  .map(filename => [filename.slice(0, -5), JSON.parse(readFileSync(new URL(filename, localesDirectory), 'utf8'))]));

const keys = [
  'settings.appearance',
  'settings.appearanceVisualStyle',
  'settings.appearanceTypography',
  'settings.language',
  'settings.interfaceLanguage',
  'settings.codeEditor',
  'settings.behaviour',
  'settings.behaviorApplication',
  'settings.behaviorInterface',
  'settings.behaviorFileHandling',
  'settings.behaviorSoundsNotifications',
  'settings.dataManagement',
  'settings.focusTimerSound',
  'settings.focusTimerSoundDescription',
  'settings.alertSound',
  'settings.alertSoundDescription',
  ...NOTIFICATION_SOUNDS.map(sound => sound.labelKey),
];

test('Appearance and Behaviour groups are localized in every shipped locale', () => {
  const i18n = createI18n({ legacy: false, locale: 'en', fallbackLocale: false, messages });
  for (const locale of Object.keys(messages)) {
    i18n.global.locale.value = locale;
    for (const key of keys) {
      assert.ok(i18n.global.te(key), `${locale}: Missing ${key}`);
      const translated = i18n.global.t(key);
      assert.ok(translated.trim().length > 0, `${locale}: Empty ${key}`);
      assert.doesNotMatch(translated, /\?{2,}|\ufffd|\p{L}\?\p{L}/u, `${locale}: Corrupted ${key}`);
    }
  }
});

test('shipped WAV names match their English labels', () => {
  for (const sound of NOTIFICATION_SOUNDS) {
    if (!sound.url) continue;
    const label = messages.en.settings[sound.labelKey.split('.')[1]];
    const filename = `${label.toLowerCase().replace(/\s+/g, '-')}.wav`;
    assert.equal(basename(fileURLToPath(sound.url)), filename);
    const data = readFileSync(new URL(sound.url));
    assert.equal(data.toString('ascii', 0, 4), 'RIFF');
    assert.equal(data.toString('ascii', 8, 12), 'WAVE');
  }
});
