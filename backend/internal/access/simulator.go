package access

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The same in-process transport carries two distinct sets of wire fields.
// This lets the demo compare protocols with identical device and IoT entry points.
type simProtocol struct {
	info            Info
	portField       string
	brightnessField string
	brightnessUnit  string
	maxBrightness   int
	portBase        int
	intervalField   string
	intervalUnit    string
	unitsPerSecond  int
	deferred        bool
	onlineList      bool
	supportsReboot  bool
	supportsConfig  bool
}

func NewSimA() Adapter {
	return newSimulator(simProtocol{
		info:      Info{Code: SimACode, Name: "模拟厂家 A", Simulation: true},
		portField: "port", brightnessField: "brightness", brightnessUnit: "%", maxBrightness: 100, portBase: 1,
		intervalField: "interval_s", intervalUnit: "s", unitsPerSecond: 1, supportsReboot: true, supportsConfig: true,
	})
}

func NewSimB() Adapter {
	return newSimulator(simProtocol{
		info:      Info{Code: SimBCode, Name: "模拟厂家 B", Simulation: true},
		portField: "channel", brightnessField: "light_level", brightnessUnit: "level", maxBrightness: 255, portBase: 0,
		intervalField: "interval_ms", intervalUnit: "ms", unitsPerSecond: 1000, deferred: true, onlineList: true, supportsConfig: true,
	})
}

type simTarget struct{ tenant, root, device int64 }

func targetKey(target Target) simTarget {
	return simTarget{tenant: target.TenantID, root: target.RootDID, device: target.DID}
}

type simCall struct {
	result     ServiceResult
	acceptedAt time.Time
	hold       bool
	delay      bool
}

type configState struct {
	raw, version int
	reportedAt   time.Time
}

type simDevice struct {
	brightness          map[int]int
	configs             map[string]configState
	previousConfig      map[string]configState
	calls               map[string]*simCall
	queue               []string
	serviceScenario     Scenario
	online              bool
	removed             bool
	lastTime            time.Time
	lastReport          Report
	latestObservation   Report
	previousObservation Report
	sequence            int
	diagnostic          Diagnostic
}

type simulator struct {
	mu           sync.Mutex
	protocol     simProtocol
	capabilities []Capability
	devices      map[simTarget]*simDevice
}

func newSimulator(protocol simProtocol) *simulator {
	capabilities := []Capability{
		{ModuleID: "device", Category: Properties, Identifier: "hardware_version", Read: protocol.onlineList, Report: true},
		{ModuleID: "device", Category: Properties, Identifier: "mac_address", Read: protocol.onlineList, Report: true},
		{ModuleID: "device", Category: Telemetry, Identifier: "online", Read: protocol.onlineList, Report: true},
		{ModuleID: "device", Category: Telemetry, Identifier: "firmware_version", Read: protocol.onlineList, Report: true},
		{ModuleID: "device", Category: Events, Identifier: "device_error", Report: true},
		{ModuleID: "env_sensor", Category: Properties, Identifier: "sample_interval", Read: protocol.onlineList, Write: protocol.supportsConfig, Report: true},
		{ModuleID: "env_sensor", Category: Telemetry, Identifier: "temperature", Read: protocol.onlineList, Report: true},
		{ModuleID: "env_sensor", Category: Telemetry, Identifier: "humidity", Read: protocol.onlineList, Report: true},
		{ModuleID: "env_sensor", Category: Telemetry, Identifier: "illuminance", Read: protocol.onlineList, Report: true},
		{ModuleID: "output", Category: Telemetry, Identifier: "brightness", Read: protocol.onlineList, Report: true},
		{ModuleID: "output", Category: Services, Identifier: "set_brightness", Execute: true, Feedback: true},
	}
	if protocol.supportsReboot {
		capabilities = append(capabilities,
			Capability{ModuleID: "device", Category: Services, Identifier: "reboot", Execute: true, Feedback: true},
			Capability{ModuleID: "device", Category: Events, Identifier: "device_started", Report: true})
	}
	return &simulator{protocol: protocol, capabilities: capabilities, devices: make(map[simTarget]*simDevice)}
}

