export const DASHBOARD_SPLITTER_HEIGHT = 10;

const PROJECT_ROWS = 1;
const PROJECT_TWO_COLUMN_WIDTH = 620;
const CARD_HEADER_HEIGHT = 38;
const CARD_CHROME_REM = 1.9;
const CARD_BORDER_HEIGHT = 2;
const MINIMUM_VISIBLE_ROWS = 2;

export function calculateDashboardLayout({ width, middleHeight, fontSize, rem, hasOperationErrors, operationsEmpty = false }) {
  const errorLine = hasOperationErrors ? fontSize * 1.5 : 0;
  const rowHeight = Math.ceil(fontSize * 2.7 + rem * 0.75 + 6 + errorLine);
  const cardMinimumHeight = Math.ceil(rowHeight * MINIMUM_VISIBLE_ROWS + CARD_HEADER_HEIGHT + rem * CARD_CHROME_REM + CARD_BORDER_HEIGHT);
  const operationsMinimumHeight = operationsEmpty ? cardMinimumHeight - rowHeight : cardMinimumHeight;
  return {
    rowHeight,
    cardMinimumHeight,
    combineActivityCards: middleHeight < cardMinimumHeight + operationsMinimumHeight + DASHBOARD_SPLITTER_HEIGHT,
    projectColumns: width && width < PROJECT_TWO_COLUMN_WIDTH ? 2 : 3,
    projectRows: PROJECT_ROWS,
  };
}
