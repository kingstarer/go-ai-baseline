package iot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"go-ai-baseline/internal/access"
	"go-ai-baseline/internal/thingmodel"
)

type DeviceTreeNode struct {
	Device
	Children []*DeviceTreeNode `json:"children"`
}

func (s *Service) DeviceTree(ctx context.Context) ([]*DeviceTreeNode, error) {
	devices, err := s.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	nodes := make(map[int64]*DeviceTreeNode, len(devices))
	for _, d := range devices {
		nodes[d.ID] = &DeviceTreeNode{Device: d, Children: []*DeviceTreeNode{}}
	}
	roots := []*DeviceTreeNode{}
	for _, d := range devices {
		node := nodes[d.ID]
		if d.ParentID == nil {
			roots = append(roots, node)
			continue
		}
		parent, ok := nodes[*d.ParentID]
		if !ok {
			return nil, fmt.Errorf("device %d references an unavailable parent", d.ID)
		}
		parent.Children = append(parent.Children, node)
	}
	return roots, nil
}

type CapabilityValue struct {
	ModuleInstance string `json:"moduleInstance"`
	Identifier     string `json:"identifier"`
	Category       string `json:"category"`
	Supported      bool   `json:"supported"`
	Allowed        bool   `json:"allowed"`
	Reason         string `json:"reason"`
}

type boundDevice struct {
	device, root Device
	product      Product
	model        *thingmodel.Registry
	adapter      access.Adapter
	target       access.Target
	functions    map[access.Point]pointDefinition
	order        []access.Point
}

type pointDefinition struct {
	moduleID   string
	fn         thingmodel.Function
	capability access.Capability
}

func (s *Service) loadDeviceModel(ctx context.Context, did int64) (Device, Product, *thingmodel.Registry, error) {
	dev, err := s.store.GetDevice(ctx, did)
	if err != nil {
		return Device{}, Product{}, nil, err
	}
	product, err := s.store.GetProduct(ctx, dev.ProductID)
	if err != nil {
		return Device{}, Product{}, nil, err
	}
	model, err := s.registryForProduct(ctx, product.ID)
	if err != nil {
		return Device{}, Product{}, nil, err
	}
	return dev, product, model, nil
}

func targetFor(dev Device, tenant int64) access.Target {
	return access.Target{TenantID: tenant, DID: dev.ID, RootDID: dev.RootID}
}

func (s *Service) bindDevice(ctx context.Context, did int64) (boundDevice, error) {
	s.modelEditMu.RLock()
	defer s.modelEditMu.RUnlock()
	return s.bindDeviceModel(ctx, did)
}

func (s *Service) bindDeviceModel(ctx context.Context, did int64) (boundDevice, error) {
	dev, product, model, err := s.loadDeviceModel(ctx, did)
	if err != nil {
		return boundDevice{}, err
	}
	root := dev
	if dev.RootID != dev.ID {
		root, err = s.store.GetDevice(ctx, dev.RootID)
		if err != nil {
			return boundDevice{}, err
		}
	}
	if root.AdapterCode != dev.AdapterCode {
		return boundDevice{}, fmt.Errorf("device %d and its root have different adapters", dev.ID)
	}
	adapter, _ := s.adapters.Lookup(root.AdapterCode)
	detail, err := detailFromRegistry(model, product)
	if err != nil {
		return boundDevice{}, err
	}
	bound := boundDevice{device: dev, root: root, product: product, model: model, adapter: adapter, target: targetFor(dev, TenantIDFromContext(ctx)), functions: make(map[access.Point]pointDefinition)}
	byPoint := map[access.Point]access.Capability{}
	if adapter != nil {
		for _, capability := range adapter.Capabilities() {
			byPoint[access.Point{ModuleInstance: capability.ModuleID, Category: capability.Category, Identifier: capability.Identifier}] = capability
		}
	}
	for _, module := range detail.Modules {
		for _, instance := range module.ExpandedInstances {
			for _, group := range []struct {
				category  string
				functions []thingmodel.Function
			}{
				{access.Properties, module.Properties}, {access.Telemetry, module.Telemetry}, {access.Services, module.Services}, {access.Events, module.Events},
			} {
				for _, fn := range group.functions {
					capability := byPoint[access.Point{ModuleInstance: module.ModuleID, Category: group.category, Identifier: fn.Identifier}]
					p := access.Point{ModuleInstance: instance, Category: group.category, Identifier: fn.Identifier}
					bound.order = append(bound.order, p)
					bound.functions[p] = pointDefinition{moduleID: module.ModuleID, fn: fn, capability: capability}
					if capability.Report || capability.Read || capability.Write || capability.Execute {
						bound.target.Points = append(bound.target.Points, p)
					}
				}
			}
		}
	}
	return bound, nil
}