func (s *simulator) Info() Info                 { return s.protocol.info }
func (s *simulator) Capabilities() []Capability { return append([]Capability(nil), s.capabilities...) }

func (s *simulator) matches(point Point, target Target) bool {
	for _, selected := range target.Points {
		if selected == point {
			return true
		}
	}
	return false
}

func (s *simulator) forDevice(target Target) *simDevice {
	key := targetKey(target)
	device := s.devices[key]
	if device == nil {
		device = &simDevice{
			online: true, calls: make(map[string]*simCall), brightness: make(map[int]int),
			configs: make(map[string]configState), previousConfig: make(map[string]configState),
		}
		s.devices[key] = device
	}
	return device
}

func checkTarget(ctx context.Context, target Target) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if target.TenantID <= 0 || target.DID <= 0 || target.RootDID <= 0 {
		return ErrInvalidInput
	}
	return nil
}

func outputIndex(instance string) (int, bool) {
	suffix, ok := strings.CutPrefix(instance, "output:")
	if !ok {
		return 0, false
	}
	index, err := strconv.Atoi(suffix)
	return index, err == nil && index > 0 && strconv.Itoa(index) == suffix
}

func number(value any) (float64, bool) {
	var n float64
	switch value := value.(type) {
	case json.Number:
		parsed, err := value.Float64()
		if err != nil {
			return 0, false
		}
		n = parsed
	case int:
		n = float64(value)
	case int32:
		n = float64(value)
	case int64:
		n = float64(value)
	case float32:
		n = float64(value)
	case float64:
		n = value
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}

func integer(value any) (int64, bool) {
	switch value := value.(type) {
	case json.Number:
		n, err := value.Int64()
		return n, err == nil
	case int:
		return int64(value), true
	case int32:
		return int64(value), true
	case int64:
		return value, true
	default:
		n, ok := number(value)
		if !ok || n != math.Trunc(n) || n >= float64(math.MaxInt64) || n < float64(math.MinInt64) {
			return 0, false
		}
		return int64(n), true
	}
}

func (p simProtocol) wireService(req ServiceRequest) (map[string]any, error) {
	switch req.Point {
	case Point{ModuleInstance: "device", Category: Services, Identifier: "reboot"}:
		if !p.supportsReboot {
			return nil, ErrUnsupported
		}
		delay, ok := integer(req.Input["reboot_delay"])
		if !ok || delay < 0 {
			return nil, ErrInvalidInput
		}
		return map[string]any{"command": "reboot", "delay_ms": delay}, nil
	}
	if req.Point.Category != Services || req.Point.Identifier != "set_brightness" {
		return nil, ErrUnsupported
	}
	port, validPort := outputIndex(req.Point.ModuleInstance)
	brightness, validBrightness := number(req.Input["brightness"])
	if !validPort || !validBrightness || brightness < 0 || brightness > 100 {
		return nil, ErrInvalidInput
	}
	return map[string]any{
		"command": "set_brightness", p.portField: port - 1 + p.portBase,
		p.brightnessField: int(math.Round(brightness * float64(p.maxBrightness) / 100)),
	}, nil
}

func (s *simulator) Execute(ctx context.Context, req ServiceRequest) (ServiceResult, error) {
	if err := checkTarget(ctx, req.Target); err != nil {
		return ServiceResult{}, err
	}
	if req.RequestNo == "" {
		return ServiceResult{}, ErrInvalidInput
	}
	if !s.matches(req.Point, req.Target) {
		return ServiceResult{}, ErrUnsupported
	}
	raw, err := s.protocol.wireService(req)
	if err != nil {
		return ServiceResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ServiceResult{}, err
	}
	device := s.forDevice(req.Target)
	if _, exists := device.calls[req.RequestNo]; exists {
		return ServiceResult{}, ErrInvalidInput
	}
	device.sequence++
	correlation := fmt.Sprintf("%s-%d", s.Info().Code, device.sequence)
	diagnostic := Diagnostic{
		RequestNo: req.RequestNo, CorrelationID: correlation,
		RawRequest: raw, RawObservation: device.diagnostic.RawObservation, RawResponse: map[string]any{"status": StatusAccepted, "ticket": correlation},
		SendCount: device.diagnostic.SendCount + 1, ExecutionCount: device.diagnostic.ExecutionCount,
		ConfigApplyCount: device.diagnostic.ConfigApplyCount, ReadbackAt: device.diagnostic.ReadbackAt,
	}
	call := &simCall{acceptedAt: time.Now(), result: ServiceResult{
		Receipt:    Receipt{CallRef: CallRef{Target: req.Target, RequestNo: req.RequestNo, CorrelationID: correlation}, Status: StatusAccepted},
		Diagnostic: diagnostic,
	}}
	call.result.Receipt.Target.Points = nil
	device.calls[req.RequestNo] = call
	scenario := device.serviceScenario
	device.serviceScenario = ""
	device.diagnostic = diagnostic
	delay, _ := raw["delay_ms"].(int64)
	switch {
	case scenario == ScenarioReject || !device.online || device.removed:
		call.result.Receipt.Status = StatusFailed
		call.result.Receipt.ReasonCode = "device_rejected"
		call.result.Diagnostic.RawResponse = map[string]any{"status": StatusFailed, "code": "device_rejected"}
		device.diagnostic = call.result.Diagnostic
	case s.protocol.deferred || delay > 0 || len(device.queue) > 0 || scenario == ScenarioAcceptOnly || scenario == ScenarioDelay:
		call.hold = scenario == ScenarioAcceptOnly
		call.delay = scenario == ScenarioDelay
		device.queue = append(device.queue, req.RequestNo)
	default:
		s.complete(device, call, req.Target)
	}
	return cloneResult(call.result), nil
}

// complete is the simulated device's execution of a previously encoded wire command.
func (s *simulator) complete(device *simDevice, call *simCall, target Target) {
	result := &call.result
	raw := result.Diagnostic.RawRequest
	result.Receipt.Status = StatusSuccess
	result.Diagnostic.RawResponse = map[string]any{"status": StatusSuccess, "ticket": result.Receipt.CorrelationID}
	result.Diagnostic.SendCount = device.diagnostic.SendCount
	result.Diagnostic.ExecutionCount = device.diagnostic.ExecutionCount + 1
	result.Diagnostic.ConfigApplyCount = device.diagnostic.ConfigApplyCount
	result.Diagnostic.ReadbackAt = device.diagnostic.ReadbackAt
	result.Diagnostic.RawObservation = device.diagnostic.RawObservation
	if raw["command"] == "reboot" {
		// Simulate the device restarting on its next local action tick.
		device.online = true
		at := device.tick()
		point := Point{ModuleInstance: "device", Category: Events, Identifier: "device_started"}
		if s.matches(point, target) {
			result.Report = Report{Target: target, Outcome: ObservationComplete, Events: []Event{
				{Point: point, Key: fmt.Sprintf("reboot-%d-%s", at.UnixMicro(), result.Receipt.CorrelationID), Params: map[string]any{"boot_reason": int64(2)},
					Source: SourcePush, Reporter: ReporterDevice, ObservedAt: at, ReceivedAt: at},
			}}
		}
	} else {
		port := raw[s.protocol.portField].(int)
		level := raw[s.protocol.brightnessField].(int)
		device.brightness[port] = level
		result.Diagnostic.RawResponse[s.protocol.portField] = port
		result.Diagnostic.RawResponse[s.protocol.brightnessField] = level
		// A sends a push from device state after command execution. B waits for a query.
		if !s.protocol.deferred {
			result.Report = s.observe(device, target, SourcePush, ScenarioNormal)
			result.Diagnostic.ReadbackAt = device.diagnostic.ReadbackAt
			result.Diagnostic.RawObservation = device.diagnostic.RawObservation
		}
	}
	device.diagnostic = result.Diagnostic
}

func (s *simulator) RefreshCall(ctx context.Context, ref CallRef) (ServiceResult, error) {
	if err := checkTarget(ctx, ref.Target); err != nil {
		return ServiceResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return ServiceResult{}, err
	}
	device := s.devices[targetKey(ref.Target)]
	if device == nil {
		return ServiceResult{}, ErrResultUnavailable
	}
	call := device.calls[ref.RequestNo]
	if call == nil || (ref.CorrelationID != "" && call.result.Receipt.CorrelationID != ref.CorrelationID) {
		return ServiceResult{}, ErrResultUnavailable
	}
	if call.result.Receipt.Status != StatusAccepted || !device.online || device.removed {
		return cloneResult(call.result), nil
	}
	// A request for a later result drives the queue forward but never reorders execution.
	for len(device.queue) > 0 {
		requestNo := device.queue[0]
		next := device.calls[requestNo]
		delay, _ := next.result.Diagnostic.RawRequest["delay_ms"].(int64)
		if next.hold || time.Since(next.acceptedAt).Milliseconds() < delay {
			break
		}
		if next.delay {
			next.delay = false
			break
		}
		s.complete(device, next, ref.Target)
		device.queue = device.queue[1:]
		if requestNo == ref.RequestNo {
			break
		}
	}
	return cloneResult(call.result), nil
}

func (s *simulator) Acknowledge(ref CallRef) {
	s.mu.Lock()
	defer s.mu.Unlock()
	device := s.devices[targetKey(ref.Target)]
	if device == nil {
		return
	}
	if call := device.calls[ref.RequestNo]; call != nil && call.result.Receipt.Status != StatusAccepted &&
		call.result.Receipt.CorrelationID == ref.CorrelationID {
		delete(device.calls, ref.RequestNo)
	}
}

func (s *simulator) Diagnostic(target Target) Diagnostic {
	s.mu.Lock()
	defer s.mu.Unlock()
	if device := s.devices[targetKey(target)]; device != nil {
		return cloneDiagnostic(device.diagnostic)
	}
	return Diagnostic{}
}

func (s *simulator) Forget(target Target) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.devices, targetKey(target))
}

