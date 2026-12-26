// Palette generator for Clustta theming.
// Builds a flat map of CSS custom properties from a curated theme preset.

const ramps = {
  light: {
    surface: [1.000, 0.985, 0.970, 0.950, 0.920, 0.880],
    text: 0.18,
    textMuted: 0.42,
    border: 0.90,
    hoverAlpha: 'oklch(0 0 0 / 0.05)',
    accentL: 0.45,
    accentFgL: 0.99,
    selectedAlpha: 0.70,
    selectedSoftAlpha: 0.22,
    iconInvert: 0,
    iconAlert: '#d99a22',
  },
  dark: {
    surface: [0.165, 0.200, 0.240, 0.285, 0.335, 0.400],
    text: 0.94,
    textMuted: 0.65,
    border: 0.28,
    hoverAlpha: 'oklch(1 0 0 / 0.05)',
    accentL: 0.72,
    accentFgL: 0.12,
    selectedAlpha: 0.70,
    selectedSoftAlpha: 0.22,
    iconInvert: 1,
    iconAlert: '#eee35c',
  },
};

const fixed = {
  '--danger': 'oklch(0.58 0.22 25)',
  '--warning': 'oklch(0.75 0.16 75)',
  '--alert': 'oklch(0.70 0.15 60)',
  '--success': 'oklch(0.62 0.16 145)',
  '--online': 'oklch(0.72 0.20 145)',
  '--info': 'oklch(0.65 0.15 235)',
};

