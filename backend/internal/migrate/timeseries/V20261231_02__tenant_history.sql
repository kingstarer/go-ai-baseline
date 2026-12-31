-- Empty baseline: temporarily disable compression before adding required columns.
SELECT remove_compression_policy('iot_telemetry_history');
ALTER TABLE iot_telemetry_history SET (timescaledb.compress=false);
ALTER TABLE iot_telemetry_history
    ADD COLUMN tenant_id BIGINT NOT NULL CHECK (tenant_id > 0),
    ADD COLUMN received_at TIMESTAMP(6) NOT NULL,
    ADD COLUMN source SMALLINT NOT NULL,
    ADD COLUMN reporter SMALLINT NOT NULL;
DROP INDEX idx_iot_telemetry_history_trend;
CREATE INDEX idx_iot_telemetry_history_trend
    ON iot_telemetry_history (tenant_id, did, module_instance, identifier, observed_at DESC);

ALTER TABLE iot_telemetry_history SET (
    timescaledb.compress,
    timescaledb.compress_segmentby = 'tenant_id, did, module_instance, identifier',
    timescaledb.compress_orderby = 'observed_at DESC'
);
SELECT add_compression_policy('iot_telemetry_history', INTERVAL '7 days');
