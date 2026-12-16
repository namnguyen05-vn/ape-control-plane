CREATE TABLE providers (
  id            UUID         PRIMARY KEY,
  code          VARCHAR(64)  NOT NULL CHECK (code ~ '^[A-Z0-9]+$'),
  name          VARCHAR(255) NOT NULL,
  status        VARCHAR(16)  NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'locked')),
  is_internal   BOOLEAN      NOT NULL DEFAULT FALSE,
  owner_email   VARCHAR(255) NOT NULL,
  owner_user_id UUID,
  contact_name  VARCHAR(255) NOT NULL DEFAULT '',
  contact_email VARCHAR(255) NOT NULL DEFAULT '',
  contact_phone VARCHAR(50)  NOT NULL DEFAULT '',
  address       TEXT         NOT NULL DEFAULT '',
  description   TEXT         NOT NULL DEFAULT '',
  locked_at     TIMESTAMPTZ,
  locked_by     UUID,
  created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  deleted_at    TIMESTAMPTZ,
  deleted_by    UUID,
  CONSTRAINT uq_providers_code UNIQUE (code)
);

CREATE UNIQUE INDEX uq_providers_internal_single
  ON providers (is_internal) WHERE is_internal = TRUE AND deleted_at IS NULL;

CREATE INDEX idx_providers_status_created
  ON providers (status, created_at DESC) WHERE deleted_at IS NULL;

INSERT INTO providers (id, code, name, status, is_internal, owner_email, description)
VALUES (
  '00000000-0000-0000-0000-000000000001',
  'INTERNAL',
  'Operator Internal',
  'active',
  TRUE,
  'owner@system.local',
  'Built-in internal provider for system operator'
);