func (d *simDevice) tick() time.Time {
	now := time.Now().UTC().Truncate(time.Microsecond)
	if !now.After(d.lastTime) {
		now = d.lastTime.Add(time.Microsecond)
	}
	d.lastTime = now
	return now
}

func cloneDiagnostic(in Diagnostic) Diagnostic {
	in.RawRequest = maps.Clone(in.RawRequest)
	in.RawResponse = maps.Clone(in.RawResponse)
	in.RawObservation = maps.Clone(in.RawObservation)
	if in.ReadbackAt != nil {
		at := *in.ReadbackAt
		in.ReadbackAt = &at
	}
	return in
}

func cloneReport(in Report) Report {
	in.Target.Points = append([]Point(nil), in.Target.Points...)
	in.Samples = append([]Sample(nil), in.Samples...)
	for i := range in.Samples {
		if in.Samples[i].AppliedVersion != nil {
			version := *in.Samples[i].AppliedVersion
			in.Samples[i].AppliedVersion = &version
		}
	}
	in.Events = append([]Event(nil), in.Events...)
	for i := range in.Events {
		in.Events[i].Params = maps.Clone(in.Events[i].Params)
	}
	in.Issues = append([]Issue(nil), in.Issues...)
	return in
}

func cloneResult(in ServiceResult) ServiceResult {
	in.Receipt.Result = maps.Clone(in.Receipt.Result)
	in.Report = cloneReport(in.Report)
	in.Diagnostic = cloneDiagnostic(in.Diagnostic)
	return in
}
