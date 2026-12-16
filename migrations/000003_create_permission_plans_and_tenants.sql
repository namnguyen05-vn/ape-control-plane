CREATE TABLE permission_plans (
  code        VARCHAR(32)  PRIMARY KEY,
  name        VARCHAR(100) NOT NULL,
  description TEXT         NOT NULL,
  sort_order  SMALLINT     NOT NULL DEFAULT 0,
  created_at  TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

INSERT INTO permission_plans (code, name, description, sort_order) VALUES
  ('fully_managed', 'Fully managed', 'Provider manages everything; tenant users can only view dashboards, APs, alarms and reports.', 1),
  ('co_managed',    'Co-managed',    'Tenant edits sites, SSIDs, radio, reboots; no network/VLAN/mesh, no bulk actions, no factory reset.', 2),
  ('self_service',  'Self-service',  'Tenant self-manages everything within the product ceiling.', 3);

CREATE TABLE tenants (
  id            UUID         PRIMARY KEY,
  provider_id   UUID         NOT NULL REFERENCES providers(id) ON DELETE RESTRICT,
  code          VARCHAR(64)  NOT NULL CHECK (code ~ '^[A-Z0-9]+$'),
  name          VARCHAR(255) NOT NULL,
  status        VARCHAR(16)  NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'locked')),
  plan_code     VARCHAR(32)  NOT NULL REFERENCES permission_plans(code) ON DELETE RESTRICT,
  owner_email   VARCHAR(255) NOT NULL,
  owner_user_id UUID,
  contact_name  VARCHAR(255) NOT NULL DEFAULT '',
  contact_email VARCHAR(255) NOT NULL DEFAULT '',
  contact_phone VARCHAR(50)  NOT NULL DEFAULT '',
  description   TEXT         NOT NULL DEFAULT '',
  locked_at     TIMESTAMPTZ,
  locked_by     UUID,
  created_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  updated_at    TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
  deleted_at    TIMESTAMPTZ,
  deleted_by    UUID,
  CONSTRAINT uq_tenants_provider_code UNIQUE (provider_id, code)
);

CREATE INDEX idx_tenants_provider_status_created
  ON tenants (provider_id, status, created_at DESC) WHERE deleted_at IS NULL;

CREATE INDEX idx_tenants_plan_code
  ON tenants (plan_code) WHERE deleted_at IS NULL;