const (
	deviceCategory = "device"
	refreshAction  = "refresh"
	simulateAction = "simulate"
	syncAction     = "sync_desired"
)

func (b boundDevice) unavailableReason() string {
	if b.adapter == nil && b.device.AdapterCode != access.ManualCode {
		return "adapter_unavailable"
	}
	return "unsupported"
}

func (b boundDevice) controlReason(ctx context.Context, permission string) string {
	if requirePermission(ctx, permission) != nil {
		return "forbidden"
	}
	if b.device.LifecycleState != LifecycleEnabled {
		return "device_disabled"
	}
	if b.root.LifecycleState != LifecycleEnabled {
		return "root_disabled"
	}
	return ""
}

func (b boundDevice) serviceSupported(p access.Point) bool {
	cap := b.functions[p].capability
	return cap.Execute && (b.functions[p].fn.CallType != "async" || cap.Feedback)
}

func (b boundDevice) writeSupported(p access.Point) bool {
	def, ok := b.functions[p]
	return ok && def.fn.AccessMode == thingmodel.AccessModeReadWrite && def.fn.WriteMode == thingmodel.WriteModeDesired && def.capability.Write
}

func (b boundDevice) deviceSupported(action string) bool {
	if action == simulateAction {
		return b.adapter != nil && b.adapter.Info().Simulation
	}
	for _, p := range b.target.Points {
		switch action {
		case refreshAction:
			if (p.Category == access.Telemetry || p.Category == access.Properties) && b.functions[p].capability.Read {
				return true
			}
		case syncAction:
			if p.Category == access.Properties && b.writeSupported(p) {
				return true
			}
		}
	}
	return false
}

func (b boundDevice) forDeviceAction(ctx context.Context, action, permission string) error {
	if !b.deviceSupported(action) {
		return newError(CodeUnsupported, "%s: %s", action, b.unavailableReason())
	}
	return controlError(b.controlReason(ctx, permission))
}

func controlError(reason string) error {
	if reason == "forbidden" {
		return newError(CodeForbidden, "device operation is forbidden")
	}
	if reason != "" {
		return newError(CodeConflict, "%s", reason)
	}
	return nil
}

func (b boundDevice) pointCapability(ctx context.Context, p access.Point) CapabilityValue {
	def := b.functions[p]
	supported := false
	reason := ""
	switch p.Category {
	case access.Properties:
		supported = def.fn.ValueSource != thingmodel.ValueSourceDeviceReport || def.capability.Read || def.capability.Report || def.capability.Write
		switch {
		case def.fn.AccessMode != thingmodel.AccessModeReadWrite:
			reason = "read_only"
		case !b.writeSupported(p):
			reason = b.unavailableReason()
		default:
			reason = b.controlReason(ctx, PermServiceCall)
		}
	case access.Telemetry:
		supported = b.device.AdapterCode == access.ManualCode || def.capability.Report || def.capability.Read
		if b.device.AdapterCode == access.ManualCode {
			reason = b.controlReason(ctx, PermWrite)
		} else if !supported {
			reason = b.unavailableReason()
		}
	case access.Services:
		supported = b.serviceSupported(p)
		if supported {
			reason = b.controlReason(ctx, PermServiceCall)
		} else {
			reason = b.unavailableReason()
		}
	case access.Events:
		supported = def.capability.Report || (p.ModuleInstance == "device" && p.Identifier == "online_changed")
		if !supported {
			reason = b.unavailableReason()
		}
	}
	return CapabilityValue{ModuleInstance: p.ModuleInstance, Category: p.Category, Identifier: p.Identifier, Supported: supported, Allowed: supported && reason == "", Reason: reason}
}

