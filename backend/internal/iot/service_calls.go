package iot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go-ai-baseline/internal/access"
	"go-ai-baseline/internal/thingmodel"
)

type ServiceCallInput struct {
	RequestNo string         `json:"requestNo"`
	Input     map[string]any `json:"input,omitempty"`
	TimeoutMs *int           `json:"timeoutMs,omitempty"`
}

const (
	callSent                = "sent"
	callTimeout             = "timeout"
	defaultServiceTimeoutMs = 30000
	maxServiceTimeoutMs     = 300000
)

func (s *Service) CallService(ctx context.Context, did int64, instance, identifier string, in ServiceCallInput) (ServiceCall, bool, error) {
	if err := requirePermission(ctx, PermServiceCall); err != nil {
		return ServiceCall{}, false, err
	}
	if err := s.requireRuntime(); err != nil {
		return ServiceCall{}, false, err
	}
	unlock, err := s.lockDeviceOperation(ctx, did)
	if err != nil {
		return ServiceCall{}, false, err
	}
	defer unlock()
	p := access.Point{ModuleInstance: strings.TrimSpace(instance), Category: access.Services, Identifier: strings.TrimSpace(identifier)}
	in.RequestNo = strings.TrimSpace(in.RequestNo)
	if in.RequestNo == "" || utf8.RuneCountInString(in.RequestNo) > 128 {
		return ServiceCall{}, false, newError(CodeInvalidRequest, "requestNo must contain 1 to 128 characters")
	}
	timeout := defaultServiceTimeoutMs
	if in.TimeoutMs != nil {
		timeout = *in.TimeoutMs
		if timeout < 1 || timeout > maxServiceTimeoutMs {
			return ServiceCall{}, false, newError(CodeInvalidRequest, "timeoutMs must be between 1 and %d", maxServiceTimeoutMs)
		}
	}
	b, err := s.bindDevice(ctx, did)
	if err != nil {
		return ServiceCall{}, false, err
	}
	proposed := ServiceCall{TenantID: b.target.TenantID, Did: did, RootDid: b.target.RootDID, AdapterCode: b.device.AdapterCode, RequestNo: in.RequestNo, ModuleInstance: p.ModuleInstance, Identifier: p.Identifier, Input: paramsOrEmpty(in.Input), TimeoutMs: timeout}
	existing, err := s.runtime.FindCall(ctx, in.RequestNo)
	if err == nil {
		result, err := s.replayCall(ctx, proposed, existing)
		return result, false, err
	}
	if errorCodeOf(err) != CodeNotFound {
		return ServiceCall{}, false, err
	}
	def, ok := b.functions[p]
	if !ok {
		return ServiceCall{}, false, newError(CodeUnknownService, "unknown service %s.%s", instance, identifier)
	}
	if !b.serviceSupported(p) {
		return ServiceCall{}, false, newError(CodeUnsupported, "service %s.%s: %s", instance, identifier, b.unavailableReason())
	}
	if err := controlError(b.controlReason(ctx, PermServiceCall)); err != nil {
		return ServiceCall{}, false, err
	}
	if err := validateRefParams(b.model, def.fn.Input, proposed.Input); err != nil {
		return ServiceCall{}, false, err
	}
	proposed.CallType = def.fn.CallType
	proposed.outputModel = []byte("null")
	if len(def.fn.Output) > 0 {
		data, err := b.model.ExportModel(b.product.ModelID, b.product.ModelID)
		if err != nil {
			return ServiceCall{}, false, fmt.Errorf("capture output schema: %w", err)
		}
		proposed.outputModel = data
	}
	call, created, err := s.runtime.CreateCall(ctx, proposed)
	if err != nil {
		return ServiceCall{}, false, err
	}
	if !created {
		result, err := s.replayCall(ctx, proposed, call)
		return result, false, err
	}
	call, err = s.runtime.MarkCallSent(ctx, did, call.ID)
	if err != nil {
		return ServiceCall{}, true, err
	}
	if call.Status != callSent {
		return s.decorateCall(ctx, call), true, nil
	}
	executeCtx, cancel := context.WithDeadline(ctx, call.StartedAt.Add(time.Duration(call.TimeoutMs)*time.Millisecond))
	result, execErr := b.adapter.Execute(executeCtx, access.ServiceRequest{Target: b.target, Point: p, RequestNo: call.RequestNo, Input: call.Input})
	cancel()
	persistCtx, persistCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer persistCancel()
	if execErr != nil {
		slog.WarnContext(persistCtx, "service send produced no authoritative receipt", "tenant", call.TenantID, "did", did, "call", call.ID, "error", execErr)
		call, err = s.runtime.MarkCallUnavailable(persistCtx, did, call.ID)
	} else {
		call, err = s.persistCallResult(persistCtx, b, call, result)
	}
	return s.decorateCall(ctx, call), true, err
}

