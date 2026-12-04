-- +goose Up
-- Per-job Windows printer form. The server queue resolves the template's
-- default paper name, and the client may override it when enqueuing. The
-- dispatcher verifies the form still exists before sending the job, so a
-- deleted or renamed form produces a clear failure instead of a rotated or
-- mis-scaled print.
--
-- Forward-only migration. Compensating rollback:
--
--   ALTER TABLE doc_print_job DROP COLUMN paper_name;

ALTER TABLE doc_print_job
  ADD COLUMN paper_name VARCHAR(128) NULL AFTER printer_name;
