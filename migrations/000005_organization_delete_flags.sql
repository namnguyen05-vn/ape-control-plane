-- Keep soft-delete flags consistent with both existing and future timestamps.
ALTER TABLE providers
    ADD COLUMN is_delete BOOLEAN GENERATED ALWAYS AS (deleted_at IS NOT NULL) STORED;
ALTER TABLE tenants
    ADD COLUMN is_delete BOOLEAN GENERATED ALWAYS AS (deleted_at IS NOT NULL) STORED;
