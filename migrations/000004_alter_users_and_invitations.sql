ALTER TABLE users
  ADD COLUMN IF NOT EXISTS email         VARCHAR(255),
  ADD COLUMN IF NOT EXISTS full_name     VARCHAR(255) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS password_hash TEXT         NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS scope_type    VARCHAR(16)  NOT NULL DEFAULT 'tenant' CHECK (scope_type IN ('system', 'provider', 'tenant')),
  ADD COLUMN IF NOT EXISTS provider_id   UUID REFERENCES providers(id) ON DELETE RESTRICT,
  ADD COLUMN IF NOT EXISTS tenant_id     UUID REFERENCES tenants(id) ON DELETE RESTRICT,
  ADD COLUMN IF NOT EXISTS role          VARCHAR(32)  NOT NULL DEFAULT 'viewer',
  ADD COLUMN IF NOT EXISTS is_owner      BOOLEAN      NOT NULL DEFAULT FALSE,
  ADD COLUMN IF NOT EXISTS status        VARCHAR(16)  NOT NULL DEFAULT 'invited' CHECK (status IN ('invited', 'active', 'locked')),
  ADD COLUMN IF NOT EXISTS created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  ADD COLUMN IF NOT EXISTS updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  ADD COLUMN IF NOT EXISTS deleted_at    TIMESTAMPTZ,
  ADD COLUMN IF NOT EXISTS deleted_by    UUID;

CREATE UNIQUE INDEX IF NOT EXISTS uq_users_email
  ON users (email) WHERE email IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_users_provider_single_owner
  ON users (provider_id) WHERE scope_type = 'provider' AND is_owner = TRUE AND deleted_at IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_users_tenant_single_owner
  ON users (tenant_id) WHERE scope_type = 'tenant' AND is_owner = TRUE AND deleted_at IS NULL;

ALTER TABLE providers
  ADD CONSTRAINT fk_providers_owner_user FOREIGN KEY (owner_user_id) REFERENCES users(id) ON DELETE RESTRICT;

ALTER TABLE tenants
  ADD CONSTRAINT fk_tenants_owner_user FOREIGN KEY (owner_user_id) REFERENCES users(id) ON DELETE RESTRICT;

CREATE TABLE owner_invitations (
  id          UUID         PRIMARY KEY,
  user_id     UUID         NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  scope_type  VARCHAR(16)  NOT NULL CHECK (scope_type IN ('provider', 'tenant')),
  provider_id UUID REFERENCES providers(id) ON DELETE RESTRICT,
  tenant_id   UUID REFERENCES tenants(id) ON DELETE RESTRICT,
  email       VARCHAR(255) NOT NULL,
  token_hash  VARCHAR(128) NOT NULL,
  status      VARCHAR(16)  NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed', 'accepted')),
  attempts    INTEGER      NOT NULL DEFAULT 0,
  last_error  TEXT         NOT NULL DEFAULT '',
  sent_at     TIMESTAMPTZ,
  expires_at  TIMESTAMPTZ  NOT NULL,
  created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  updated_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_owner_invitations_user_status
  ON owner_invitations (user_id, status);
