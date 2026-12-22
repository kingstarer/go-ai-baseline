-- 业务库基线：产品、设备与遥测最新值；遥测历史在独立时序库（见 timeseries/V20261222_04）。
-- 设备为单父树（parent_did / root_did），遥测按 module_instance + identifier 寻址，值按类型分列存储。

CREATE TABLE iot_product (
    id          BIGSERIAL PRIMARY KEY,
    code        VARCHAR(64)  NOT NULL UNIQUE,
    name        VARCHAR(100) NOT NULL,
    model_id    VARCHAR(64)  NOT NULL,
    description VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE TABLE iot_device (
    id              BIGSERIAL PRIMARY KEY,
    product_id      BIGINT       NOT NULL REFERENCES iot_product (id),
    parent_did      BIGINT       REFERENCES iot_device (id),
    root_did        BIGINT       NOT NULL,
    sn              VARCHAR(128) NOT NULL UNIQUE,
    name            VARCHAR(100) NOT NULL,
    lifecycle_state SMALLINT     NOT NULL DEFAULT 1,
    created_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now()
);

CREATE INDEX idx_iot_device_product ON iot_device (product_id);
CREATE INDEX idx_iot_device_root ON iot_device (root_did);

CREATE TABLE iot_telemetry_latest (
    did             BIGINT      NOT NULL REFERENCES iot_device (id) ON DELETE CASCADE,
    module_instance VARCHAR(32) NOT NULL,
    identifier      VARCHAR(50) NOT NULL,
    bool_val        BOOLEAN,
    long_val        BIGINT,
    double_val      DOUBLE PRECISION,
    str_val         VARCHAR(1024),
    json_val        JSONB,
    observed_at     TIMESTAMPTZ NOT NULL,
    received_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (did, module_instance, identifier)
);
