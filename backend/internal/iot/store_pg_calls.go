package iot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go-ai-baseline/internal/access"
)

const callColumns = "id,tenant_id,request_no,did,root_did,adapter_code,module_instance,identifier,call_type,input,output_model,status,correlation_id,result,diagnostic,error_code,error_message,timeout_ms,started_at,sent_at,timed_out_at,finished_at,creator,updater,updated_at,created_at"

func scanCall(row interface{ Scan(...any) error }) (ServiceCall, error) {
	var c ServiceCall
	var input, result []byte
	err := row.Scan(&c.ID, &c.TenantID, &c.RequestNo, &c.Did, &c.RootDid, &c.AdapterCode, &c.ModuleInstance, &c.Identifier, &c.CallType, &input, &c.outputModel, &c.Status, &c.CorrelationID, &result, &c.Diagnostic, &c.ErrorCode, &c.ErrorMessage, &c.TimeoutMs, &c.StartedAt, &c.SentAt, &c.TimedOutAt, &c.FinishedAt, &c.Creator, &c.Updater, &c.UpdatedAt, &c.CreatedAt)
	if err != nil {
		return c, err
	}
	if err := decodeJSONNumbers(input, &c.Input); err != nil {
		return c, fmt.Errorf("decode call input: %w", err)
	}
	if len(result) > 0 {
		if err := decodeJSONNumbers(result, &c.Result); err != nil {
			return c, fmt.Errorf("decode call result: %w", err)
		}
	}
	return c, nil
}

