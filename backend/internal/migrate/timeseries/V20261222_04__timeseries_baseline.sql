-- 时序库基线：遥测历史超表。
-- 按天分块，7 天前的分块压缩，180 天前的分块自动清理；时间列存 UTC 墙钟（无时区）。

CREATE EXTENSION IF NOT EXISTS timescaledb;

CREATE SEQUENCE iot_telemetry_history_id_seq;

CREATE TABLE iot_telemetry_history (
    id              BIGINT        NOT NULL DEFAULT nextval('iot_telemetry_history_id_seq'),
    did             BIGINT        NOT NULL,
    module_instance VARCHAR(32)   NOT NULL,
    identifier      VARCHAR(50)   NOT NULL,
    bool_val        BOOLEAN,
    long_val        BIGINT,
    double_val      DOUBLE PRECISION,
    str_val         VARCHAR(1024),
    json_val        JSONB,
    observed_at     TIMESTAMP(6)  NOT NULL,
    create_time     TIMESTAMP(6)  NOT NULL DEFAULT CURRENT_TIMESTAMP
);

COMMENT ON TABLE iot_telemetry_history IS '遥测历史超表：按天分块，7 天压缩，保留 180 天';
COMMENT ON COLUMN iot_telemetry_history.observed_at IS '观测时间（UTC 墙钟）';

SELECT create_hypertable(
    'iot_telemetry_history',
    'observed_at',
    chunk_time_interval => INTERVAL '1 day'
);

CREATE INDEX idx_iot_telemetry_history_trend
    ON iot_telemetry_history (did, module_instance, identifier, observed_at DESC);

ALTER TABLE iot_telemetry_history SET (
    timescaledb.compress,
    timescaledb.compress_segmentby = 'did, module_instance, identifier',
    timescaledb.compress_orderby = 'observed_at DESC'
);

SELECT add_compression_policy('iot_telemetry_history', INTERVAL '7 days');
SELECT add_retention_policy('iot_telemetry_history', INTERVAL '180 days');
