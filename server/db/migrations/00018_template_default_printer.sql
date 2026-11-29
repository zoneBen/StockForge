-- +goose Up
-- Per-template default printer for the server-side print queue. Clients that
-- enqueue a job without a printer name inherit the printer configured on the
-- resolved template, falling back to the server default printer.
--
-- Forward-only migration. Compensating rollback:
--
--   ALTER TABLE doc_template DROP COLUMN default_printer;

ALTER TABLE doc_template
  ADD COLUMN default_printer VARCHAR(128) NULL AFTER orientation;