func (s *Service) DeviceAttributes(ctx context.Context, did int64) ([]AttributeValue, []CapabilityValue, error) {
	if err := requirePermission(ctx, PermRead); err != nil {
		return nil, nil, err
	}
	b, err := s.bindDevice(ctx, did)
	if err != nil {
		return nil, nil, err
	}
	var latest []TelemetryValue
	if s.runtime != nil {
		latest, err = s.runtime.ListReported(ctx, did)
	} else {
		latest, err = s.store.ListLatestTelemetry(ctx, did)
	}
	if err != nil {
		return nil, nil, err
	}
	byPoint := make(map[access.Point]TelemetryValue, len(latest))
	for _, v := range latest {
		byPoint[access.Point{ModuleInstance: v.ModuleInstance, Category: v.Category, Identifier: v.Identifier}] = v
	}
	attributes := []AttributeValue{}
	capabilities := make([]CapabilityValue, 0, len(b.order)+3)
	for _, p := range b.order {
		capabilities = append(capabilities, b.pointCapability(ctx, p))
		if p.Category != access.Properties && p.Category != access.Telemetry {
			continue
		}
		def := b.functions[p]
		fn := def.fn
		item := AttributeValue{ModuleInstance: p.ModuleInstance, Module: def.moduleID, Identifier: p.Identifier, Category: p.Category, ValueSource: fn.ValueSource, AccessMode: fn.AccessMode, DataType: fn.DataType, Unit: fn.Unit, Name: fn.Name}
		if fn.History != nil {
			mode := fn.History.EffectiveMode()
			item.HistoryMode, item.HistoryIntervalSeconds = &mode, fn.History.IntervalSeconds
		}
		switch fn.ValueSource {
		case thingmodel.ValueSourceDeviceRegistry:
			item.Value = registryValue(b.device, b.product, p.Identifier)
		case thingmodel.ValueSourceProductParams:
			item.Value = b.product.Params[fn.ParamKey]
		default:
			if row, ok := byPoint[p]; ok {
				item.Value, item.ObservedAt, item.ReceivedAt = row.Value, &row.ObservedAt, &row.ReceivedAt
				item.Source, item.Reporter = row.Source, row.Reporter
			}
		}
		attributes = append(attributes, item)
	}
	for _, action := range []string{refreshAction, simulateAction, syncAction} {
		perm := PermServiceCall
		if action == simulateAction {
			perm = PermWrite
		}
		supported := b.deviceSupported(action)
		reason := b.unavailableReason()
		if supported {
			reason = b.controlReason(ctx, perm)
		}
		capabilities = append(capabilities, CapabilityValue{Category: deviceCategory, Identifier: action, Supported: supported, Allowed: supported && reason == "", Reason: reason})
	}
	return attributes, capabilities, nil
}

func registryValue(dev Device, product Product, identifier string) any {
	switch identifier {
	case "serial_number":
		return dev.SN
	case "product":
		return product.Code
	case "vendor":
		if product.AdapterCode != access.ManualCode {
			return product.AdapterCode
		}
	}
	return nil
}

func (s *Service) requireRuntime() error {
	if s.runtime == nil {
		return errors.New("IoT runtime store is not configured")
	}
	return nil
}

type PropertyInput struct {
	Value           any `json:"value"`
	ExpectedVersion int `json:"expectedVersion"`
}

func (s *Service) SetProperty(ctx context.Context, did int64, instance, identifier string, in PropertyInput) (DesiredValue, error) {
	if err := requirePermission(ctx, PermServiceCall); err != nil {
		return DesiredValue{}, err
	}
	if err := s.requireRuntime(); err != nil {
		return DesiredValue{}, err
	}
	unlock, err := s.lockDeviceOperation(ctx, did)
	if err != nil {
		return DesiredValue{}, err
	}
	defer unlock()
	s.modelEditMu.RLock()
	defer s.modelEditMu.RUnlock()
	b, err := s.bindDeviceModel(ctx, did)
	if err != nil {
		return DesiredValue{}, err
	}
	p := access.Point{ModuleInstance: strings.TrimSpace(instance), Identifier: strings.TrimSpace(identifier), Category: access.Properties}
	def, ok := b.functions[p]
	if !ok {
		return DesiredValue{}, newError(CodeUnknownProperty, "unknown property %s.%s", instance, identifier)
	}
	if def.fn.AccessMode != thingmodel.AccessModeReadWrite || def.fn.WriteMode != thingmodel.WriteModeDesired {
		return DesiredValue{}, newError(CodePropertyNotWritable, "property %s.%s is read-only", instance, identifier)
	}
	if !b.writeSupported(p) {
		return DesiredValue{}, newError(CodeUnsupported, "property %s.%s: %s", instance, identifier, b.unavailableReason())
	}
	if err := controlError(b.controlReason(ctx, PermServiceCall)); err != nil {
		return DesiredValue{}, err
	}
	if in.ExpectedVersion < 0 {
		return DesiredValue{}, newError(CodeInvalidRequest, "expectedVersion must be non-negative")
	}
	if err := b.model.ValidateTelemetryValue(&def.fn, in.Value); err != nil {
		return DesiredValue{}, newError(CodeInvalidValue, "invalid desired value: %v", err)
	}
	return s.runtime.UpsertDesired(ctx, did, p, in.Value, in.ExpectedVersion)
}

