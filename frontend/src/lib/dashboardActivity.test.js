import test from 'node:test';
import assert from 'node:assert/strict';
import {
  activityEntryIconName,
  activitySummaryParts,
  buildDashboardActivityRows,
  groupActivityByUser,
  parseNotificationActionUrl,
  parseNotificationFields,
} from './dashboardActivity.js';

test('parseNotificationFields extracts actor, summary, and project name', () => {
  const parsed = parseNotificationFields({
    title: 'Erometse (CMA)',
    body: 'Isaac Obanubi created checkpoint v0 for Erometse',
  });
  assert.deepEqual(parsed, {
    actorName: 'Isaac Obanubi',
    summary: 'created checkpoint v0 for Erometse',
    projectName: 'CMA',
  });
});

test('parseNotificationFields falls back cleanly for unrecognized shapes', () => {
  const parsed = parseNotificationFields({ title: 'System notice', body: 'All services ready' });
  assert.deepEqual(parsed, {
    actorName: 'System notice',
    summary: 'All services ready',
    projectName: '',
  });
});

test('parseNotificationActionUrl extracts query identifiers', () => {
  const parsed = parseNotificationActionUrl('clustta://open?studio_id=st-1&project_id=pr-1&asset_id=as-1');
  assert.deepEqual(parsed, {
    studio_id: 'st-1',
    project_id: 'pr-1',
    asset_id: 'as-1',
    checkpoint_id: '',
  });
  assert.equal(parseNotificationActionUrl(''), null);
});

test('groupActivityByUser groups activity and notifications by user and sorts newest first', () => {
  const groups = groupActivityByUser({
    studios: [{ id: 'st-1', name: 'Eaxum Creative' }],
    activityItems: [
      {
        id: 'a-1',
        type: 'asset.updated',
        studio_id: 'st-1',
        studio_name: 'Eaxum Creative',
        project_name: 'GRWM',
        actor_id: 'u-folu',
        actor_name: 'Folu Taiwo',
        summary: 'updated Animation',
        created_at: '2026-12-18T17:00:00Z',
      },
      {
        id: 'a-2',
        type: 'asset.updated',
        studio_id: 'st-1',
        studio_name: 'Eaxum Creative',
        project_name: 'GRWM',
        actor_id: 'u-folu',
        actor_name: 'Folu Taiwo',
        summary: 'updated Rig',
        created_at: '2026-12-18T18:00:00Z',
      },
    ],
    notifications: [
      {
        id: 'n-1',
        kind: 'checkpoint.created',
        title: 'Erometse (CMA)',
        body: 'Isaac Obanubi created checkpoint v0 for Erometse',
        action_url: 'clustta://open?studio_id=st-1&project_id=p-1&asset_id=as-1',
        read_at: '2026-12-18T16:30:00Z',
        created_at: '2026-12-18T16:00:00Z',
      },
      {
        id: 'n-2',
        kind: 'asset.updated',
        title: 'Erometse (CMA)',
        body: 'Isaac Obanubi updated Erometse',
        action_url: 'clustta://open?studio_id=st-1&project_id=p-1&asset_id=as-1',
        read_at: '',
        created_at: '2026-12-18T15:00:00Z',
      },
    ],
  });

  assert.equal(groups.length, 2);
  assert.equal(groups[0].actorName, 'Folu Taiwo');
  assert.equal(groups[0].items[0].summary, 'updated Rig');
  assert.equal(groups[0].latestNotification, null);

  assert.equal(groups[1].actorName, 'Isaac Obanubi');
  assert.equal(groups[1].items[0].summary, 'created checkpoint v0 for Erometse');
  assert.equal(groups[1].items[0].studioName, 'Eaxum Creative');
  assert.equal(groups[1].items[0].projectName, 'CMA');
  // Prefers unread notification over newer read notification
  assert.equal(groups[1].latestNotification.item.id, 'n-2');
  assert.equal(groups[1].hasUnread, true);
});

test('groupActivityByUser merges notifications and activity for the same actor', () => {
  const groups = groupActivityByUser({
    activityItems: [
      {
        id: 'a-1',
        actor_id: 'u-isaac',
        actor_name: 'Isaac Obanubi',
        summary: 'updated Erometse',
        created_at: '2026-12-18T18:00:00Z',
      },
    ],
    notifications: [
      {
        id: 'n-1',
        kind: 'checkpoint.created',
        title: 'Erometse (CMA)',
        body: 'Isaac Obanubi created checkpoint v0 for Erometse',
        read_at: '',
        created_at: '2026-12-18T17:00:00Z',
      },
    ],
  });

  assert.equal(groups.length, 1);
  assert.equal(groups[0].actorId, 'u-isaac');
  assert.equal(groups[0].items.length, 2);
  assert.equal(groups[0].latestNotification.item.id, 'n-1');
});

