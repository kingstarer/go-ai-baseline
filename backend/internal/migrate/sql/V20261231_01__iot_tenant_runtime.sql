-- New installation. Tenant scope is always supplied by the authenticated service.
ALTER TABLE iot_product
    ADD COLUMN tenant_id BIGINT NOT NULL CHECK (tenant_id > 0),
    ADD COLUMN adapter_code VARCHAR(64) NOT NULL,
    ADD UNIQUE (tenant_id, id),
    ADD COLUMN creator VARCHAR(100) NOT NULL,
    ADD COLUMN updater VARCHAR(100) NOT NULL,
    DROP CONSTRAINT iot_product_code_key,
    ADD UNIQUE (tenant_id, code);

ALTER TABLE iot_thing_model
    ADD COLUMN tenant_id BIGINT NOT NULL CHECK (tenant_id > 0),
    ADD COLUMN creator VARCHAR(100) NOT NULL,
    ADD COLUMN updater VARCHAR(100) NOT NULL,
    DROP CONSTRAINT iot_thing_model_model_id_key,
    ADD UNIQUE (tenant_id, model_id),
    DROP CONSTRAINT iot_thing_model_product_id_fkey,
    ADD FOREIGN KEY (tenant_id, product_id) REFERENCES iot_product (tenant_id, id) ON DELETE CASCADE;

ALTER TABLE iot_device
    ADD COLUMN tenant_id BIGINT NOT NULL CHECK (tenant_id > 0),
    ADD UNIQUE (tenant_id, id),
    ADD COLUMN creator VARCHAR(100) NOT NULL,
    ADD COLUMN updater VARCHAR(100) NOT NULL,
    DROP CONSTRAINT iot_device_sn_key,
    ADD UNIQUE (tenant_id, sn),
    DROP CONSTRAINT iot_device_product_id_fkey,
    ADD FOREIGN KEY (tenant_id, product_id) REFERENCES iot_product (tenant_id, id),
    DROP CONSTRAINT iot_device_parent_did_fkey,
    ADD FOREIGN KEY (tenant_id, parent_did) REFERENCES iot_device (tenant_id, id);

ALTER TABLE iot_telemetry_latest
    ADD COLUMN tenant_id BIGINT NOT NULL CHECK (tenant_id > 0),
    DROP CONSTRAINT iot_telemetry_latest_pkey,
    ADD COLUMN category VARCHAR(16) NOT NULL DEFAULT 'telemetry' CHECK (category IN ('properties','telemetry')),
    ADD COLUMN source SMALLINT NOT NULL,
    ADD COLUMN reporter SMALLINT NOT NULL,
    ADD PRIMARY KEY (tenant_id, did, category, module_instance, identifier),
    DROP CONSTRAINT iot_telemetry_latest_did_fkey,
    ADD FOREIGN KEY (tenant_id, did) REFERENCES iot_device (tenant_id, id) ON DELETE CASCADE;

ALTER TABLE iot_device ADD FOREIGN KEY (tenant_id, root_did) REFERENCES iot_device (tenant_id, id) DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX idx_iot_device_parent ON iot_device (tenant_id, parent_did);

CREATE TABLE iot_device_desired (
    tenant_id BIGINT NOT NULL CHECK (tenant_id > 0),
    did BIGINT NOT NULL,
    module_instance VARCHAR(32) NOT NULL,
    identifier VARCHAR(50) NOT NULL,
    value JSONB NOT NULL,
    desired_version INTEGER NOT NULL CHECK (desired_version > 0),
    sync_state SMALLINT NOT NULL CHECK (sync_state IN (1, 2, 3)),
    sync_reason VARCHAR(64) NOT NULL DEFAULT '',
    synced_at TIMESTAMPTZ,
    creator VARCHAR(100) NOT NULL,
    updater VARCHAR(100) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, did, module_instance, identifier),
    FOREIGN KEY (tenant_id, did) REFERENCES iot_device (tenant_id, id) ON DELETE CASCADE
);

