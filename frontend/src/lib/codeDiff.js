const normalizedLines = (content) => content.replace(/\r\n/g, '\n').replace(/\r/g, '\n').split('\n');

const changedLines = (lines, start, end) => {
  if (end === 0) return [];
  return lines.slice(start - 1, end);
};

export const reverseLineChanges = (changes) => changes.map((change) => ({
  originalStartLineNumber: change.modifiedStartLineNumber,
  originalEndLineNumber: change.modifiedEndLineNumber,
  modifiedStartLineNumber: change.originalStartLineNumber,
  modifiedEndLineNumber: change.originalEndLineNumber,
}));

export const buildSelectedChangeContent = ({
  changes,
  modifiedContent,
  originalContent,
  selectedIndexes,
  lineEnding,
}) => {
  if (!selectedIndexes.size) return originalContent;
  if (selectedIndexes.size === changes.length) return modifiedContent;

  const originalLines = normalizedLines(originalContent);
  const modifiedLines = normalizedLines(modifiedContent);
  const stagedLines = [];
  let originalCursor = 1;

  changes.forEach((change, index) => {
    const insertion = change.originalEndLineNumber === 0;
    const unchangedEnd = insertion
      ? change.originalStartLineNumber
      : change.originalStartLineNumber - 1;
    stagedLines.push(...originalLines.slice(originalCursor - 1, unchangedEnd));

    if (selectedIndexes.has(index)) {
      stagedLines.push(...changedLines(
        modifiedLines,
        change.modifiedStartLineNumber,
        change.modifiedEndLineNumber,
      ));
    } else if (!insertion) {
      stagedLines.push(...changedLines(
        originalLines,
        change.originalStartLineNumber,
        change.originalEndLineNumber,
      ));
    }
    originalCursor = insertion
      ? change.originalStartLineNumber + 1
      : change.originalEndLineNumber + 1;
  });

  stagedLines.push(...originalLines.slice(originalCursor - 1));
  return stagedLines.join(lineEnding === 'CRLF' ? '\r\n' : '\n');
};