// FindCall also sees archived IDs, solely for request-number deduplication.
func (s *PostgresStore) FindCall(ctx context.Context, requestNo string) (ServiceCall, error) {
	if !hasTenant(ctx) {
		return ServiceCall{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	c, err := scanCall(s.pool.QueryRow(ctx, "SELECT "+callColumns+" FROM iot_service_call WHERE tenant_id=$1 AND request_no=$2", TenantIDFromContext(ctx), requestNo))
	if errors.Is(err, pgx.ErrNoRows) {
		return ServiceCall{}, newError(CodeNotFound, "service call not found")
	}
	return c, err
}

func (s *PostgresStore) CreateCall(ctx context.Context, c ServiceCall) (ServiceCall, bool, error) {
	if !hasTenant(ctx) || c.TenantID != TenantIDFromContext(ctx) {
		return ServiceCall{}, false, newError(CodeUnauthorized, "call tenant does not match identity")
	}
	call, err := scanCall(s.pool.QueryRow(ctx, `
		INSERT INTO iot_service_call (tenant_id,request_no,did,root_did,adapter_code,module_instance,identifier,call_type,input,output_model,timeout_ms,status,creator,updater)
		SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,'pending',$12,$12
		FROM iot_device d
		JOIN iot_device r ON r.tenant_id=d.tenant_id
		  AND r.id=d.root_did
		WHERE d.tenant_id=$1
		  AND d.id=$3
		  AND d.root_did=$4
		  AND d.lifecycle_state=$13
		  AND r.lifecycle_state=$13
		ON CONFLICT (tenant_id,request_no) DO NOTHING
		RETURNING `+callColumns,
		c.TenantID, c.RequestNo, c.Did, c.RootDid, c.AdapterCode, c.ModuleInstance, c.Identifier, c.CallType, c.Input, c.outputModel, c.TimeoutMs, actorFromContext(ctx), LifecycleEnabled))
	if errors.Is(err, pgx.ErrNoRows) {
		existing, err := s.FindCall(ctx, c.RequestNo)
		if errorCodeOf(err) == CodeNotFound {
			return ServiceCall{}, false, newError(CodeConflict, "target or root is no longer available")
		}
		return existing, false, err
	}
	if err != nil {
		return ServiceCall{}, false, fmt.Errorf("create service call: %w", err)
	}
	return call, true, nil
}

func (s *PostgresStore) MarkCallSent(ctx context.Context, did, id int64) (ServiceCall, error) {
	if !hasTenant(ctx) {
		return ServiceCall{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	c, err := scanCall(s.pool.QueryRow(ctx, `
		UPDATE iot_service_call c
		SET status='sent',
		    sent_at=clock_timestamp(),
		    updater=$4,
		    updated_at=clock_timestamp()
		FROM iot_device d, iot_device r
		WHERE c.tenant_id=$1
		  AND c.did=$2
		  AND c.id=$3
		  AND c.status='pending'
		  AND clock_timestamp()<c.started_at + c.timeout_ms * INTERVAL '1 millisecond'
		  AND d.id=c.did
		  AND d.tenant_id=c.tenant_id
		  AND d.root_did=c.root_did
		  AND r.id=d.root_did
		  AND r.tenant_id=d.tenant_id
		  AND d.lifecycle_state=$5
		  AND r.lifecycle_state=$5
		RETURNING `+qualifiedCallColumns("c"), TenantIDFromContext(ctx), did, id, actorFromContext(ctx), LifecycleEnabled))
	if errors.Is(err, pgx.ErrNoRows) {
		return s.GetCall(ctx, did, id)
	}
	if err != nil {
		return ServiceCall{}, fmt.Errorf("mark service call sent: %w", err)
	}
	return c, nil
}

func qualifiedCallColumns(alias string) string {
	return alias + "." + strings.ReplaceAll(callColumns, ",", ","+alias+".")
}

type callDB interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

// expireCalls records the original deadline even if a definitive receipt arrives later.
func expireCalls(ctx context.Context, db callDB, tenant, did, id int64) error {
	_, err := db.Exec(ctx, `
		UPDATE iot_service_call
		SET status='timeout',
		    timed_out_at=started_at+timeout_ms*INTERVAL '1 millisecond',
		    error_code='timeout',
		    error_message='device execution result is unknown',
		    updater='system',
		    updated_at=clock_timestamp()
		WHERE tenant_id=$1
		  AND did=$2
		  AND ($3=0 OR id=$3)
		  AND status IN ('pending','sent','accepted')
		  AND clock_timestamp()>=started_at+timeout_ms*INTERVAL '1 millisecond'`, tenant, did, id)
	if err != nil {
		return fmt.Errorf("expire service calls: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetCall(ctx context.Context, did, id int64) (ServiceCall, error) {
	if !hasTenant(ctx) {
		return ServiceCall{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	if err := expireCalls(ctx, s.pool, tenant, did, id); err != nil {
		return ServiceCall{}, err
	}
	c, err := scanCall(s.pool.QueryRow(ctx, "SELECT "+qualifiedCallColumns("c")+" FROM iot_service_call c JOIN iot_device d ON d.id=c.did AND d.tenant_id=c.tenant_id WHERE c.tenant_id=$1 AND c.did=$2 AND c.id=$3", tenant, did, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return ServiceCall{}, newError(CodeNotFound, "service call not found")
	}
	if err != nil {
		return ServiceCall{}, fmt.Errorf("read service call: %w", err)
	}
	return c, nil
}

func (s *PostgresStore) ListServiceCalls(ctx context.Context, did int64, limit int) ([]ServiceCall, error) {
	if !hasTenant(ctx) {
		return nil, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	if err := expireCalls(ctx, s.pool, tenant, did, 0); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, "SELECT "+qualifiedCallColumns("c")+" FROM iot_service_call c JOIN iot_device d ON d.id=c.did AND d.tenant_id=c.tenant_id WHERE c.tenant_id=$1 AND c.did=$2 ORDER BY c.id DESC LIMIT $3", tenant, did, limit)
	if err != nil {
		return nil, fmt.Errorf("list service calls: %w", err)
	}
	defer rows.Close()
	out := []ServiceCall{}
	for rows.Next() {
		call, err := scanCall(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, call)
	}
	return out, rows.Err()
}

func (s *PostgresStore) RecordReceipt(ctx context.Context, original ServiceCall, receipt access.Receipt, diag access.Diagnostic, at time.Time) (ServiceCall, error) {
	if !hasTenant(ctx) || original.TenantID != TenantIDFromContext(ctx) {
		return ServiceCall{}, newError(CodeUnauthorized, "receipt tenant does not match identity")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ServiceCall{}, fmt.Errorf("begin service receipt: %w", err)
	}
	// Returns ErrTxClosed only after successful commit.
	defer tx.Rollback(ctx)
	if _, err := lockDevice(ctx, tx, original.TenantID, original.Did); err != nil {
		return ServiceCall{}, err
	}
	if err := expireCalls(ctx, tx, original.TenantID, original.Did, original.ID); err != nil {
		return ServiceCall{}, err
	}
	c, err := scanCall(tx.QueryRow(ctx, "SELECT "+callColumns+" FROM iot_service_call WHERE tenant_id=$1 AND did=$2 AND id=$3 FOR UPDATE", original.TenantID, original.Did, original.ID))
	if errors.Is(err, pgx.ErrNoRows) {
		return ServiceCall{}, newError(CodeNotFound, "service call not found")
	}
	if err != nil {
		return ServiceCall{}, fmt.Errorf("load service call for receipt: %w", err)
	}
	if !matchesReceipt(c, receipt) {
		return ServiceCall{}, newError(CodeConflict, "receipt identity mismatch")
	}
	if callFinished(c.Status) {
		if c.Status != receipt.Status || !sameJSON(c.Result, receipt.Result) || c.ErrorCode != receipt.ReasonCode {
			slog.WarnContext(ctx, "contradictory service receipt", "tenant", c.TenantID, "did", c.Did, "call", c.ID)
		}
		return c, nil
	}
	if c.SentAt == nil {
		return ServiceCall{}, newError(CodeConflict, "service call was not sent")
	}

	status, correlation := receipt.Status, receipt.CorrelationID
	var finished *time.Time

	message := ""
	if c.Status == callTimeout && status == access.StatusAccepted {
		status, message, receipt.ReasonCode = callTimeout, c.ErrorMessage, c.ErrorCode
	}
	if callFinished(status) {
		finished = &at
	}
	if status == access.StatusFailed {
		message = "device rejected the request or reported an execution failure"
	}
	updated, err := scanCall(tx.QueryRow(ctx, `
		UPDATE iot_service_call
		SET status=$4,
		    correlation_id=$5,
		    result=$6,
		    diagnostic=$7,
		    error_code=$8,
		    error_message=$9,
		    finished_at=$10,
		    updater=$11,
		    updated_at=clock_timestamp()
		WHERE tenant_id=$1
		  AND did=$2
		  AND id=$3
		RETURNING `+callColumns, c.TenantID, c.Did, c.ID, status, correlation, receipt.Result, diag, receipt.ReasonCode, message, finished, actorFromContext(ctx)))
	if err != nil {
		return ServiceCall{}, fmt.Errorf("persist service receipt: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ServiceCall{}, fmt.Errorf("commit service receipt: %w", err)
	}
	return updated, nil
}

func (s *PostgresStore) MarkCallUnavailable(ctx context.Context, did, id int64) (ServiceCall, error) {
	if !hasTenant(ctx) {
		return ServiceCall{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE iot_service_call
		SET error_code='result_unavailable',
		    error_message='device execution result is unknown',
		    updater='system',
		    updated_at=clock_timestamp()
		WHERE tenant_id=$1
		  AND did=$2
		  AND id=$3
		  AND status IN ('sent','accepted')`, TenantIDFromContext(ctx), did, id)
	if err != nil {
		return ServiceCall{}, fmt.Errorf("record unavailable result: %w", err)
	}
	return s.GetCall(ctx, did, id)
}