export const THEMES = {
  system: { mode: 'system' },
  light: {
    mode: 'light',
    hue: 264,
    chroma: 0.000,
    accentHue: 255,
    accentChroma: 0.16,
    accentL: 0.42,
    accentFgL: 0.99,
  },
  dark: {
    mode: 'dark',
    hue: 264,
    chroma: 0.000,
    accentHue: 255,
    accentChroma: 0.16,
    accentL: 0.50,
    accentFgL: 0.99,
  },
  midnight: {
    mode: 'dark',
    hue: 245,
    chroma: 0.022,
    accentHue: 230,
    accentChroma: 0.20,
    accentL: 0.70,
    accentFgL: 0.12,
  },
  blush: {
    mode: 'light',
    hue: 350,
    chroma: 0.036,
    surface: [0.955, 0.935, 0.910, 0.880, 0.845, 0.805],
    text: 0.20,
    textMuted: 0.44,
    border: 0.82,
    borderStrong: 0.58,
    accentHue: 344,
    accentChroma: 0.21,
    accentL: 0.52,
    accentFgL: 0.99,
  },
  paper: {
    mode: 'light',
    hue: 82,
    chroma: 0.018,
    surface: [0.975, 0.960, 0.942, 0.918, 0.888, 0.850],
    text: 0.17,
    textMuted: 0.40,
    border: 0.78,
    borderStrong: 0.36,
    accentHue: 40,
    accentChroma: 0.18,
    accentL: 0.58,
    accentFgL: 0.99,
    semantic: {
      '--warning': 'oklch(0.64 0.17 75)',
      '--alert': 'oklch(0.60 0.16 58)',
      '--success': 'oklch(0.54 0.16 145)',
    },
  },
  forest: {
    mode: 'dark',
    hue: 162,
    chroma: 0.028,
    surface: [0.145, 0.180, 0.220, 0.265, 0.315, 0.375],
    text: 0.94,
    textMuted: 0.70,
    border: 0.30,
    borderStrong: 0.42,
    accentHue: 132,
    accentChroma: 0.17,
    accentL: 0.83,
    accentFgL: 0.16,
    semantic: {
      '--success': 'oklch(0.72 0.18 145)',
      '--warning': 'oklch(0.80 0.17 82)',
      '--alert': 'oklch(0.74 0.16 62)',
    },
  },
  amethyst: {
    mode: 'dark',
    hue: 295,
    chroma: 0.032,
    surface: [0.150, 0.185, 0.225, 0.270, 0.320, 0.380],
    text: 0.94,
    textMuted: 0.68,
    border: 0.31,
    borderStrong: 0.44,
    accentHue: 292,
    accentChroma: 0.20,
    accentL: 0.72,
    accentFgL: 0.14,
    semantic: {
      '--warning': 'oklch(0.80 0.17 82)',
      '--alert': 'oklch(0.74 0.16 62)',
      '--success': 'oklch(0.72 0.18 145)',
    },
  },
  crimson: {
    mode: 'dark',
    hue: 22,
    chroma: 0.028,
    surface: [0.150, 0.185, 0.225, 0.270, 0.320, 0.380],
    text: 0.94,
    textMuted: 0.68,
    border: 0.31,
    borderStrong: 0.44,
    accentHue: 24,
    accentChroma: 0.21,
    accentL: 0.66,
    accentFgL: 0.99,
    semantic: {
      '--danger': 'oklch(0.66 0.24 22)',
      '--warning': 'oklch(0.80 0.17 82)',
      '--alert': 'oklch(0.74 0.16 62)',
      '--success': 'oklch(0.72 0.18 145)',
    },
  },
  sky: {
    mode: 'light',
    hue: 225,
    chroma: 0.028,
    surface: [0.962, 0.942, 0.918, 0.890, 0.858, 0.820],
    text: 0.19,
    textMuted: 0.43,
    border: 0.83,
    borderStrong: 0.56,
    accentHue: 230,
    accentChroma: 0.19,
    accentL: 0.52,
    accentFgL: 0.99,
    semantic: {
      '--warning': 'oklch(0.64 0.17 75)',
      '--alert': 'oklch(0.60 0.16 58)',
      '--success': 'oklch(0.54 0.16 145)',
    },
  },
  'classic-light': {
    mode: 'light',
    hue: 0,
    chroma: 0.000,
    surface: [1.000, 0.975, 0.945, 0.910, 0.865, 0.815],
    text: 0.08,
    textMuted: 0.32,
    border: 0.22,
    borderStrong: 0.08,
    accentHue: 0,
    accentChroma: 0.000,
    accentL: 0.70,
    accentFgL: 0.08,
    selectedAlpha: 0.50,
    selectedSoftAlpha: 0.22,
    semantic: {
      '--warning': 'oklch(0.60 0.17 75)',
      '--alert': 'oklch(0.56 0.17 55)',
      '--success': 'oklch(0.48 0.17 145)',
    },
  },
  'classic-dark': {
    mode: 'dark',
    hue: 0,
    chroma: 0.000,
    surface: [0.060, 0.100, 0.145, 0.195, 0.250, 0.315],
    text: 0.98,
    textMuted: 0.74,
    border: 0.42,
    borderStrong: 0.78,
    accentHue: 0,
    accentChroma: 0.000,
    accentL: 0.46,
    accentFgL: 0.98,
    selectedAlpha: 0.65,
    selectedSoftAlpha: 0.25,
    semantic: {
      '--warning': 'oklch(0.82 0.17 82)',
      '--alert': 'oklch(0.76 0.16 60)',
      '--success': 'oklch(0.72 0.18 145)',
    },
  },
};

export const THEME_IDS = Object.keys(THEMES);
export const CORNER_STYLES = ['rounded', 'square'];

const LEGACY_BASE_THEMES = new Set(['system', 'light', 'dark']);

/** Resolves a theme ID (handling "system") to a concrete preset ID. */
export function resolveTheme(themeId) {
  if (themeId === 'system') {
    return typeof matchMedia === 'function'
      && matchMedia('(prefers-color-scheme: dark)').matches
      ? 'dark' : 'light';
  }
  return Object.prototype.hasOwnProperty.call(THEMES, themeId) ? themeId : 'dark';
}

/** Resolves a theme ID to its base light or dark mode. */
export function resolveMode(themeId) {
  const resolved = resolveTheme(themeId);
  return THEMES[resolved]?.mode === 'light' ? 'light' : 'dark';
}

