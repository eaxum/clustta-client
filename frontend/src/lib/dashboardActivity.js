import { isActivityPending } from './activity.js';

const NOTIFICATION_TITLE_PROJECT_PATTERN = /^.+?\s*\(([^()]+)\)$/;
const NOTIFICATION_BODY_ACTOR_PATTERN = /^(.+?)\s+((?:created|updated|deleted|added|removed|commented|mentioned|assigned|invited|archived|restored|published|uploaded|reverted|renamed|moved|changed|completed|started|joined|left)\b.*)$/i;

export function parseNotificationActionUrl(actionUrl) {
  if (!actionUrl || typeof actionUrl !== 'string') return null;
  const queryStart = actionUrl.indexOf('?');
  if (queryStart === -1) return null;
  const params = new URLSearchParams(actionUrl.slice(queryStart + 1));
  const projectId = params.get('project_id') || '';
  const assetId = params.get('asset_id') || '';
  if (!projectId && !assetId) return null;
  return {
    studio_id: params.get('studio_id') || '',
    project_id: projectId,
    asset_id: assetId,
    checkpoint_id: params.get('checkpoint_id') || '',
  };
}

export function parseNotificationFields(item, fallbackActor = 'Someone') {
  const title = typeof item?.title === 'string' ? item.title.trim() : '';
  const body = typeof item?.body === 'string' ? item.body.trim() : '';
  const projectMatch = title.match(NOTIFICATION_TITLE_PROJECT_PATTERN);
  const projectName = projectMatch ? projectMatch[1].trim() : '';
  const bodyMatch = body.match(NOTIFICATION_BODY_ACTOR_PATTERN);
  if (bodyMatch) {
    return {
      actorName: bodyMatch[1].trim(),
      summary: bodyMatch[2].trim(),
      projectName,
    };
  }
  return {
    actorName: title || fallbackActor,
    summary: body || title,
    projectName,
  };
}

const toTimestamp = (isoDate) => {
  const parsed = Date.parse(isoDate || '');
  return Number.isNaN(parsed) ? 0 : parsed;
};

export function groupActivityByUser({
  notifications = [],
  activityItems = [],
  studios = [],
  fallbackActor = 'Someone',
} = {}) {
  const studioNamesById = new Map();
  for (const studio of studios || []) {
    if (studio?.id && studio?.name) studioNamesById.set(studio.id, studio.name);
  }

  const actorIdsByName = new Map();
  for (const item of activityItems || []) {
    if (item?.actor_id && item?.actor_name) {
      actorIdsByName.set(item.actor_name.trim().toLowerCase(), item.actor_id);
    }
  }

  const entries = [];
  for (const item of activityItems || []) {
    const actorName = (item.actor_name || fallbackActor).trim();
    const actorId = item.actor_id || '';
    entries.push({
      key: `activity-${item.id}`,
      notification: false,
      unread: false,
      actorId,
      actorName,
      kind: item.type || '',
      summary: item.summary || '',
      projectName: item.project_name || '',
      studioName: item.studio_name || studioNamesById.get(item.studio_id) || '',
      createdAt: item.created_at || '',
      timestamp: toTimestamp(item.created_at),
      item,
    });
  }

  for (const item of notifications || []) {
    const parsedUrl = parseNotificationActionUrl(item.action_url);
    const { actorName, summary, projectName } = parseNotificationFields(item, fallbackActor);
    const actorId = actorIdsByName.get(actorName.toLowerCase()) || '';
    entries.push({
      key: `notification-${item.id}`,
      notification: true,
      unread: !item.read_at,
      actorId,
      actorName,
      kind: item.kind || '',
      summary,
      projectName,
      studioName: parsedUrl?.studio_id ? studioNamesById.get(parsedUrl.studio_id) || '' : '',
      createdAt: item.created_at || '',
      timestamp: toTimestamp(item.created_at),
      item,
    });
  }

  const groupsByKey = new Map();
  for (const entry of entries) {
    const groupKey = entry.actorId ? `id:${entry.actorId}` : `name:${entry.actorName.toLowerCase()}`;
    let group = groupsByKey.get(groupKey);
    if (!group) {
      group = {
        key: groupKey,
        actorId: entry.actorId,
        actorName: entry.actorName,
        items: [],
      };
      groupsByKey.set(groupKey, group);
    } else if (!group.actorId && entry.actorId) {
      group.actorId = entry.actorId;
    }
    group.items.push(entry);
  }

  const groups = Array.from(groupsByKey.values()).map((group) => {
    group.items.sort((a, b) => b.timestamp - a.timestamp);
    return {
      ...group,
      latestItem: group.items[0],
      latestNotification: group.items.find((entry) => entry.unread)
        || group.items.find((entry) => entry.notification)
        || null,
      hasUnread: group.items.some((entry) => entry.unread),
      latestTimestamp: group.items[0].timestamp,
    };
  });

  groups.sort((a, b) => b.latestTimestamp - a.latestTimestamp);
  return groups;
}

export function activityEntryIconName(entry) {
  const kind = String(entry?.kind || '').toLowerCase();
  const summary = String(entry?.summary || '').toLowerCase();
  const text = `${kind} ${summary}`;
  if (text.includes('checkpoint')) return 'checkpoint-stone';
  if (text.includes('invite') || text.includes('collaborator') || text.includes('member')) return 'person-plus';
  if (text.includes('comment') || text.includes('mention')) return 'comment';
  if (text.includes('update') || text.includes('edit') || text.includes('rename') || text.includes('move')) return 'edit';
  if (text.includes('create') || text.includes('add') || text.includes('upload')) return 'file-plus';
  return entry?.notification ? 'bell' : 'activity';
}

export function buildDashboardActivityRows(groups, operations) {
  const activity = groups.map(group => ({ key: `group:${group.key}`, group }));
  const operationRows = operations.map(op => ({ key: `operation:${op.operation_id}`, op }));
  return {
    activity,
    operations: operationRows,
    all: [
      ...operationRows.filter(row => isActivityPending(row.op)),
      ...activity,
      ...operationRows.filter(row => !isActivityPending(row.op)),
    ],
  };
}