test('activityEntryIconName maps kinds and summaries to app icon names', () => {
  assert.equal(activityEntryIconName({ kind: 'checkpoint.created', summary: '' }), 'checkpoint-stone');
  assert.equal(activityEntryIconName({ kind: '', summary: 'invited Sam' }), 'person-plus');
  assert.equal(activityEntryIconName({ kind: 'comment.added', summary: '' }), 'comment');
  assert.equal(activityEntryIconName({ kind: '', summary: 'updated Animation' }), 'edit');
  assert.equal(activityEntryIconName({ kind: '', summary: 'uploaded file' }), 'file-plus');
  assert.equal(activityEntryIconName({ kind: '', summary: 'did something', notification: true }), 'bell');
  assert.equal(activityEntryIconName({ kind: '', summary: 'did something', notification: false }), 'activity');
});

test('specific asset summaries retain the actor and use action-specific icons', () => {
  const cases = [
    ['changed the status of Animation to [WIP]', 'status-wip'],
    ['changed status of Animation from In Progress to Approved', 'status-todo'],
    ['assigned Animation to Sarah Johnson', 'person-plus'],
    ['changed assignee of Animation from Sarah Johnson to Folu Taiwo', 'two-persons'],
    ['removed Sarah Johnson as assignee of Animation', 'person-minus'],
    ['changed asset type of Animation from Generic to Shot', 'four-squares'],
    ['renamed Animation to Final Animation', 'edit'],
    ['moved Animation from Characters to Shots', 'folder-arrow-in'],
    ['created Animation in Shots', 'file-plus'],
    ['moved Animation to trash', 'trash'],
    ['restored Animation', 'undo'],
    ['changed Animation from resource to task', 'switch'],
    ['reassigned Animation from Sarah Johnson to Folu Taiwo', 'two-persons'],
    ['unassigned Animation', 'person-minus'],
  ];

  for (const [summary, icon] of cases) {
    const fields = parseNotificationFields({ title: 'Animation (Film)', body: `Folu Taiwo ${summary}` });
    assert.deepEqual(fields, { actorName: 'Folu Taiwo', summary, projectName: 'Film' });
    assert.equal(activityEntryIconName({ kind: 'asset.updated', summary }), icon);
  }
});

test('status summaries render a short-name pill and assignments are personal', () => {
  assert.deepEqual(activitySummaryParts('changed the status of Animation to [WIP]'), [
    { text: 'changed the status of Animation to ' },
    { status: 'WIP', color: '#7696ee' },
    { text: '' },
  ]);
  assert.deepEqual(activitySummaryParts('assigned Modelling to you'), [{ text: 'assigned Modelling to you' }]);
  assert.deepEqual(activitySummaryParts('assigned Modelling to Sarah'), [{ text: 'assigned Modelling to Sarah' }]);
});

test('an activity with a loaded corresponding notification is displayed once', () => {
  const activityItems = [{ id: 'activity-1', notification_id: 'notice-1', actor_id: 'actor', actor_name: 'James', summary: 'assigned Modelling to you' }];
  const notifications = [{ id: 'notice-1', title: 'Modelling (Film)', body: 'James assigned Modelling to you', kind: 'asset.updated' }];
  const groups = groupActivityByUser({ activityItems, notifications });
  assert.equal(groups.length, 1);
  assert.equal(groups[0].actorId, 'actor');
  assert.equal(groups[0].items.length, 1);
  assert.equal(groups[0].items[0].notification, true);
  assert.equal(groupActivityByUser({ activityItems })[0].items.length, 1);
});

test('dashboard All rows keep pending operations first and preserve the individual filters', () => {
  const groups = [{ key: 'shared-id' }, { key: 'another-user' }];
  const operations = [
    { operation_id: 'shared-id', status: 'running' },
    { operation_id: 'queued', status: 'queued' },
    { operation_id: 'completed', status: 'completed' },
    { operation_id: 'failed', status: 'failed' },
  ];
  const rows = buildDashboardActivityRows(groups, operations);

  assert.deepEqual(rows.activity.map(row => row.group), groups);
  assert.deepEqual(rows.operations.map(row => row.op), operations);
  assert.deepEqual(rows.all.map(row => row.key), [
    'operation:shared-id',
    'operation:queued',
    'group:shared-id',
    'group:another-user',
    'operation:completed',
    'operation:failed',
  ]);
  assert.deepEqual(buildDashboardActivityRows([], operations).all, rows.operations);
  assert.deepEqual(buildDashboardActivityRows(groups, []).all, rows.activity);
  assert.deepEqual(buildDashboardActivityRows([], []).all, []);
});
