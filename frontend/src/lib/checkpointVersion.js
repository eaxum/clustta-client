const VERSION_WIDTH = 4;

// Formats an asset checkpoint's immutable version number as "v0005".
// Returns '' when the number is missing (older data) or not positive.
export const formatCheckpointVersion = (versionNumber) => {
  const number = Number(versionNumber);
  if (!Number.isInteger(number) || number <= 0) return '';
  return `v${String(number).padStart(VERSION_WIDTH, '0')}`;
};

// Returns the free-text comment without the auto-generated version label, so
// the label is not shown twice next to the version badge.
export const checkpointCommentText = (comment, versionNumber) => {
  const text = comment || '';
  const label = formatCheckpointVersion(versionNumber);
  return label && text.trim() === label ? '' : text;
};

// Compact label for pickers: "v0005 · comment", or just one of the two parts.
export const checkpointVersionedLabel = (comment, versionNumber) => {
  const label = formatCheckpointVersion(versionNumber);
  const text = checkpointCommentText(comment, versionNumber);
  return [label, text].filter(Boolean).join(' · ');
};
