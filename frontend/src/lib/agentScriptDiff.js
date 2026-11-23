const MAX_DIFF_CELLS = 2000000;
const CONTEXT_LINES = 3;

const splitLines = (content) => {
  if (!content) return [];
  const lines = content.replace(/\r\n?/g, '\n').split('\n');
  if (lines.at(-1) === '') lines.pop();
  return lines;
};

export const buildScriptDiff = (original = '', modified = '') => {
  const before = splitLines(original);
  const after = splitLines(modified);
  let prefix = 0;
  while (prefix < before.length && prefix < after.length && before[prefix] === after[prefix]) prefix++;
  let suffix = 0;
  while (suffix < before.length - prefix && suffix < after.length - prefix
    && before[before.length - suffix - 1] === after[after.length - suffix - 1]) suffix++;
  const removed = before.slice(prefix, before.length - suffix);
  const added = after.slice(prefix, after.length - suffix);
  const rows = [];
  let oldLine = 0;
  let newLine = 0;
  const append = (kind, text) => rows.push({
    kind, text,
    oldLine: kind === 'added' ? '' : ++oldLine,
    newLine: kind === 'removed' ? '' : ++newLine,
  });
  before.slice(0, prefix).forEach(line => append('context', line));
  const coarse = (removed.length + 1) * (added.length + 1) > MAX_DIFF_CELLS;
  if (coarse) {
    // Bound memory for wholesale rewrites; still show every removed and added line.
    removed.forEach(line => append('removed', line));
    added.forEach(line => append('added', line));
  } else {
    const width = added.length + 1;
    const lengths = new Uint32Array((removed.length + 1) * width);
    for (let i = removed.length - 1; i >= 0; i--) {
      for (let j = added.length - 1; j >= 0; j--) {
        lengths[i * width + j] = removed[i] === added[j]
          ? lengths[(i + 1) * width + j + 1] + 1
          : Math.max(lengths[(i + 1) * width + j], lengths[i * width + j + 1]);
      }
    }
    let i = 0;
    let j = 0;
    while (i < removed.length || j < added.length) {
      if (i < removed.length && j < added.length && removed[i] === added[j]) {
        append('context', removed[i++]);
        j++;
      } else if (i < removed.length && (j === added.length
        || lengths[(i + 1) * width + j] >= lengths[i * width + j + 1])) {
        append('removed', removed[i++]);
      } else {
        append('added', added[j++]);
      }
    }
  }
  before.slice(before.length - suffix).forEach(line => append('context', line));
  return {
    added: rows.filter(row => row.kind === 'added').length,
    removed: rows.filter(row => row.kind === 'removed').length,
    rows: collapseContext(rows),
    formatOnly: original !== modified && rows.every(row => row.kind === 'context'),
    coarse,
  };
};

const collapseContext = (rows) => {
  const visible = new Set();
  rows.forEach((row, index) => {
    if (row.kind === 'context') return;
    for (let offset = -CONTEXT_LINES; offset <= CONTEXT_LINES; offset++) visible.add(index + offset);
  });
  const result = [];
  for (let index = 0; index < rows.length; index++) {
    if (visible.has(index)) result.push(rows[index]);
    else if (result.at(-1)?.kind !== 'gap') result.push({ kind: 'gap', count: 1 });
    else result.at(-1).count++;
  }
  return result;
};
