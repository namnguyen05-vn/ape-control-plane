-- Keep soft-delete flags consistent with both existing and future timestamps.
ALTER TABLE providers
    ADD COLUMN is_delete BOOLEAN GENERATED ALWAYS AS (deleted_at IS NOT NULL) STORED;
ALTER TABLE tenants
    ADD COLUMN is_delete BOOLEAN GENERATED ALWAYS AS (deleted_at IS NOT NULL) STORED;

-- Providers locked before this migration did not propagate their status.
UPDATE tenants AS t
SET status = 'locked', locked_at = p.locked_at, locked_by = p.locked_by, updated_at = NOW()
FROM providers AS p
WHERE t.provider_id = p.id AND p.status = 'locked' AND NOT p.is_delete
  AND NOT t.is_delete AND t.status <> 'locked';
