import {
  addQuery,
  paginationQuery,
  requestData,
  requestPage,
} from './client';
import type { PaginatedResult } from './types';

const API_PREFIX = '/api/v1';

export type NotificationSeverity =
  | 'INFO'
  | 'SUCCESS'
  | 'WARNING'
  | 'ERROR'
  | 'CRITICAL';

export interface NotificationDTO {
  id: string;
  event_id?: string | null;
  kind: string;
  title: string;
  body: string;
  link?: string | null;
  severity: NotificationSeverity | string;
  created_at: string;
  delivered_at?: string | null;
  read_at?: string | null;
  unread: boolean;
}

export interface WsTicket {
  ticket: string;
  expires_at: string;
  expires_in: number;
}

export interface UnreadCount {
  count: number;
}

export interface ReadAllResult {
  updated: number;
}

export interface NotificationRecipients {
  all?: boolean;
  user_ids?: string[];
}

export interface NotificationRuleDefaults {
  record_enabled: boolean;
  broadcast_enabled: boolean;
  recipients: NotificationRecipients;
  channels: string[];
  title_template: string;
  body_template: string;
  severity: NotificationSeverity | string;
}

export interface NotificationRule {
  event_key: string;
  entity_type: string;
  action: string;
  label: string;
  description?: string;
  record_enabled: boolean;
  broadcast_enabled: boolean;
  recipients: NotificationRecipients;
  channels: string[];
  title_template: string;
  body_template: string;
  severity: NotificationSeverity | string;
  defaults: NotificationRuleDefaults;
  updated_at?: string | null;
}

export interface NotificationRuleList {
  catalog_version: number;
  items: NotificationRule[];
}

export interface NotificationRuleUpdate {
  record_enabled: boolean;
  broadcast_enabled: boolean;
  recipients: NotificationRecipients;
  channels: string[];
  title_template?: string;
  body_template?: string;
  severity?: string;
}

export type NotificationChannelType =
  | 'INAPP'
  | 'SMS_ALIYUN'
  | 'SMS_TENCENT'
  | 'WECOM'
  | 'WEBHOOK'
  | string;

export interface NotificationChannel {
  code: string;
  type: NotificationChannelType;
  name: string;
  enabled: boolean;
  configured: boolean;
  config: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}

export interface NotificationChannelUpdate {
  name?: string;
  enabled: boolean;
  config?: Record<string, unknown>;
}

export interface NotificationEvent {
  id: string;
  event_key: string;
  entity_type: string;
  entity_id?: string | null;
  action: string;
  actor_id?: string | null;
  actor_name?: string;
  summary?: string;
  payload?: Record<string, unknown>;
  source_audit_id?: string | null;
  created_at: string;
  processed_at?: string | null;
}

export interface NotificationListParams {
  page?: number;
  pageSize?: number;
  unread?: boolean;
}

export interface NotificationEventListParams {
  page?: number;
  pageSize?: number;
  eventKey?: string;
  entityType?: string;
  action?: string;
  actorId?: string;
}

/** POST /api/v1/ws-ticket — short-lived ticket for the WebSocket URL. */
export async function issueWsTicket(): Promise<WsTicket> {
  return requestData<WsTicket>({
    method: 'POST',
    path: `${API_PREFIX}/ws-ticket`,
  });
}

export async function listNotifications(
  params: NotificationListParams = {},
): Promise<PaginatedResult<NotificationDTO>> {
  const query = paginationQuery(params.page, params.pageSize);
  if (params.unread) {
    query.unread = 'true';
  }
  return requestPage<NotificationDTO>(`${API_PREFIX}/notifications`, query);
}

export async function getUnreadNotificationCount(): Promise<number> {
  const result = await requestData<UnreadCount>({
    method: 'GET',
    path: `${API_PREFIX}/notifications/unread-count`,
  });
  const count = Number(result?.count);
  return Number.isFinite(count) && count > 0 ? Math.trunc(count) : 0;
}

export async function markNotificationRead(id: string): Promise<void> {
  await requestData<unknown>({
    method: 'POST',
    path: `${API_PREFIX}/notifications/${encodeURIComponent(id)}/read`,
  });
}

export async function markAllNotificationsRead(): Promise<number> {
  const result = await requestData<ReadAllResult>({
    method: 'POST',
    path: `${API_PREFIX}/notifications/read-all`,
  });
  const updated = Number(result?.updated);
  return Number.isFinite(updated) && updated > 0 ? Math.trunc(updated) : 0;
}

export async function listNotificationRules(): Promise<NotificationRuleList> {
  return requestData<NotificationRuleList>({
    method: 'GET',
    path: `${API_PREFIX}/notification-rules`,
  });
}

export async function updateNotificationRule(
  eventKey: string,
  input: NotificationRuleUpdate,
): Promise<NotificationRule> {
  return requestData<NotificationRule>({
    method: 'PUT',
    path: `${API_PREFIX}/notification-rules/${encodeURIComponent(eventKey)}`,
    body: input,
  });
}

export async function listNotificationChannels(): Promise<NotificationChannel[]> {
  const result = await requestPage<NotificationChannel>(
    `${API_PREFIX}/notification-channels`,
    paginationQuery(1, 200),
  );
  return result.items;
}

export async function updateNotificationChannel(
  code: string,
  input: NotificationChannelUpdate,
): Promise<NotificationChannel> {
  return requestData<NotificationChannel>({
    method: 'PUT',
    path: `${API_PREFIX}/notification-channels/${encodeURIComponent(code)}`,
    body: input,
  });
}

export async function listNotificationEvents(
  params: NotificationEventListParams = {},
): Promise<PaginatedResult<NotificationEvent>> {
  const query = paginationQuery(params.page, params.pageSize);
  addQuery(query, 'event_key', params.eventKey?.trim());
  addQuery(query, 'entity_type', params.entityType?.trim());
  addQuery(query, 'action', params.action?.trim());
  addQuery(query, 'actor_id', params.actorId?.trim());
  return requestPage<NotificationEvent>(
    `${API_PREFIX}/notification-events`,
    query,
  );
}