func (s *Service) replayCall(ctx context.Context, proposed, existing ServiceCall) (ServiceCall, error) {
	if existing.Did != proposed.Did || existing.RootDid != proposed.RootDid || existing.AdapterCode != proposed.AdapterCode || existing.ModuleInstance != proposed.ModuleInstance || existing.Identifier != proposed.Identifier || existing.TimeoutMs != proposed.TimeoutMs || !sameJSON(existing.Input, proposed.Input) {
		return ServiceCall{}, newError(CodeConflict, "requestNo is already used for another request")
	}
	call, err := s.runtime.GetCall(ctx, existing.Did, existing.ID)
	return s.decorateCall(ctx, call), err
}

func callFinished(status string) bool {
	return status == access.StatusSuccess || status == access.StatusFailed
}

func matchesReceipt(c ServiceCall, r access.Receipt) bool {
	target := access.Target{TenantID: c.TenantID, DID: c.Did, RootDID: c.RootDid}
	return sameTarget(target, r.Target) && r.RequestNo == c.RequestNo && r.CorrelationID != "" && utf8.RuneCountInString(r.CorrelationID) <= 128 &&
		(c.CorrelationID == "" || c.CorrelationID == r.CorrelationID)
}

func (s *Service) persistCallResult(ctx context.Context, b boundDevice, call ServiceCall, result access.ServiceResult) (ServiceCall, error) {
	r := result.Receipt
	if !matchesReceipt(call, r) || (r.Status != access.StatusAccepted && !callFinished(r.Status)) {
		slog.WarnContext(ctx, "unrecognized service receipt", "tenant", call.TenantID, "did", call.Did, "call", call.ID)
		return ServiceCall{}, newError(CodeConflict, "receipt does not match service call")
	}
	if r.Status == access.StatusAccepted && call.CallType == "sync" {
		slog.WarnContext(ctx, "synchronous service returned no final result", "tenant", call.TenantID, "did", call.Did, "call", call.ID)
		return s.runtime.MarkCallUnavailable(ctx, call.Did, call.ID)
	}
	if r.Status == access.StatusSuccess || len(r.Result) > 0 {
		if err := validateCallOutput(call, r.Result); err != nil {
			return ServiceCall{}, newError(CodeInvalidValue, "invalid service result: %v", err)
		}
	}
	if r.Status == access.StatusFailed && r.ReasonCode == "" {
		r.ReasonCode = "device_failed"
	}
	if len(result.Report.Samples)+len(result.Report.Events) > 0 {
		if _, err := s.applyReport(ctx, b, result.Report, nil); err != nil {
			return ServiceCall{}, err
		}
	}
	updated, err := s.runtime.RecordReceipt(ctx, call, r, result.Diagnostic, time.Now().UTC())
	if err != nil {
		return ServiceCall{}, err
	}
	if callFinished(updated.Status) {
		b.adapter.Acknowledge(r.CallRef)
	}
	return updated, nil
}

func validateCallOutput(call ServiceCall, values map[string]any) error {
	if bytes.Equal(call.outputModel, []byte("null")) {
		if len(values) > 0 {
			return errors.New("service declares no output")
		}
		return nil
	}
	registry, err := thingmodel.LoadSnapshot(call.outputModel)
	if err != nil {
		return fmt.Errorf("load service output schema: %w", err)
	}
	module, _, _ := strings.Cut(call.ModuleInstance, ":")
	fn, category, ok := registry.Function(module + "." + call.Identifier)
	if !ok || category != "service" {
		return errors.New("service is absent from the saved output schema")
	}
	return validateRefParams(registry, fn.Output, values)
}

func (s *Service) decorateCall(ctx context.Context, call ServiceCall) ServiceCall {
	_, adapterAvailable := s.adapters.Lookup(call.AdapterCode)
	call.RefreshAllowed = adapterAvailable && !callFinished(call.Status) && call.SentAt != nil && requirePermission(ctx, PermServiceCall) == nil
	return call
}

func (s *Service) GetServiceCall(ctx context.Context, did, id int64) (ServiceCall, error) {
	if err := requirePermission(ctx, PermRead); err != nil {
		return ServiceCall{}, err
	}
	if _, err := s.store.GetDevice(ctx, did); err != nil {
		return ServiceCall{}, err
	}
	if err := s.requireRuntime(); err != nil {
		return ServiceCall{}, err
	}
	call, err := s.runtime.GetCall(ctx, did, id)
	return s.decorateCall(ctx, call), err
}

func (s *Service) ListServiceCalls(ctx context.Context, did int64, limit int) ([]ServiceCall, error) {
	if err := requirePermission(ctx, PermRead); err != nil {
		return nil, err
	}
	if _, err := s.store.GetDevice(ctx, did); err != nil {
		return nil, err
	}
	if err := s.requireRuntime(); err != nil {
		return nil, err
	}
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 200 {
		return nil, newError(CodeInvalidRequest, "limit must be between 1 and 200")
	}
	rows, err := s.runtime.ListServiceCalls(ctx, did, limit)
	for i := range rows {
		rows[i] = s.decorateCall(ctx, rows[i])
	}
	return rows, err
}

