-- +goose Up
-- Client registry for software licensing. Every desktop/mobile installation
-- registers its stable client id on first contact. Pending clients are
-- rejected until an administrator approves them; blocked rows are retained so
-- a revoked installation cannot re-register under the same id.
--
-- Forward-only migration. Compensating rollback:
--
--   DROP TABLE sys_client;

CREATE TABLE sys_client (
  id            BIGINT       NOT NULL,
  tenant_id     BIGINT       NOT NULL,
  client_id     VARCHAR(128) NOT NULL COMMENT 'stable installation id from the client',
  client_type   VARCHAR(16)  NOT NULL DEFAULT 'desktop' COMMENT 'desktop / mobile',
  name          VARCHAR(128) NOT NULL DEFAULT '',
  status        VARCHAR(16)  NOT NULL DEFAULT 'PENDING' COMMENT 'PENDING / APPROVED / BLOCKED',
  app_version   VARCHAR(32)  NOT NULL DEFAULT '',
  os            VARCHAR(64)  NOT NULL DEFAULT '',
  first_ip      VARCHAR(64)  NOT NULL DEFAULT '',
  last_ip       VARCHAR(64)  NOT NULL DEFAULT '',
  first_seen_at DATETIME(3)  NOT NULL,
  last_seen_at  DATETIME(3)  NOT NULL,
  approved_at   DATETIME(3)  NULL,
  approved_by   BIGINT       NULL,
  blocked_at    DATETIME(3)  NULL,
  blocked_by    BIGINT       NULL,
  created_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY uk_client_identity (tenant_id, client_id),
  KEY idx_client_status (tenant_id, client_type, status),
  KEY idx_client_seen (tenant_id, last_seen_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