/** Maps legacy (mode, tint) settings to the closest unified theme ID. */
export function migrateLegacyTheme(storedTheme, storedTint) {
  if (storedTheme && THEME_IDS.includes(storedTheme) && !LEGACY_BASE_THEMES.has(storedTheme)) {
    return storedTheme;
  }
  if (storedTint === 'blue' && storedTheme === 'dark') return 'midnight';
  if (storedTint === 'pink' && storedTheme === 'light') return 'blush';
  if (storedTheme && THEME_IDS.includes(storedTheme)) return storedTheme;
  return 'dark';
}

/** Builds the full map of CSS variables for a theme ID or options object. */
export function buildPalette(themeIdOrOptions = 'light') {
  const rawId = typeof themeIdOrOptions === 'string'
    ? themeIdOrOptions
    : (themeIdOrOptions?.theme || themeIdOrOptions?.mode || 'light');
  const resolvedId = resolveTheme(rawId);
  const theme = THEMES[resolvedId] || THEMES.dark;
  const mode = theme.mode === 'light' ? 'light' : 'dark';
  const ramp = ramps[mode];

  const surface = theme.surface || ramp.surface;
  const h = theme.hue;
  const c = theme.chroma;
  const s = (l) => `oklch(${l} ${c} ${h})`;

  const textL = theme.text ?? ramp.text;
  const textMutedL = theme.textMuted ?? ramp.textMuted;
  const borderL = theme.border ?? ramp.border;
  const borderStrongL = theme.borderStrong ?? (mode === 'dark' ? 0.35 : 0.70);

  const accentL = theme.accentL ?? ramp.accentL;
  const accentFgL = theme.accentFgL ?? ramp.accentFgL;
  const hoverDelta = mode === 'dark'
    ? (accentL > 0.90 ? -0.08 : 0.05)
    : (accentL < 0.15 ? 0.08 : -0.05);
  const accentColor = `oklch(${accentL} ${theme.accentChroma} ${theme.accentHue})`;

  const selectedAlpha = theme.selectedAlpha ?? ramp.selectedAlpha;
  const selectedSoftAlpha = theme.selectedSoftAlpha ?? ramp.selectedSoftAlpha;

  const palette = {
    '--bg': s(surface[0]),
    '--surface-1': s(surface[1]),
    '--surface-2': s(surface[2]),
    '--surface-2-5': s((surface[2] + surface[3]) / 2),
    '--surface-3': s(surface[3]),
    '--surface-4': s(surface[4]),
    '--surface-5': s(surface[5]),

    '--text': `oklch(${textL} ${c * 0.3} ${h})`,
    '--text-muted': `oklch(${textMutedL} ${c * 0.5} ${h})`,
    '--text-inverse': `oklch(${1 - textL} ${c * 0.3} ${h})`,

    '--surface-inverse': `oklch(${textL} ${c * 0.3} ${h})`,
    '--surface-inverse-muted': `oklch(${textMutedL} ${c * 0.5} ${h})`,

    '--skeleton': `color-mix(in oklch, oklch(${textL} ${c * 0.3} ${h}) 10%, transparent)`,

    '--border': `oklch(${borderL} ${c} ${h})`,
    '--border-strong': `oklch(${borderStrongL} ${c} ${h})`,

    '--accent': accentColor,
    '--accent-hover': `oklch(${accentL + hoverDelta} ${theme.accentChroma} ${theme.accentHue})`,
    '--accent-fg': `oklch(${accentFgL} 0 0)`,

    '--selected': `color-mix(in oklch, ${accentColor} ${selectedAlpha * 100}%, transparent)`,
    '--selected-soft': `color-mix(in oklch, ${accentColor} ${selectedSoftAlpha * 100}%, transparent)`,

    '--hover': ramp.hoverAlpha,
    '--icon-invert': String(ramp.iconInvert),
    '--icon-alert': ramp.iconAlert,
  };

  return { ...fixed, ...palette, ...(theme.semantic || {}) };
}