func (s *Service) RefreshServiceCall(ctx context.Context, did, id int64) (ServiceCall, error) {
	if err := requirePermission(ctx, PermServiceCall); err != nil {
		return ServiceCall{}, err
	}
	if err := s.requireRuntime(); err != nil {
		return ServiceCall{}, err
	}
	unlock, err := s.lockDeviceOperation(ctx, did)
	if err != nil {
		return ServiceCall{}, err
	}
	defer unlock()
	b, err := s.bindDevice(ctx, did)
	if err != nil {
		return ServiceCall{}, err
	}
	call, err := s.runtime.GetCall(ctx, did, id)
	if err != nil {
		return ServiceCall{}, err
	}
	if callFinished(call.Status) || call.SentAt == nil {
		return s.decorateCall(ctx, call), nil
	}
	if b.adapter == nil {
		return ServiceCall{}, newError(CodeUnsupported, "adapter_unavailable")
	}
	if call.AdapterCode != b.adapter.Info().Code || call.RootDid != b.target.RootDID {
		return ServiceCall{}, newError(CodeConflict, "call target binding changed")
	}
	result, err := b.adapter.RefreshCall(ctx, access.CallRef{Target: b.target, RequestNo: call.RequestNo, CorrelationID: call.CorrelationID})
	if errors.Is(err, access.ErrResultUnavailable) {
		call, err = s.runtime.MarkCallUnavailable(ctx, did, id)
		return s.decorateCall(ctx, call), err
	}
	if err != nil {
		return ServiceCall{}, fmt.Errorf("refresh service call: %w", err)
	}
	call, err = s.persistCallResult(ctx, b, call, result)
	return s.decorateCall(ctx, call), err
}

func validateRefParams(reg *thingmodel.Registry, refs []thingmodel.ParamRef, values map[string]any) error {
	allowed := make(map[string]bool, len(refs))
	for _, ref := range refs {
		allowed[ref.Ref] = true
		v, ok := values[ref.Ref]
		if !ok {
			if ref.Required {
				return newError(CodeInvalidRequest, "missing required param %q", ref.Ref)
			}
			continue
		}
		if err := reg.ValidateFieldValue(ref.Ref, v); err != nil {
			return newError(CodeInvalidValue, "param %s: %v", ref.Ref, err)
		}
	}
	for key := range values {
		if !allowed[key] {
			return newError(CodeInvalidRequest, "unknown param %q", key)
		}
	}
	return nil
}

func paramsOrEmpty(values map[string]any) map[string]any {
	if values == nil {
		return map[string]any{}
	}
	return values
}

func errorCodeOf(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func decodeJSONNumbers(data []byte, dest any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(dest)
}

func sameJSON(a, b any) bool {
	left, err := json.Marshal(a)
	if err != nil {
		return false
	}
	right, err := json.Marshal(b)
	if err != nil {
		return false
	}
	if bytes.Equal(left, right) {
		return true
	}
	var x, y any
	if decodeJSONNumbers(left, &x) != nil || decodeJSONNumbers(right, &y) != nil {
		return false
	}
	return equalJSONValue(x, y)
}

// Compare numeric JSON values by value, preserving the full integer precision.
func equalJSONValue(a, b any) bool {
	switch x := a.(type) {
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		if x == y {
			return true
		}
		lm, le := decimalParts(x)
		rm, re := decimalParts(y)
		return lm != "" && lm == rm && le == re
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for key, value := range x {
			other, ok := y[key]
			if !ok || !equalJSONValue(value, other) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i, value := range x {
			if !equalJSONValue(value, y[i]) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(a, b)
	}
}

// decimalParts strips fractional/trailing zeroes without expanding exponent notation.
func decimalParts(n json.Number) (string, int) {
	digits, exponent, _ := strings.Cut(strings.ToLower(string(n)), "e")
	power := 0
	if exponent != "" {
		parsed, err := strconv.ParseInt(exponent, 10, 32)
		if err != nil {
			return "", 0
		}
		power = int(parsed)
	}
	unsigned := strings.TrimPrefix(digits, "-")
	whole, fraction, _ := strings.Cut(unsigned, ".")
	coefficient := strings.TrimLeft(whole+fraction, "0")
	if coefficient == "" {
		return "0", 0
	}
	significant := strings.TrimRight(coefficient, "0")
	if strings.HasPrefix(digits, "-") {
		significant = "-" + significant
	}
	trailing := len(coefficient) - len(strings.TrimPrefix(significant, "-"))
	return significant, power - len(fraction) + trailing
}
