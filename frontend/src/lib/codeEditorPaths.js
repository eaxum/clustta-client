export const normalizeCodePath = (path) => path?.replace(/\\/g, '/').toLowerCase() || '';

export const codePathsMatch = (left, right) => (
  normalizeCodePath(left) === normalizeCodePath(right)
);
