package iot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"go-ai-baseline/internal/access"
)

const (
	syncPending = 1
	syncDone    = 2
	syncFailed  = 3
)

type syncFailure struct {
	point   access.Point
	version int
	reason  string
}

// Lock the device row so concurrent first reports, state transitions, and
// desired writes are serialized even before any latest/desired rows exist.
func lockDevice(ctx context.Context, tx pgx.Tx, tenant, did int64) (int64, error) {
	var root int64
	err := tx.QueryRow(ctx, "SELECT root_did FROM iot_device WHERE tenant_id=$1 AND id=$2 FOR UPDATE", tenant, did).Scan(&root)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, newError(CodeDeviceNotFound, "device %d not found", did)
	}
	if err != nil {
		return 0, fmt.Errorf("lock device: %w", err)
	}
	return root, nil
}

func (s *PostgresStore) SaveSamples(ctx context.Context, did int64, samples []TelemetrySample) ([]TelemetryHistoryRow, error) {
	_, history, err := s.saveReport(ctx, access.Target{TenantID: TenantIDFromContext(ctx), DID: did}, samples, nil, nil)
	return history, err
}

func (s *PostgresStore) SaveReport(ctx context.Context, target access.Target, samples []TelemetrySample, events []DeviceEvent, failures []syncFailure) (int, []TelemetryHistoryRow, error) {
	if target.RootDID <= 0 {
		return 0, nil, newError(CodeInvalidRequest, "report requires a communication root")
	}
	return s.saveReport(ctx, target, samples, events, failures)
}

