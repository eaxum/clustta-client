// Applies a generated palette and corner style to the document root and keeps
// system theme in sync with the OS color-scheme preference.

import { buildPalette, resolveMode, resolveTheme } from './palette';

let mql = null;
let systemChangeHandler = null;

function writeVars(palette, themeId, mode) {
  const root = document.documentElement;
  for (const key in palette) {
    root.style.setProperty(key, palette[key]);
  }
  root.dataset.themeId = themeId;
  root.dataset.mode = mode;
  // Legacy attribute kept for any third-party CSS still keying off it.
  if (mode === 'dark') root.setAttribute('data-theme', 'dark');
  else root.removeAttribute('data-theme');
}

/** Applies the theme palette and installs an OS scheme listener for "system". */
export function applyTheme(themeInput = 'system') {
  const themeId = typeof themeInput === 'string'
    ? themeInput
    : (themeInput?.theme || themeInput?.mode || 'system');
  const resolvedThemeId = resolveTheme(themeId);
  const resolvedMode = resolveMode(resolvedThemeId);

  writeVars(buildPalette(resolvedThemeId), resolvedThemeId, resolvedMode);

  if (typeof matchMedia !== 'function') return;
  if (mql && systemChangeHandler) {
    mql.removeEventListener('change', systemChangeHandler);
    systemChangeHandler = null;
  }
  if (themeId === 'system') {
    mql = matchMedia('(prefers-color-scheme: dark)');
    systemChangeHandler = () => {
      const nextThemeId = resolveTheme('system');
      const nextMode = resolveMode(nextThemeId);
      writeVars(buildPalette(nextThemeId), nextThemeId, nextMode);
    };
    mql.addEventListener('change', systemChangeHandler);
  }
}

/** Applies the global corner style ("rounded" or "square") to the document root. */
export function applyCornerStyle(cornerStyle) {
  document.documentElement.dataset.cornerStyle = cornerStyle === 'square' ? 'square' : 'rounded';
}