func (s *Service) ListDesired(ctx context.Context, did int64) ([]DesiredValue, error) {
	if err := requirePermission(ctx, PermRead); err != nil {
		return nil, err
	}
	s.modelEditMu.RLock()
	defer s.modelEditMu.RUnlock()
	_, p, model, err := s.loadDeviceModel(ctx, did)
	if err != nil {
		return nil, err
	}
	if err := s.requireRuntime(); err != nil {
		return nil, err
	}
	rows, err := s.runtime.ListDesired(ctx, did)
	if err != nil {
		return nil, err
	}
	visible := make([]DesiredValue, 0, len(rows))
	for _, row := range rows {
		if fn, exists := model.LookupProperty(p.ModelID, row.ModuleInstance, row.Identifier, p.Params); exists && fn.WriteMode == thingmodel.WriteModeDesired {
			visible = append(visible, row)
		}
	}
	return visible, nil
}

type Observation struct {
	Outcome    string            `json:"outcome"`
	Updated    int               `json:"updated"`
	Issues     []access.Issue    `json:"issues"`
	Diagnostic access.Diagnostic `json:"diagnostic"`
}

func (s *Service) RefreshDevice(ctx context.Context, did int64) (Observation, error) {
	return s.observe(ctx, did, refreshAction, PermServiceCall, "")
}

func (s *Service) Simulate(ctx context.Context, did int64, scenario string) (Observation, error) {
	return s.observe(ctx, did, simulateAction, PermWrite, access.Scenario(scenario))
}

func (s *Service) SyncDesired(ctx context.Context, did int64) (Observation, error) {
	return s.observe(ctx, did, syncAction, PermServiceCall, "")
}

func (s *Service) observe(ctx context.Context, did int64, action, permission string, scenario access.Scenario) (Observation, error) {
	if err := requirePermission(ctx, permission); err != nil {
		return Observation{}, err
	}
	if err := s.requireRuntime(); err != nil {
		return Observation{}, err
	}
	unlock, err := s.lockDeviceOperation(ctx, did)
	if err != nil {
		return Observation{}, err
	}
	defer unlock()
	b, err := s.bindDevice(ctx, did)
	if err != nil {
		return Observation{}, err
	}
	if err := b.forDeviceAction(ctx, action, permission); err != nil {
		return Observation{}, err
	}
	var report access.Report
	var desired []access.DesiredValue
	switch action {
	case refreshAction:
		report, err = b.adapter.Observe(ctx, b.target)
	case simulateAction:
		report, err = b.adapter.Simulate(ctx, b.target, scenario)
	case syncAction:
		rows, listErr := s.runtime.ListDesired(ctx, did)
		if listErr != nil {
			return Observation{}, listErr
		}
		for _, row := range rows {
			p := access.Point{ModuleInstance: row.ModuleInstance, Identifier: row.Identifier, Category: access.Properties}
			if !b.writeSupported(p) {
				continue
			}
			desired = append(desired, access.DesiredValue{Point: p, Value: row.Value, Version: row.DesiredVersion})
		}
		if len(desired) == 0 {
			return Observation{Outcome: access.ObservationComplete, Issues: []access.Issue{}, Diagnostic: b.adapter.Diagnostic(b.target)}, nil
		}
		report, err = b.adapter.SyncDesired(ctx, b.target, desired)
	}
	if errors.Is(err, access.ErrUnsupported) {
		return Observation{}, newError(CodeUnsupported, "adapter does not support %s", action)
	}
	if errors.Is(err, access.ErrInvalidInput) {
		return Observation{}, newError(CodeInvalidRequest, "invalid adapter input: %v", err)
	}
	if errors.Is(err, access.ErrResultUnavailable) {
		report = access.Report{Target: b.target, Outcome: access.ObservationUnknown, Issues: []access.Issue{{ReasonCode: "result_unavailable"}}}
		err = nil
	}
	if err != nil {
		slog.WarnContext(ctx, "device observation failed", "tenant", b.target.TenantID, "did", did, "operation", action, "error", err)
		report = access.Report{Target: b.target, Outcome: access.ObservationUnknown, Issues: []access.Issue{{ReasonCode: "adapter_error"}}}
	}
	observation, err := s.applyReport(ctx, b, report, desired)
	observation.Diagnostic = b.adapter.Diagnostic(b.target)
	return observation, err
}