-- Calls and events retain the original device identity after deletion.
CREATE TABLE iot_service_call (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL CHECK (tenant_id > 0),
    request_no VARCHAR(128) NOT NULL,
    did BIGINT NOT NULL,
    root_did BIGINT NOT NULL,
    adapter_code VARCHAR(64) NOT NULL,
    module_instance VARCHAR(32) NOT NULL,
    identifier VARCHAR(50) NOT NULL,
    call_type VARCHAR(16) NOT NULL,
    input JSONB NOT NULL,
    output_model JSONB NOT NULL,
    status VARCHAR(16) NOT NULL CHECK (status IN ('pending','sent','accepted','success','failed','timeout')),
    correlation_id VARCHAR(128) NOT NULL DEFAULT '',
    result JSONB,
    diagnostic JSONB,
    error_code VARCHAR(64) NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    timeout_ms INTEGER NOT NULL CHECK (timeout_ms > 0),
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at TIMESTAMPTZ,
    timed_out_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ,
    creator VARCHAR(100) NOT NULL,
    updater VARCHAR(100) NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, request_no)
);
CREATE INDEX idx_iot_service_call_device ON iot_service_call (tenant_id, did, id DESC);

CREATE TABLE iot_device_event (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL CHECK (tenant_id > 0),
    did BIGINT NOT NULL,
    event_key VARCHAR(512) NOT NULL,
    module_instance VARCHAR(32) NOT NULL,
    identifier VARCHAR(50) NOT NULL,
    event_type VARCHAR(32) NOT NULL,
    params JSONB NOT NULL,
    source SMALLINT NOT NULL,
    reporter SMALLINT NOT NULL,
    observed_at TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL,
    create_time TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, did, event_key)
);
CREATE INDEX idx_iot_device_event_time ON iot_device_event (tenant_id, did, observed_at DESC, id DESC);

-- Identity and role assignments are scoped by tenant.
CREATE TABLE system_tenant (
    id BIGINT PRIMARY KEY,
    name TEXT NOT NULL,
    status SMALLINT NOT NULL DEFAULT 1
);
CREATE TABLE system_users (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES system_tenant(id),
    username VARCHAR(64) NOT NULL,
    password_hash TEXT NOT NULL,
    status SMALLINT NOT NULL DEFAULT 1,
    bootstrap TEXT NOT NULL DEFAULT '',
    UNIQUE (tenant_id, username),
    UNIQUE (tenant_id, id)
);
CREATE TABLE system_role (
    tenant_id BIGINT NOT NULL REFERENCES system_tenant(id),
    code TEXT NOT NULL,
    status SMALLINT NOT NULL DEFAULT 1,
    PRIMARY KEY (tenant_id, code)
);
CREATE TABLE system_user_role (
    tenant_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    role_code TEXT NOT NULL,
    PRIMARY KEY (tenant_id, user_id, role_code),
    FOREIGN KEY (tenant_id, user_id) REFERENCES system_users (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, role_code) REFERENCES system_role (tenant_id, code)
);
CREATE TABLE system_role_permission (
    tenant_id BIGINT NOT NULL,
    role_code TEXT NOT NULL,
    permission TEXT NOT NULL,
    PRIMARY KEY (tenant_id, role_code, permission),
    FOREIGN KEY (tenant_id, role_code) REFERENCES system_role (tenant_id, code)
);
CREATE TABLE system_session (
    token_hash TEXT PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    FOREIGN KEY (tenant_id, user_id) REFERENCES system_users (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX idx_session_expiration ON system_session (expires_at);
CREATE TABLE system_login_log (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL,
    user_id BIGINT,
    result SMALLINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO system_tenant (id, name) VALUES (1,'租户甲'), (2,'租户乙') ON CONFLICT DO NOTHING;
INSERT INTO system_role (tenant_id, code)
SELECT id, code FROM system_tenant CROSS JOIN (VALUES ('admin'), ('operator'), ('viewer')) AS roles(code)
WHERE id IN (1, 2) ON CONFLICT DO NOTHING;
INSERT INTO system_role_permission (tenant_id, role_code, permission)
SELECT tenant_id, code, permission FROM system_role CROSS JOIN (VALUES
    ('admin','iot:read'), ('admin','iot:service:call'), ('admin','iot:write'),
    ('operator','iot:read'), ('operator','iot:service:call'), ('viewer','iot:read')
) AS grants(role,permission) WHERE tenant_id IN (1, 2) AND code=role ON CONFLICT DO NOTHING;
