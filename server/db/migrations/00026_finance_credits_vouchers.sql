-- +goose Up
-- Finance settlement enhancements:
--   1. return credits applied when a receipt/payment is created
--   2. bank serial number and voucher attachments for receipts/payments
--
-- Forward-only migration. Compensating rollback:
--
--   DROP TABLE fin_payment_attachment;
--   DROP TABLE fin_payment_credit;
--   ALTER TABLE fin_payment DROP COLUMN serial_no;

ALTER TABLE fin_payment
  ADD COLUMN serial_no VARCHAR(64) NULL AFTER remark;

CREATE TABLE fin_payment_credit (
  id             BIGINT        NOT NULL,
  tenant_id      BIGINT        NOT NULL,
  payment_id     BIGINT        NOT NULL,
  return_bill_id BIGINT        NOT NULL COMMENT 'negative AR/AP bill (return)',
  target_bill_id BIGINT        NOT NULL COMMENT 'positive bill closed by the credit',
  amount         DECIMAL(18,4) NOT NULL,
  PRIMARY KEY (id),
  KEY idx_payment_credit_payment (tenant_id, payment_id),
  KEY idx_payment_credit_return (tenant_id, return_bill_id),
  KEY idx_payment_credit_target (tenant_id, target_bill_id),
  CONSTRAINT fk_payment_credit_payment FOREIGN KEY (payment_id)
    REFERENCES fin_payment(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE fin_payment_attachment (
  id          BIGINT      NOT NULL,
  tenant_id   BIGINT      NOT NULL,
  payment_id  BIGINT      NOT NULL,
  file_id     BIGINT      NOT NULL,
  sort_order  INT         NOT NULL DEFAULT 0,
  created_at  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY idx_payment_attachment (tenant_id, payment_id, sort_order),
  CONSTRAINT fk_payment_attachment_payment FOREIGN KEY (payment_id)
    REFERENCES fin_payment(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