func sameTarget(a, b access.Target) bool {
	return a.TenantID == b.TenantID && a.DID == b.DID && a.RootDID == b.RootDID
}

func (s *Service) applyReport(ctx context.Context, b boundDevice, report access.Report, desired []access.DesiredValue) (Observation, error) {
	if !sameTarget(b.target, report.Target) {
		return Observation{}, newError(CodeConflict, "report identity mismatch")
	}
	// Apply the active snapshot in case it changed while an adapter was in flight.
	s.modelEditMu.RLock()
	defer s.modelEditMu.RUnlock()
	product, err := s.store.GetProduct(ctx, b.device.ProductID)
	if err != nil {
		return Observation{}, err
	}
	model, err := s.registryForProduct(ctx, product.ID)
	if err != nil {
		return Observation{}, err
	}
	b.product, b.model = product, model
	received := time.Now().UTC().Truncate(time.Microsecond)
	observation := Observation{Outcome: report.Outcome, Issues: append([]access.Issue{}, report.Issues...)}
	if observation.Outcome == "" {
		observation.Outcome = access.ObservationComplete
	}
	samples := make([]TelemetrySample, 0, len(report.Samples))
	events := make([]DeviceEvent, 0, len(report.Events))
	confirmed := map[access.Point]bool{}
	for _, raw := range report.Samples {
		def, ok := b.functions[raw.Point]
		if !ok || !(def.capability.Report || def.capability.Read || b.writeSupported(raw.Point)) || !validReportSource(raw.Source, raw.Reporter) ||
			(raw.Category != access.Telemetry && (raw.Category != access.Properties || def.fn.ValueSource != thingmodel.ValueSourceDeviceReport)) {
			observation.addIssue(raw.Point, "unexpected_sample")
			continue
		}
		fn, allowed := activeFunction(b.model, b.product, raw.Point)
		if !allowed {
			observation.addIssue(raw.Point, "unexpected_sample")
			continue
		}
		sample, err := buildSample(TelemetryInput{ModuleInstance: raw.ModuleInstance, Identifier: raw.Identifier, Value: raw.Value}, fn, b.model)
		if err != nil {
			observation.addIssue(raw.Point, "invalid_value")
			continue
		}
		sample.Category, sample.Source, sample.Reporter = raw.Category, raw.Source, raw.Reporter
		sample.ObservedAt, sample.ReceivedAt = reportTimes(raw.ObservedAt, raw.ReceivedAt, received)
		if sample.ObservedAt.After(sample.ReceivedAt) {
			observation.addIssue(raw.Point, "invalid_observed_at")
			continue
		}
		if raw.Category == access.Telemetry {
			sample.History = historyPolicy(fn)
			sample.OnlineEvent = onlineEvent(b.model, b.product, raw.Point, sample, raw.OnlineReason)
		} else if raw.AppliedVersion != nil && b.writeSupported(raw.Point) && *raw.AppliedVersion > 0 {
			sample.AppliedVersion = raw.AppliedVersion
			confirmed[raw.Point] = true
		}
		samples = append(samples, sample)
	}
	for _, raw := range report.Events {
		def, ok := b.functions[raw.Point]
		fn, active := activeFunction(b.model, b.product, raw.Point)
		if !ok || !active || !def.capability.Report || raw.Category != access.Events || raw.Identifier == "online_changed" || raw.Key == "" || len(raw.Key) > 300 ||
			!validReportSource(raw.Source, raw.Reporter) || validateRefParams(b.model, fn.Params, raw.Params) != nil {
			observation.addIssue(raw.Point, "invalid_event")
			continue
		}
		observed, accepted := reportTimes(raw.ObservedAt, raw.ReceivedAt, received)
		if observed.After(accepted) {
			observation.addIssue(raw.Point, "invalid_observed_at")
			continue
		}
		events = append(events, DeviceEvent{Key: fmt.Sprintf("device:%d:%s", raw.Reporter, raw.Key), ModuleInstance: raw.ModuleInstance, Identifier: raw.Identifier, EventType: fn.Type, Params: paramsOrEmpty(raw.Params), Source: raw.Source, Reporter: raw.Reporter, ObservedAt: observed, ReceivedAt: accepted})
	}
	failures := make([]syncFailure, 0, len(desired))
	for _, row := range desired {
		if confirmed[row.Point] {
			continue
		}
		reason := "no_readback"
		for _, issue := range observation.Issues {
			if issue.ModuleInstance == "" || (issue.ModuleInstance == row.ModuleInstance && issue.Identifier == row.Identifier) {
				reason = issue.ReasonCode
				break
			}
		}
		failures = append(failures, syncFailure{point: row.Point, version: row.Version, reason: reason})
	}
	if len(samples)+len(events)+len(failures) == 0 {
		return observation, nil
	}
	updated, history, err := s.runtime.SaveReport(ctx, b.target, samples, events, failures)
	if err != nil {
		return Observation{}, err
	}
	s.history.enqueue(history)
	observation.Updated = updated
	return observation, nil
}

