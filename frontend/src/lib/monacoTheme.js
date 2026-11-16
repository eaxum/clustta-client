const cssColorToHex = (value) => {
  const canvas = document.createElement('canvas');
  canvas.width = 1;
  canvas.height = 1;
  const context = canvas.getContext('2d');
  context.clearRect(0, 0, 1, 1);
  context.fillStyle = value;
  context.fillRect(0, 0, 1, 1);
  const channels = Array.from(context.getImageData(0, 0, 1, 1).data)
    .map((channel) => channel.toString(16).padStart(2, '0'));
  return `#${channels.join('')}`;
};

const themeColor = (name) => {
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return cssColorToHex(value);
};

export const clusttaMonacoScrollbar = {
  horizontalScrollbarSize: 10,
  horizontalSliderSize: 7,
  useShadows: false,
  verticalScrollbarSize: 10,
  verticalSliderSize: 7,
};

export const applyClusttaMonacoTheme = (monaco) => {
  const mode = document.documentElement.dataset.mode;
  monaco.editor.defineTheme('clustta', {
    base: mode === 'dark' ? 'vs-dark' : 'vs',
    inherit: true,
    rules: [],
    colors: {
      'editor.background': themeColor('--surface-1'),
      'editor.foreground': themeColor('--text'),
      'editorLineNumber.foreground': themeColor('--text-muted'),
      'editorLineNumber.activeForeground': themeColor('--text'),
      'editor.selectionBackground': themeColor('--selected'),
      'editor.inactiveSelectionBackground': themeColor('--selected-soft'),
      'editor.lineHighlightBackground': themeColor('--hover'),
      'editorCursor.foreground': themeColor('--accent'),
      'editorGutter.background': themeColor('--surface-1'),
      'minimap.background': themeColor('--surface-1'),
      'scrollbarSlider.background': themeColor('--surface-4'),
      'scrollbarSlider.hoverBackground': themeColor('--surface-5'),
    },
  });
  monaco.editor.setTheme('clustta');
};
