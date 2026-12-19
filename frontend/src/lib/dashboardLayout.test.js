import test from 'node:test';
import assert from 'node:assert/strict';
import { calculateDashboardLayout, DASHBOARD_SPLITTER_HEIGHT } from './dashboardLayout.js';

const dimensions = { width: 1000, height: 560, middleHeight: 300, fontSize: 13, rem: 16, contributionsExpanded: false, hasOperationErrors: false };

test('activity combines until two complete cards and the splitter fit', () => {
  const compact = calculateDashboardLayout(dimensions);
  assert.equal(compact.combineActivityCards, true);
  const splitThreshold = compact.cardMinimumHeight * 2 + DASHBOARD_SPLITTER_HEIGHT;
  assert.equal(calculateDashboardLayout({ ...dimensions, middleHeight: splitThreshold - 1 }).combineActivityCards, true);
  assert.equal(calculateDashboardLayout({ ...dimensions, middleHeight: splitThreshold }).combineActivityCards, false);
  assert.ok(compact.cardMinimumHeight > compact.rowHeight * 2);
});

test('empty operations allows activity to remain split at a smaller height', () => {
  const layout = calculateDashboardLayout(dimensions);
  const compactThreshold = layout.cardMinimumHeight * 2 - layout.rowHeight + DASHBOARD_SPLITTER_HEIGHT;

  assert.equal(calculateDashboardLayout({ ...dimensions, middleHeight: compactThreshold }).combineActivityCards, true);
  assert.equal(calculateDashboardLayout({ ...dimensions, middleHeight: compactThreshold, operationsEmpty: true }).combineActivityCards, false);
  assert.equal(calculateDashboardLayout({ ...dimensions, middleHeight: compactThreshold - 1, operationsEmpty: true }).combineActivityCards, true);
});

test('recent projects are limited to one row', () => {
  assert.equal(calculateDashboardLayout(dimensions).projectRows, 1);
  assert.equal(calculateDashboardLayout({ ...dimensions, contributionsExpanded: true }).projectRows, 1);
  assert.equal(calculateDashboardLayout({ ...dimensions, height: 2000 }).projectRows, 1);
  assert.equal(calculateDashboardLayout({ ...dimensions, width: 500 }).projectColumns, 2);
  assert.equal(calculateDashboardLayout(dimensions).projectColumns, 3);
});
