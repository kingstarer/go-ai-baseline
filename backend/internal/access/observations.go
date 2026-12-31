package access

import (
	"context"
	"fmt"
	"math"
)

var (
	onlinePoint   = Point{ModuleInstance: "device", Category: Telemetry, Identifier: "online"}
	intervalPoint = Point{ModuleInstance: "env_sensor", Category: Properties, Identifier: "sample_interval"}
	faultPoint    = Point{ModuleInstance: "device", Category: Events, Identifier: "device_error"}
)

// Observe is an explicit query. A pushes samples through Execute, SyncDesired,
// or the simulated input that starts a demonstration.
func (s *simulator) Observe(ctx context.Context, target Target) (Report, error) {
	if err := checkTarget(ctx, target); err != nil {
		return Report{}, err
	}
	if !s.protocol.onlineList {
		return Report{}, ErrUnsupported
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	return cloneReport(s.observe(s.forDevice(target), target, SourceQuery, ScenarioNormal)), nil
}

type onlineList struct {
	ids      []int64
	count    int
	complete bool
}

func (l onlineList) resolve(id int64) (online, known bool) {
	if !l.complete || l.count != len(l.ids) {
		return false, false
	}
	for _, candidate := range l.ids {
		if candidate == id {
			return true, true
		}
	}
	return false, true
}

func (s *simulator) observe(device *simDevice, target Target, source int16, scenario Scenario) Report {
	raw := make(map[string]any)
	device.diagnostic.RawObservation = raw
	if device.removed {
		raw["removed"] = true
		return Report{Target: target, Outcome: ObservationRemoved, Issues: []Issue{{ReasonCode: "remote_removed"}}}
	}
	if scenario == ScenarioQueryFailed {
		raw["error"] = "query_failed"
		return Report{Target: target, Outcome: ObservationUnknown, Issues: []Issue{{ReasonCode: "query_failed"}}}
	}
	report := Report{Target: target, Outcome: ObservationComplete}
	observedAt := device.tick()
	online := device.online
	if s.protocol.onlineList {
		list := onlineList{complete: scenario != ScenarioTruncated}
		if device.online {
			list.ids = []int64{target.DID}
			list.count = 1
		}
		if scenario == ScenarioTruncated {
			list.count++
		}
		raw["online_list_complete"] = list.complete
		raw["online_list_declared_count"] = list.count
		raw["online_list_received_count"] = len(list.ids)
		inList, known := list.resolve(target.DID)
		if !known {
			return Report{Target: target, Outcome: ObservationUnknown, Issues: []Issue{{ReasonCode: "incomplete_online_list"}}}
		}
		online = inList
	}
	raw["online"] = online
	if s.matches(onlinePoint, target) {
		report.Samples = append(report.Samples, Sample{Point: onlinePoint, Value: online, Source: source,
			Reporter: ReporterDevice, ObservedAt: observedAt, ReceivedAt: observedAt, OnlineReason: 2})
	}
	if online {
		for _, point := range target.Points {
			value, reason := s.readValue(device, point, scenario == ScenarioUnknownUnit, raw)
			if reason != "" {
				report.Outcome = ObservationPartial
				report.Issues = append(report.Issues, pointIssue(point, reason))
			}
			if value == nil {
				continue
			}
			report.Samples = append(report.Samples, Sample{
				Point: point, Value: value, Source: source, Reporter: ReporterDevice, ObservedAt: observedAt, ReceivedAt: observedAt,
			})
		}
	}
	if len(report.Samples) > 0 {
		device.diagnostic.ReadbackAt = &observedAt
	}
	device.previousObservation = device.latestObservation
	device.latestObservation = cloneReport(report)
	device.lastReport = device.latestObservation
	return report
}

func (s *simulator) readValue(device *simDevice, point Point, unknownUnit bool, observation map[string]any) (any, string) {
	switch point {
	case Point{ModuleInstance: "device", Category: Properties, Identifier: "hardware_version"}:
		return "sim-hw1", ""
	case Point{ModuleInstance: "device", Category: Properties, Identifier: "mac_address"}:
		return "02:00:00:00:00:01", ""
	case Point{ModuleInstance: "device", Category: Telemetry, Identifier: "firmware_version"}:
		return "sim-fw1", ""
	case Point{ModuleInstance: "env_sensor", Category: Telemetry, Identifier: "temperature"}:
		return 23.5, ""
	case Point{ModuleInstance: "env_sensor", Category: Telemetry, Identifier: "humidity"}:
		return 52.0, ""
	case Point{ModuleInstance: "env_sensor", Category: Telemetry, Identifier: "illuminance"}:
		return 120.0, ""
	case intervalPoint:
		unit := s.protocol.intervalUnit
		if unknownUnit {
			unit = "?"
		}
		raw := s.currentConfig(device, point).raw
		observation[point.ModuleInstance+"."+s.protocol.intervalField] = raw
		observation[point.ModuleInstance+".unit"] = unit
		return s.decodeInterval(raw, unit)
	}
	if point.Category == Telemetry && point.Identifier == "brightness" {
		index, ok := outputIndex(point.ModuleInstance)
		if !ok {
			return nil, "invalid_port"
		}
		unit := s.protocol.brightnessUnit
		if unknownUnit {
			unit = "?"
		}
		raw, present := device.brightness[index-1+s.protocol.portBase]
		if !present {
			raw = s.protocol.maxBrightness * 40 / 100
		}
		observation[point.ModuleInstance+"."+s.protocol.brightnessField] = raw
		observation[point.ModuleInstance+".unit"] = unit
		return s.decodeBrightness(raw, unit)
	}
	return nil, ""
}

func (s *simulator) decodeBrightness(raw int, unit string) (any, string) {
	if unit != s.protocol.brightnessUnit {
		return nil, "unknown_unit"
	}
	if raw < 0 || raw > s.protocol.maxBrightness {
		return nil, "invalid_brightness"
	}
	tenths := (raw*1000 + s.protocol.maxBrightness/2) / s.protocol.maxBrightness
	return float64(tenths) / 10, ""
}

func pointIssue(point Point, reason string) Issue {
	return Issue{ModuleInstance: point.ModuleInstance, Category: point.Category, Identifier: point.Identifier, ReasonCode: reason}
}

func (s *simulator) currentConfig(device *simDevice, point Point) configState {
	if value, ok := device.configs[point.ModuleInstance]; ok {
		return value
	}
	return configState{raw: 60 * s.protocol.unitsPerSecond}
}

func (s *simulator) decodeInterval(raw int, unit string) (any, string) {
	if unit != s.protocol.intervalUnit || raw%s.protocol.unitsPerSecond != 0 {
		return nil, "invalid_interval_unit"
	}
	return int64(raw / s.protocol.unitsPerSecond), ""
}

func (s *simulator) SyncDesired(ctx context.Context, target Target, values []DesiredValue) (Report, error) {
	if err := checkTarget(ctx, target); err != nil {
		return Report{}, err
	}
	if !s.protocol.supportsConfig {
		return Report{}, ErrUnsupported
	}
	seconds := make([]int, len(values))
	for i, desired := range values {
		if desired.Point != intervalPoint || !s.matches(desired.Point, target) {
			return Report{}, ErrUnsupported
		}
		value, ok := integer(desired.Value)
		if !ok || desired.Version < 1 || value <= 0 || value > int64(math.MaxInt32/s.protocol.unitsPerSecond) {
			return Report{}, ErrInvalidInput
		}
		seconds[i] = int(value)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	device := s.forDevice(target)
	report := Report{Target: target, Outcome: ObservationComplete}
	// Withhold the first readback when the simulator is armed for acceptance only.
	// A retry can confirm the same version without applying it again.
	withhold := len(values) > 0 && device.serviceScenario == ScenarioAcceptOnly
	if withhold {
		device.serviceScenario = ""
	}
	// Sending a configuration request produces a physical readback, even for a
	// successful repeat where the device leaves its value and version unchanged.
	for i, desired := range values {
		raw := seconds[i] * s.protocol.unitsPerSecond
		current := s.currentConfig(device, desired.Point)
		device.diagnostic.RawRequest = map[string]any{s.protocol.intervalField: raw, "version": desired.Version}
		device.diagnostic.RequestNo = ""
		device.diagnostic.CorrelationID = ""
		if device.serviceScenario == ScenarioReject || !device.online || device.removed {
			if device.serviceScenario == ScenarioReject {
				device.serviceScenario = ""
			}
			device.diagnostic.RawResponse = map[string]any{"status": StatusFailed, "code": "device_rejected"}
			report.Outcome = ObservationPartial
			report.Issues = append(report.Issues, pointIssue(desired.Point, "device_rejected"))
			continue
		}
		if desired.Version > current.version {
			device.previousConfig[desired.ModuleInstance] = current
			current = configState{raw: raw, version: desired.Version}
			device.diagnostic.ConfigApplyCount++
		}
		device.diagnostic.RawResponse = map[string]any{s.protocol.intervalField: current.raw, "version": current.version}
		if withhold {
			device.configs[desired.ModuleInstance] = current
			device.diagnostic.RawResponse = map[string]any{"status": StatusAccepted}
			report.Outcome = ObservationPartial
			report.Issues = append(report.Issues, pointIssue(desired.Point, "no_readback"))
			continue
		}
		current.reportedAt = device.tick()
		sample, issue := s.configSample(desired.Point, current)
		if issue != "" {
			report.Outcome = ObservationPartial
			report.Issues = append(report.Issues, pointIssue(desired.Point, issue))
			continue
		}
		device.configs[desired.ModuleInstance] = current
		device.diagnostic.ReadbackAt = &current.reportedAt
		device.diagnostic.RawObservation = map[string]any{
			desired.ModuleInstance + "." + s.protocol.intervalField: current.raw,
			desired.ModuleInstance + ".unit":                        s.protocol.intervalUnit,
		}
		report.Samples = append(report.Samples, sample)
	}
	if len(report.Samples) > 0 {
		device.lastReport = cloneReport(report)
	}
	return cloneReport(report), nil
}

func (s *simulator) configSample(point Point, config configState) (Sample, string) {
	value, issue := s.decodeInterval(config.raw, s.protocol.intervalUnit)
	if issue != "" {
		return Sample{}, issue
	}
	return Sample{Point: point, Value: value, AppliedVersion: &config.version,
		Source: SourceCommandReadback, Reporter: ReporterDevice, ObservedAt: config.reportedAt, ReceivedAt: config.reportedAt}, ""
}

func (s *simulator) Simulate(ctx context.Context, target Target, scenario Scenario) (Report, error) {
	if !s.protocol.info.Simulation {
		return Report{}, ErrUnsupported
	}
	if err := checkTarget(ctx, target); err != nil {
		return Report{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	device := s.forDevice(target)
	report := Report{Target: target, Outcome: ObservationComplete}
	source := SourcePush
	if s.protocol.onlineList {
		source = SourceQuery
	}
	switch scenario {
	case ScenarioNormal:
		device.online = true
		device.removed = false
		device.serviceScenario = ""
		for _, requestNo := range device.queue {
			device.calls[requestNo].hold = false
		}
		report = s.observe(device, target, source, ScenarioNormal)
	case ScenarioReject:
		device.serviceScenario = scenario
	case ScenarioAcceptOnly, ScenarioDelay:
		device.serviceScenario = scenario
	case ScenarioOffline:
		device.online = false
		device.removed = false
		report = s.observe(device, target, source, scenario)
	case ScenarioRemoved:
		device.removed = true
		report = s.observe(device, target, source, scenario)
	case ScenarioQueryFailed, ScenarioUnknownUnit:
		report = s.observe(device, target, source, scenario)
	case ScenarioTruncated:
		if !s.protocol.onlineList {
			return Report{}, ErrUnsupported
		}
		report = s.observe(device, target, source, scenario)
	case ScenarioReplay:
		if device.lastReport.Outcome == "" {
			return Report{}, ErrResultUnavailable
		}
		report = device.lastReport
	case ScenarioOldSample:
		if device.previousObservation.Outcome == "" {
			return Report{}, ErrResultUnavailable
		}
		report = device.previousObservation
	case ScenarioFault:
		if !s.matches(faultPoint, target) {
			return Report{}, ErrUnsupported
		}
		device.sequence++
		at := device.tick()
		report.Events = []Event{{Point: faultPoint, Key: fmt.Sprintf("fault-%d-%d", at.UnixMicro(), device.sequence),
			Params: map[string]any{"error_code": "sensor_fault", "error_message": "模拟设备故障"},
			Source: SourcePush, Reporter: ReporterDevice, ObservedAt: at, ReceivedAt: at}}
		device.lastReport = cloneReport(report)
	case ScenarioOldConfig:
		if !s.matches(intervalPoint, target) {
			return Report{}, ErrUnsupported
		}
		previous := device.previousConfig[intervalPoint.ModuleInstance]
		if previous.reportedAt.IsZero() {
			previous = device.configs[intervalPoint.ModuleInstance]
		}
		if previous.reportedAt.IsZero() {
			return Report{}, ErrResultUnavailable
		}
		sample, issue := s.configSample(intervalPoint, previous)
		if issue != "" {
			return Report{}, ErrInvalidInput
		}
		report.Samples = []Sample{sample}
		device.lastReport = cloneReport(report)
	default:
		return Report{}, ErrInvalidInput
	}
	return cloneReport(report), nil
}