func (s *PostgresStore) saveReport(ctx context.Context, target access.Target, samples []TelemetrySample, events []DeviceEvent, failures []syncFailure) (int, []TelemetryHistoryRow, error) {
	tenant, did := target.TenantID, target.DID
	if !hasTenant(ctx) || tenant != TenantIDFromContext(ctx) {
		return 0, nil, newError(CodeUnauthorized, "report tenant does not match identity")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, nil, fmt.Errorf("begin report: %w", err)
	}
	// Rollback releases the connection on every error path; it is already closed after Commit.
	defer tx.Rollback(ctx)
	root, err := lockDevice(ctx, tx, tenant, did)
	if err != nil {
		return 0, nil, err
	}
	if target.RootDID != 0 && target.RootDID != root {
		return 0, nil, newError(CodeDeviceNotFound, "report root mismatch")
	}
	count := 0
	history := make([]TelemetryHistoryRow, 0, len(samples))
	for _, sample := range samples {
		sample.ReceivedAt = sample.ReceivedAt.UTC().Truncate(time.Microsecond)
		sample.ObservedAt = sample.ObservedAt.UTC().Truncate(time.Microsecond)
		if sample.ReceivedAt.IsZero() {
			return 0, nil, newError(CodeInvalidRequest, "sample receive time is required")
		}
		if sample.ObservedAt.IsZero() {
			sample.ObservedAt = sample.ReceivedAt
		}
		prev, err := scanLatest(tx.QueryRow(ctx, `
		SELECT category,module_instance,identifier,bool_val,long_val,double_val,str_val,json_val,observed_at,received_at,source,reporter
		FROM iot_telemetry_latest
		WHERE tenant_id=$1
		  AND did=$2
		  AND category=$3
		  AND module_instance=$4
		  AND identifier=$5`, tenant, did, sample.Category, sample.ModuleInstance, sample.Identifier))
		hasPrev := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, nil, fmt.Errorf("read prior observation: %w", err)
		}
		if hasPrev && (sample.ObservedAt.Before(prev.ObservedAt) || (sample.ObservedAt.Equal(prev.ObservedAt) && !sample.ReceivedAt.After(prev.ReceivedAt))) {
			continue
		}
		var raw any
		if len(sample.JSON) > 0 {
			raw = sample.JSON
		}
		_, err = tx.Exec(ctx, `
		INSERT INTO iot_telemetry_latest (tenant_id,did,category,module_instance,identifier,bool_val,long_val,double_val,str_val,json_val,observed_at,received_at,source,reporter)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
		ON CONFLICT (tenant_id,did,category,module_instance,identifier)
		DO UPDATE
		SET bool_val=EXCLUDED.bool_val,
		    long_val=EXCLUDED.long_val,
		    double_val=EXCLUDED.double_val,
		    str_val=EXCLUDED.str_val,
		    json_val=EXCLUDED.json_val,
		    observed_at=EXCLUDED.observed_at,
		    received_at=EXCLUDED.received_at,
		    source=EXCLUDED.source,
		    reporter=EXCLUDED.reporter`,
			tenant, did, sample.Category, sample.ModuleInstance, sample.Identifier, sample.Bool, sample.Long, sample.Double, sample.Str, raw, sample.ObservedAt, sample.ReceivedAt, sample.Source, sample.Reporter)
		if err != nil {
			return 0, nil, fmt.Errorf("update latest observation: %w", err)
		}
		count++
		if sample.OnlineEvent != nil && hasPrev && !reflect.DeepEqual(prev.Value, sampleValue(sample)) {
			event := *sample.OnlineEvent
			event.ObservedAt, event.ReceivedAt = sample.ObservedAt, sample.ReceivedAt
			event.Key = fmt.Sprintf("platform:online:%s:%d:%d", sample.ModuleInstance, sample.ObservedAt.UnixMicro(), sample.ReceivedAt.UnixMicro())
			if err := insertEvent(ctx, tx, tenant, did, event); err != nil {
				return 0, nil, err
			}
		}
		if sample.Category == access.Properties {
			if err := reconcileDesired(ctx, tx, tenant, did, sample); err != nil {
				return 0, nil, err
			}
		}
		if sample.Category == access.Telemetry && shouldWriteHistory(sample, prev, hasPrev) {
			history = append(history, TelemetryHistoryRow{TenantID: tenant, Did: did, ModuleInstance: sample.ModuleInstance, Identifier: sample.Identifier, Bool: sample.Bool, Long: sample.Long, Double: sample.Double, Str: sample.Str, JSON: sample.JSON, ObservedAt: sample.ObservedAt, ReceivedAt: sample.ReceivedAt, Source: sample.Source, Reporter: sample.Reporter, History: sample.History})
		}
	}
	for _, event := range events {
		if err := insertEvent(ctx, tx, tenant, did, event); err != nil {
			return 0, nil, err
		}
	}
	for _, failure := range failures {
		_, err := tx.Exec(ctx, `
		UPDATE iot_device_desired
		SET sync_state=$5,
		    sync_reason=$6,
		    updater=$7,
		    updated_at=now()
		WHERE tenant_id=$1
		  AND did=$2
		  AND module_instance=$3
		  AND identifier=$4
		  AND desired_version=$8
		  AND sync_state<>$9`,
			tenant, did, failure.point.ModuleInstance, failure.point.Identifier, syncFailed, failure.reason, actorFromContext(ctx), failure.version, syncDone)
		if err != nil {
			return 0, nil, fmt.Errorf("record config sync failure: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, nil, fmt.Errorf("commit observations and events: %w", err)
	}
	return count, history, nil
}

const desiredColumns = "did,module_instance,identifier,value,desired_version,sync_state,synced_at,sync_reason,updated_at"

func scanDesired(row interface{ Scan(...any) error }) (DesiredValue, error) {
	var v DesiredValue
	var raw []byte
	if err := row.Scan(&v.Did, &v.ModuleInstance, &v.Identifier, &raw, &v.DesiredVersion, &v.SyncState, &v.SyncedAt, &v.SyncReason, &v.UpdatedAt); err != nil {
		return v, err
	}
	if err := decodeJSONNumbers(raw, &v.Value); err != nil {
		return v, fmt.Errorf("decode desired value: %w", err)
	}
	return v, nil
}

func (s *PostgresStore) ListDesired(ctx context.Context, did int64) ([]DesiredValue, error) {
	if !hasTenant(ctx) {
		return nil, newError(CodeUnauthorized, "tenant identity is required")
	}
	rows, err := s.pool.Query(ctx, "SELECT "+desiredColumns+" FROM iot_device_desired WHERE tenant_id=$1 AND did=$2 ORDER BY module_instance,identifier", TenantIDFromContext(ctx), did)
	if err != nil {
		return nil, fmt.Errorf("list desired values: %w", err)
	}
	defer rows.Close()
	out := []DesiredValue{}
	for rows.Next() {
		v, err := scanDesired(rows)
		if err != nil {
			return nil, fmt.Errorf("read desired value: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *PostgresStore) UpsertDesired(ctx context.Context, did int64, point access.Point, value any, expectedVersion int) (DesiredValue, error) {
	if !hasTenant(ctx) {
		return DesiredValue{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant, actor := TenantIDFromContext(ctx), actorFromContext(ctx)
	raw, err := json.Marshal(value)
	if err != nil {
		return DesiredValue{}, fmt.Errorf("encode desired value: %w", err)
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return DesiredValue{}, fmt.Errorf("begin desired write: %w", err)
	}
	// Rollback is redundant after a successful Commit.
	defer tx.Rollback(ctx)
	if _, err := lockDevice(ctx, tx, tenant, did); err != nil {
		return DesiredValue{}, err
	}
	previous, err := scanDesired(tx.QueryRow(ctx, "SELECT "+desiredColumns+" FROM iot_device_desired WHERE tenant_id=$1 AND did=$2 AND module_instance=$3 AND identifier=$4", tenant, did, point.ModuleInstance, point.Identifier))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return DesiredValue{}, fmt.Errorf("read current desired value: %w", err)
	}
	if err == nil && sameJSON(previous.Value, value) {
		return previous, nil
	}
	if expectedVersion != previous.DesiredVersion {
		return DesiredValue{}, newError(CodeConflict, "expected desired version %d, current %d", expectedVersion, previous.DesiredVersion)
	}
	next, err := scanDesired(tx.QueryRow(ctx, `
		INSERT INTO iot_device_desired (tenant_id,did,module_instance,identifier,value,desired_version,sync_state,creator,updater)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8)
		ON CONFLICT (tenant_id,did,module_instance,identifier)
		DO UPDATE
		SET value=EXCLUDED.value,
		    desired_version=EXCLUDED.desired_version,
		    sync_state=EXCLUDED.sync_state,
		    sync_reason='',
		    synced_at=NULL,
		    updater=EXCLUDED.updater,
		    updated_at=now()
		RETURNING `+desiredColumns,
		tenant, did, point.ModuleInstance, point.Identifier, raw, expectedVersion+1, syncPending, actor))
	if err != nil {
		return DesiredValue{}, fmt.Errorf("write desired value: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return DesiredValue{}, fmt.Errorf("commit desired value: %w", err)
	}
	return next, nil
}

// An unversioned report can disprove a prior confirmation, but cannot
// confirm a target. Only samples accepted by the latest-value ordering reach here.
func reconcileDesired(ctx context.Context, tx pgx.Tx, tenant, did int64, sample TelemetrySample) error {
	raw, err := json.Marshal(sampleValue(sample))
	if err != nil {
		return fmt.Errorf("encode reported property: %w", err)
	}
	_, err = tx.Exec(ctx, `
		UPDATE iot_device_desired
		SET sync_state = CASE WHEN desired_version=$5 AND value=$6 THEN 2 ELSE 3 END,
		    sync_reason = CASE
		        WHEN sync_state<>2 AND desired_version<>$5 THEN 'version_mismatch'
		        WHEN value<>$6 THEN 'value_mismatch'
		        ELSE ''
		    END,
		    synced_at = CASE WHEN desired_version=$5 AND value=$6 THEN $7::timestamptz END,
		    updater=$8,
		    updated_at=now()
		WHERE tenant_id=$1 AND did=$2 AND module_instance=$3 AND identifier=$4
		  AND ((sync_state=2 AND value<>$6)
		       OR ($5::integer IS NOT NULL AND (sync_state<>2 OR desired_version=$5)))`,
		tenant, did, sample.ModuleInstance, sample.Identifier, sample.AppliedVersion, raw, sample.ReceivedAt, actorFromContext(ctx))
	if err != nil {
		return fmt.Errorf("compare applied config: %w", err)
	}
	return nil
}

func insertEvent(ctx context.Context, tx pgx.Tx, tenant, did int64, event DeviceEvent) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO iot_device_event (tenant_id,did,event_key,module_instance,identifier,event_type,params,source,reporter,observed_at,received_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (tenant_id,did,event_key) DO NOTHING`, tenant, did, event.Key, event.ModuleInstance, event.Identifier, event.EventType, event.Params, event.Source, event.Reporter, event.ObservedAt, event.ReceivedAt)
	if err != nil {
		return fmt.Errorf("write device event: %w", err)
	}
	return nil
}

func (s *PostgresStore) QueryEvents(ctx context.Context, did int64, q EventQuery) ([]DeviceEvent, error) {
	if !hasTenant(ctx) {
		return nil, newError(CodeUnauthorized, "tenant identity is required")
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id,tenant_id,did,module_instance,identifier,event_type,params,source,reporter,observed_at,received_at,create_time
		FROM iot_device_event
		WHERE tenant_id=$1
		  AND did=$2
		  AND observed_at BETWEEN $3
		  AND $4
		  AND ($5='' OR module_instance=$5)
		  AND ($6='' OR identifier=$6)
		ORDER BY observed_at DESC,id DESC
		LIMIT $7`, TenantIDFromContext(ctx), did, q.From, q.To, q.ModuleInstance, q.Identifier, MaxHistoryPoints)
	if err != nil {
		return nil, fmt.Errorf("query device events: %w", err)
	}
	defer rows.Close()
	events := []DeviceEvent{}
	for rows.Next() {
		var v DeviceEvent
		if err := rows.Scan(&v.ID, &v.TenantID, &v.Did, &v.ModuleInstance, &v.Identifier, &v.EventType, &v.Params, &v.Source, &v.Reporter, &v.ObservedAt, &v.ReceivedAt, &v.CreateTime); err != nil {
			return nil, fmt.Errorf("decode device event: %w", err)
		}
		events = append(events, v)
	}
	return events, rows.Err()
}