func activeFunction(model *thingmodel.Registry, product Product, p access.Point) (*thingmodel.Function, bool) {
	switch p.Category {
	case access.Telemetry:
		return model.LookupTelemetry(product.ModelID, p.ModuleInstance, p.Identifier, product.Params)
	case access.Properties:
		return model.LookupProperty(product.ModelID, p.ModuleInstance, p.Identifier, product.Params)
	case access.Events:
		return model.LookupEvent(product.ModelID, p.ModuleInstance, p.Identifier, product.Params)
	default:
		return nil, false
	}
}

func (o *Observation) addIssue(point access.Point, reason string) {
	o.Issues = append(o.Issues, access.Issue{ModuleInstance: point.ModuleInstance, Category: point.Category, Identifier: point.Identifier, ReasonCode: reason})
	if o.Outcome == access.ObservationComplete {
		o.Outcome = access.ObservationPartial
	}
}

func validReportSource(source, reporter int16) bool {
	return (source == access.SourcePush || source == access.SourceQuery || source == access.SourceCommandReadback) &&
		(reporter == access.ReporterDevice || reporter == access.ReporterPlatform)
}

func reportTimes(observed, received, fallback time.Time) (time.Time, time.Time) {
	if received.IsZero() {
		received = fallback
	}
	if observed.IsZero() {
		observed = received
	}
	return observed.UTC().Truncate(time.Microsecond), received.UTC().Truncate(time.Microsecond)
}

func onlineEvent(model *thingmodel.Registry, product Product, point access.Point, sample TelemetrySample, reason int64) *DeviceEvent {
	if point.ModuleInstance != "device" || point.Identifier != "online" || sample.Bool == nil {
		return nil
	}
	fn, ok := model.LookupEvent(product.ModelID, point.ModuleInstance, "online_changed", product.Params)
	if !ok {
		return nil
	}
	if reason == 0 {
		reason = 2
	}
	params := map[string]any{"online": *sample.Bool, "reason": reason}
	if validateRefParams(model, fn.Params, params) != nil {
		return nil
	}
	return &DeviceEvent{ModuleInstance: point.ModuleInstance, Identifier: fn.Identifier, EventType: fn.Type, Params: params, Source: sample.Source, Reporter: access.ReporterPlatform}
}

func (s *Service) QueryEvents(ctx context.Context, did int64, q EventQuery) ([]DeviceEvent, error) {
	if err := requirePermission(ctx, PermRead); err != nil {
		return nil, err
	}
	if _, err := s.store.GetDevice(ctx, did); err != nil {
		return nil, err
	}
	if q.From.IsZero() || q.To.IsZero() || q.From.After(q.To) || q.To.Sub(q.From) > MaxHistorySpan {
		return nil, newError(CodeInvalidRequest, "a valid event time range of at most 31 days is required")
	}
	if err := s.requireRuntime(); err != nil {
		return nil, err
	}
	return s.runtime.QueryEvents(ctx, did, q)
}
