-- +goose Up
-- Backup policies, archive catalogue and run history for the in-app backup
-- and restore feature.
--
-- sys_backup_policy stores one row per tenant and backup kind (DB / FILES).
-- sys_backup_archive is the authoritative catalogue of generated archives; a
-- file on disk without a row is treated as a legacy archive. sys_backup_run
-- records every manual, scheduled and restore attempt so the UI can show the
-- latest state and clients can poll for completion.
--
-- Forward-only migration. Compensating rollback:
--
--   DROP TABLE sys_backup_run;
--   DROP TABLE sys_backup_archive;
--   DROP TABLE sys_backup_policy;
--
-- No data is deleted from the database itself by this migration.

CREATE TABLE sys_backup_policy (
  tenant_id      BIGINT      NOT NULL,
  kind           VARCHAR(8)  NOT NULL COMMENT 'DB / FILES',
  enabled        TINYINT(1)  NOT NULL DEFAULT 1,
  schedule       VARCHAR(8)  NOT NULL DEFAULT 'DAILY' COMMENT 'HOURLY / DAILY / WEEKLY',
  interval_hours INT         NOT NULL DEFAULT 24 COMMENT 'used by HOURLY',
  at_time        CHAR(5)     NOT NULL DEFAULT '02:00' COMMENT 'local server time HH:MM for DAILY / WEEKLY',
  weekday        TINYINT     NOT NULL DEFAULT 1 COMMENT '0=Sunday .. 6=Saturday for WEEKLY',
  retention_days INT         NOT NULL DEFAULT 30,
  updated_at     DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (tenant_id, kind)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_backup_archive (
  id               BIGINT       NOT NULL,
  tenant_id        BIGINT       NOT NULL,
  name             VARCHAR(255) NOT NULL,
  kind             VARCHAR(8)   NOT NULL COMMENT 'DB / FILES / BOTH',
  size_bytes       BIGINT       NOT NULL DEFAULT 0,
  file_count       INT          NOT NULL DEFAULT 0,
  database_bytes   BIGINT       NOT NULL DEFAULT 0,
  fingerprint      VARCHAR(64)  NULL,
  created_at       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  last_verified_at DATETIME(3)  NULL,
  status           VARCHAR(16)  NOT NULL DEFAULT 'COMPLETE',
  manifest         JSON         NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uk_backup_archive_name (name),
  KEY idx_backup_archive_kind (tenant_id, kind, created_at),
  KEY idx_backup_archive_fingerprint (tenant_id, kind, fingerprint)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE sys_backup_run (
  id             BIGINT        NOT NULL,
  tenant_id      BIGINT        NOT NULL,
  kind           VARCHAR(8)    NOT NULL COMMENT 'DB / FILES / BOTH',
  trigger_type   VARCHAR(16)   NOT NULL COMMENT 'MANUAL / SCHEDULE / RESTORE',
  status         VARCHAR(16)   NOT NULL COMMENT 'RUNNING / SUCCESS / FAILED / SKIPPED',
  started_at     DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  finished_at    DATETIME(3)   NULL,
  archive_name   VARCHAR(255)  NULL,
  message        VARCHAR(1000) NULL,
  error_message  VARCHAR(1000) NULL,
  skipped_reason VARCHAR(255)  NULL,
  PRIMARY KEY (id),
  KEY idx_backup_run_tenant (tenant_id, started_at),
  KEY idx_backup_run_kind (tenant_id, kind, started_at),
  KEY idx_backup_run_status (tenant_id, kind, status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
