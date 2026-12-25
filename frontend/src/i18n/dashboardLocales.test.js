import test from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { createI18n } from 'vue-i18n';

const localesDirectory = new URL('./locales/', import.meta.url);
const messages = Object.fromEntries(readdirSync(localesDirectory)
  .filter(filename => filename.endsWith('.json'))
  .map(filename => [filename.slice(0, -5), JSON.parse(readFileSync(new URL(filename, localesDirectory), 'utf8'))]));

const dashboardSections = ['dashboard', 'dashboardWidgets', 'activity', 'powerSearch', 'components.contributionGraph'];
const sharedKeys = [
  'components.projectList.recentProjects',
  'components.changeItem.goToItem',
  'components.searchBar.loading',
  'components.searchBar.clearSearch',
  'components.sidePane.createStudio',
  'components.sidePane.connectToStudio',
  'components.sidePane.projects',
  'components.titleBar.studioSettings',
  'auth.login.connectToStudio',
  'auth.login.connectToStudioDescription',
  'auth.login.connectButton',
  'auth.login.connectionFailed',
  'auth.login.changeServer',
  'auth.login.loginToCloud',
  'auth.login.signUpToStudio',
  'auth.login.haveStudioInvite',
  'auth.login.localLoginDisabled',
  'common.create',
  'common.revealInFinder',
  'common.revealInExplorer',
  'common.revealInFileManager',
  'common.cancel',
  'common.close',
  'common.refresh',
  'common.save',
  'common.all',
  'notifications.studioInactive',
  'stages.cards',
  'stages.list',
  'stages.newProject',
  'stages.importProject',
  'stages.uploadProject',
  'stages.hideArchivedProjects',
  'stages.showArchivedProjects',
  'stages.collapseUntrackedProjects',
  'stages.expandUntrackedProjects',
  'stages.noProjects',
  'stages.noProjectAccess',
  'stages.createNewProject',
  'stages.refreshProjectsAuth',
  'stages.refreshProjectsOffline',
  'stages.refreshProjectsError',
  'stages.projectsSelected',
  'menus.pinProjects',
  'menus.unpinProjects',
  'menus.archiveProjects',
  'menus.unarchiveProjects',
  'menus.removeProjects',
  'powerSearch.placeholderInStudio',
  'auth.studioSetup.loadingPlans',
  'auth.studioSetup.selectPlan',
  'auth.studioSetup.monthly',
  'auth.studioSetup.yearlySave',
  'auth.login.initAfterSignInFailed',
  'auth.signUp.studioIntentHint',
];

const lookup = (messages, key) => key.split('.').reduce((value, segment) => value?.[segment], messages);
const placeholders = (message) => [...new Set([...message.matchAll(/\{(\w+)\}/g)].map(match => match[1]))].sort();
const dashboardKeys = [
  ...dashboardSections.flatMap(section => Object.keys(lookup(messages.en, section)).map(key => `${section}.${key}`)),
  ...sharedKeys,
];

test('dashboard messages are translated and render in every shipped locale', () => {
  const i18n = createI18n({ legacy: false, locale: 'en', fallbackLocale: false, messages });

  for (const [locale, translations] of Object.entries(messages)) {
    i18n.global.locale.value = locale;

    for (const key of dashboardKeys) {
      const message = lookup(translations, key);
      const context = `${locale}: ${key}`;
      assert.ok(typeof message === 'string' && message.trim(), `Missing message in ${context}`);
      assert.doesNotMatch(message, /\?{2,}|\ufffd|\p{L}\?\p{L}/u, `Corrupted message in ${context}`);

      const expectedPlaceholders = placeholders(lookup(messages.en, key));
      assert.deepEqual(placeholders(message), expectedPlaceholders, `Interpolation mismatch in ${context}`);

      const params = Object.fromEntries(expectedPlaceholders.map(name => [name, name === 'name' ? 'Alex' : 2]));
      const rendered = i18n.global.t(key, params);
      assert.ok(rendered && rendered !== key, `Message failed to render in ${context}`);
      assert.doesNotMatch(rendered, /\{\w+\}/, `Unresolved interpolation in ${context}`);
    }
  }
});
