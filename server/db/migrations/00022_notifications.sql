-- +goose Up
-- Notification/event centre: per-event recording and broadcast rules, the
-- recorded event stream, in-app notifications and their recipients, and the
-- channel catalogue used to deliver notifications (in-app + WebSocket first;
-- SMS/WeCom adapters are registered but not wired to real providers yet).
--
-- Forward-only migration. Compensating rollback:
--
--   DROP TABLE sys_notification_recipient;
--   DROP TABLE sys_notification;
--   DROP TABLE sys_event;
--   DROP TABLE sys_notification_channel;
--   DROP TABLE sys_event_rule;
--   DELETE FROM sys_config WHERE config_key = 'notify.audit_cursor';
--
-- The cursor row lives in sys_config; removing it makes the next server start
-- re-read the audit log from id 0. Delete recorded events first if a downgrade
-- must not leave notification/event rows behind.

CREATE TABLE sys_event_rule (
  tenant_id           BIGINT       NOT NULL,
  event_key           VARCHAR(96)  NOT NULL COMMENT 'entity_type.ACTION, e.g. biz_document.APPROVE',
  record_enabled      TINYINT(1)   NOT NULL DEFAULT 1 COMMENT 'write a sys_event row',
  broadcast_enabled   TINYINT(1)   NOT NULL DEFAULT 0 COMMENT 'create notifications for recipients',
  recipients          JSON         NULL COMMENT '{all:true} or {user_ids:["1","2"]}',
  channels            JSON         NULL COMMENT 'channel codes, e.g. ["inapp"]',
  title_template      VARCHAR(255) NULL,
  body_template       TEXT         NULL,
  severity            VARCHAR(16)  NOT NULL DEFAULT 'INFO',
  updated_at          DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (tenant_id, event_key),
  KEY idx_event_rule_broadcast (tenant_id, broadcast_enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_event (
  id               BIGINT       NOT NULL,
  tenant_id        BIGINT       NOT NULL,
  event_key        VARCHAR(96)  NOT NULL,
  entity_type      VARCHAR(64)  NOT NULL,
  entity_id        BIGINT       NULL,
  action           VARCHAR(32)  NOT NULL,
  actor_id         BIGINT       NULL,
  actor_name       VARCHAR(64)  NULL,
  summary          VARCHAR(512) NULL,
  payload          JSON         NULL,
  source_audit_id  BIGINT       NULL,
  created_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  processed_at     DATETIME(3)  NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_event_source_audit (tenant_id, source_audit_id),
  KEY idx_event_unprocessed (processed_at, id),
  KEY idx_event_tenant_created (tenant_id, created_at),
  KEY idx_event_key (tenant_id, event_key, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_notification (
  id          BIGINT       NOT NULL,
  tenant_id   BIGINT       NOT NULL,
  event_id    BIGINT       NULL,
  kind        VARCHAR(32)  NOT NULL DEFAULT 'EVENT',
  title       VARCHAR(255) NOT NULL,
  body        TEXT         NOT NULL,
  link        VARCHAR(255) NULL,
  severity    VARCHAR(16)  NOT NULL DEFAULT 'INFO',
  created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_notification_tenant (tenant_id, created_at),
  KEY idx_notification_event (event_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_notification_recipient (
  notification_id  BIGINT      NOT NULL,
  user_id          BIGINT      NOT NULL,
  delivered_at     DATETIME(3) NULL,
  read_at          DATETIME(3) NULL,
  channels         JSON        NULL COMMENT 'per-channel delivery status',
  PRIMARY KEY (notification_id, user_id),
  KEY idx_nr_user_unread (user_id, read_at, notification_id),
  CONSTRAINT fk_nr_notification FOREIGN KEY (notification_id)
    REFERENCES sys_notification(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_notification_channel (
  id          BIGINT       NOT NULL,
  tenant_id   BIGINT       NOT NULL,
  code        VARCHAR(48)  NOT NULL,
  type        VARCHAR(24)  NOT NULL COMMENT 'INAPP / SMS_ALIYUN / SMS_TENCENT / WECOM / WEBHOOK',
  name        VARCHAR(64)  NOT NULL,
  enabled     TINYINT(1)   NOT NULL DEFAULT 0,
  config      JSON         NULL,
  created_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_channel_code (tenant_id, code),
  KEY idx_channel_type (tenant_id, type)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- First-phase channel: in-app delivery (database inbox + WebSocket push).
INSERT INTO sys_notification_channel (id, tenant_id, code, type, name, enabled, config)
VALUES (1, 1, 'inapp', 'INAPP', '站内通知', 1, JSON_OBJECT())
ON DUPLICATE KEY UPDATE name = VALUES(name), type = VALUES(type);
