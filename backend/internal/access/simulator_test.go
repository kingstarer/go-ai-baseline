package access_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"

	"go-ai-baseline/internal/access"
)

var (
	online        = access.Point{ModuleInstance: "device", Category: access.Telemetry, Identifier: "online"}
	brightness1   = access.Point{ModuleInstance: "output:1", Category: access.Telemetry, Identifier: "brightness"}
	brightness2   = access.Point{ModuleInstance: "output:2", Category: access.Telemetry, Identifier: "brightness"}
	setBrightness = access.Point{ModuleInstance: "output:2", Category: access.Services, Identifier: "set_brightness"}
	interval      = access.Point{ModuleInstance: "env_sensor", Category: access.Properties, Identifier: "sample_interval"}
	hardware      = access.Point{ModuleInstance: "device", Category: access.Properties, Identifier: "hardware_version"}
	reboot        = access.Point{ModuleInstance: "device", Category: access.Services, Identifier: "reboot"}
	fault         = access.Point{ModuleInstance: "device", Category: access.Events, Identifier: "device_error"}
)

func display() access.Target {
	return access.Target{TenantID: 1, RootDID: 11, DID: 12, Points: []access.Point{online, brightness1, brightness2, setBrightness, hardware, fault, reboot}}
}

func sensor() access.Target {
	return access.Target{TenantID: 1, RootDID: 13, DID: 13, Points: []access.Point{online, interval, hardware}}
}

func sample(t *testing.T, report access.Report, point access.Point) access.Sample {
	t.Helper()
	for _, sample := range report.Samples {
		if sample.Point == point {
			return sample
		}
	}
	t.Fatalf("sample %+v not found in %+v", point, report)
	return access.Sample{}
}

func simulate(t *testing.T, adapter access.Adapter, target access.Target, scenario access.Scenario) access.Report {
	t.Helper()
	report, err := adapter.Simulate(context.Background(), target, scenario)
	if err != nil {
		t.Fatalf("simulate %s: %v", scenario, err)
	}
	return report
}

func query(t *testing.T, adapter access.Adapter, target access.Target) access.Report {
	t.Helper()
	report, err := adapter.Observe(context.Background(), target)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func execute(t *testing.T, adapter access.Adapter, target access.Target, no string, brightness float64) access.ServiceResult {
	t.Helper()
	result, err := adapter.Execute(context.Background(), access.ServiceRequest{
		Target: target, Point: setBrightness, RequestNo: no, Input: map[string]any{"brightness": brightness},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Receipt.RequestNo != no || result.Receipt.CorrelationID == "" ||
		result.Receipt.Target.TenantID != target.TenantID || result.Receipt.Target.DID != target.DID || result.Receipt.Target.RootDID != target.RootDID {
		t.Fatalf("incorrect reply reference: %+v", result.Receipt.CallRef)
	}
	return result
}

func refresh(t *testing.T, adapter access.Adapter, target access.Target, receipt access.Receipt) access.ServiceResult {
	t.Helper()
	ref := receipt.CallRef
	ref.Target = target
	result, err := adapter.RefreshCall(context.Background(), ref)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestProtocolABrightnessAndIndependentPush(t *testing.T) {
	a, target := access.NewSimA(), display()
	initial := simulate(t, a, target, access.ScenarioNormal)
	if got := sample(t, initial, brightness2); got.Value != 40.0 || got.Source != access.SourcePush {
		t.Fatalf("initial report: %+v", got)
	}
	result := execute(t, a, target, "A-1", 80)
	if result.Receipt.Status != access.StatusSuccess || result.Diagnostic.RawRequest["port"] != 2 || result.Diagnostic.RawRequest["brightness"] != 80 ||
		result.Diagnostic.SendCount != 1 || result.Diagnostic.ExecutionCount != 1 || len(result.Receipt.Result) != 0 {
		t.Fatalf("A execution: %+v", result)
	}
	if result.Diagnostic.RawObservation["output:2.brightness"] != 80 {
		t.Fatalf("A raw push: %+v", result.Diagnostic.RawObservation)
	}
	out1, out2 := sample(t, result.Report, brightness1), sample(t, result.Report, brightness2)
	if out1.Value != 40.0 || out2.Value != 80.0 || out2.Source != access.SourcePush || !out2.ObservedAt.After(sample(t, initial, brightness2).ObservedAt) {
		t.Fatalf("A independent observations: %+v %+v", out1, out2)
	}
	if _, err := a.Observe(context.Background(), target); !errors.Is(err, access.ErrUnsupported) {
		t.Fatalf("A query err = %v", err)
	}
	a.Acknowledge(result.Receipt.CallRef)
	diag := a.Diagnostic(target)
	diag.RawRequest["port"] = 99
	if a.Diagnostic(target).RawRequest["port"] != 2 {
		t.Fatal("diagnostic leaked mutable state")
	}
}

func TestProtocolBExecutesInOrderWhenPickingUpBackwards(t *testing.T) {
	b, target := access.NewSimB(), display()
	first := execute(t, b, target, "B-1", 80)
	second := execute(t, b, target, "B-2", 50)
	if first.Diagnostic.RawRequest["channel"] != 1 || first.Diagnostic.RawRequest["light_level"] != 204 ||
		second.Diagnostic.RawRequest["light_level"] != 128 || first.Receipt.Status != access.StatusAccepted || second.Receipt.Status != access.StatusAccepted ||
		len(first.Report.Samples) != 0 || second.Diagnostic.SendCount != 2 || second.Diagnostic.ExecutionCount != 0 {
		t.Fatalf("B submission: %+v %+v", first, second)
	}
	if before := sample(t, query(t, b, target), brightness2); before.Value != 40.0 || before.Source != access.SourceQuery {
		t.Fatalf("observation while waiting: %+v", before)
	}
	wrong := second.Receipt.CallRef
	wrong.CorrelationID = first.Receipt.CorrelationID
	if _, err := b.RefreshCall(context.Background(), wrong); !errors.Is(err, access.ErrResultUnavailable) {
		t.Fatalf("mismatched receipt: %v", err)
	}
	if d := b.Diagnostic(target); d.ExecutionCount != 0 || d.RawObservation["output:2.light_level"] != 102 {
		t.Fatalf("invalid reference executed a call: %+v", d)
	}
	last := refresh(t, b, target, second.Receipt)
	earlier := refresh(t, b, target, first.Receipt)
	if last.Receipt.Status != access.StatusSuccess || last.Diagnostic.RawResponse["light_level"] != 128 || last.Diagnostic.ExecutionCount != 2 ||
		earlier.Receipt.Status != access.StatusSuccess || earlier.Diagnostic.RawResponse["light_level"] != 204 || earlier.Diagnostic.ExecutionCount != 1 {
		t.Fatalf("B returned: %+v %+v", earlier, last)
	}
	repeated := refresh(t, b, target, first.Receipt)
	if !reflect.DeepEqual(repeated, earlier) || b.Diagnostic(target).ExecutionCount != 2 {
		t.Fatalf("B repeated return: %+v", repeated)
	}
	readback := query(t, b, target)
	if got := b.Diagnostic(target).RawObservation["output:2.light_level"]; got != 128 {
		t.Fatalf("B query had raw=%v, want 128", got)
	}
	if got := sample(t, readback, brightness2); got.Value != 50.2 {
		t.Fatalf("B brightness: %+v", got)
	}
	if got := sample(t, readback, brightness1); got.Value != 40.0 {
		t.Fatalf("B first output changed: %+v", got)
	}
	b.Acknowledge(earlier.Receipt.CallRef)
	if _, err := b.RefreshCall(context.Background(), earlier.Receipt.CallRef); !errors.Is(err, access.ErrResultUnavailable) {
		t.Fatalf("acknowledged result error = %v", err)
	}
	if _, err := access.NewSimB().RefreshCall(context.Background(), last.Receipt.CallRef); !errors.Is(err, access.ErrResultUnavailable) {
		t.Fatalf("restart result error = %v", err)
	}
}

func TestSimulatedConfigUnitAndVersion(t *testing.T) {
	for _, test := range []struct {
		adapter access.Adapter
		key     string
		want    int
	}{
		{access.NewSimA(), "interval_s", 30}, {access.NewSimB(), "interval_ms", 30000},
	} {
		t.Run(test.adapter.Info().Code, func(t *testing.T) {
			a, target := test.adapter, sensor()
			initial := sample(t, simulate(t, a, target, access.ScenarioNormal), interval)
			if initial.Value != int64(60) || initial.AppliedVersion != nil {
				t.Fatalf("initial state %+v", initial)
			}
			apply := func(seconds, version int) access.Sample {
				t.Helper()
				report, err := a.SyncDesired(context.Background(), target, []access.DesiredValue{{Point: interval, Value: seconds, Version: version}})
				if err != nil {
					t.Fatal(err)
				}
				return sample(t, report, interval)
			}
			first := apply(30, 1)
			repeat := apply(30, 1)
			if d := a.Diagnostic(target); d.RawRequest[test.key] != test.want || d.RawResponse[test.key] != test.want || d.ConfigApplyCount != 1 {
				t.Fatalf("encoded configuration: %+v", d)
			}
			if first.Value != int64(30) || *first.AppliedVersion != 1 || *repeat.AppliedVersion != 1 || !repeat.ObservedAt.After(first.ObservedAt) {
				t.Fatalf("repeat reply: %+v %+v", first, repeat)
			}
			newer := apply(15, 2)
			older := sample(t, simulate(t, a, target, access.ScenarioOldConfig), interval)
			if newer.Value != int64(15) || *newer.AppliedVersion != 2 || older.Value != int64(30) || *older.AppliedVersion != 1 ||
				!older.ObservedAt.Equal(repeat.ObservedAt) || !older.ReceivedAt.Equal(repeat.ReceivedAt) || a.Diagnostic(target).ConfigApplyCount != 2 {
				t.Fatalf("versioned readback: %+v %+v", newer, older)
			}
			stale := apply(30, 1)
			if stale.Value != int64(15) || *stale.AppliedVersion != 2 || a.Diagnostic(target).ConfigApplyCount != 2 {
				t.Fatalf("out-of-order configuration changed device: %+v", stale)
			}
		})
	}
}

func TestConfigRetryAfterMissingReadback(t *testing.T) {
	a, target := access.NewSimA(), sensor()
	simulate(t, a, target, access.ScenarioAcceptOnly)
	desired := []access.DesiredValue{{Point: interval, Value: 30, Version: 1}}
	report, err := a.SyncDesired(context.Background(), target, desired)
	if err != nil {
		t.Fatal(err)
	}
	if report.Outcome != access.ObservationPartial || len(report.Samples) != 0 || len(report.Issues) != 1 ||
		report.Issues[0].ReasonCode != "no_readback" || a.Diagnostic(target).ConfigApplyCount != 1 {
		t.Fatalf("accepted without a readback = %+v", report)
	}
	simulate(t, a, target, access.ScenarioReject)
	rejected, err := a.SyncDesired(context.Background(), target, desired)
	if err != nil || len(rejected.Issues) != 1 || rejected.Issues[0].ReasonCode != "device_rejected" || a.Diagnostic(target).ConfigApplyCount != 1 {
		t.Fatalf("rejected config = %+v, %v", rejected, err)
	}
	retry, err := a.SyncDesired(context.Background(), target, desired)
	if err != nil {
		t.Fatal(err)
	}
	got := sample(t, retry, interval)
	if got.AppliedVersion == nil || *got.AppliedVersion != 1 || got.Value != int64(30) || a.Diagnostic(target).ConfigApplyCount != 1 {
		t.Fatalf("config applied twice or failed confirmation: %+v", got)
	}
}

func TestSimulatedReportsPreserveEvidence(t *testing.T) {
	b, target := access.NewSimB(), display()
	onlineFirst := sample(t, query(t, b, target), online)
	for _, scenario := range []access.Scenario{access.ScenarioQueryFailed, access.ScenarioTruncated, access.ScenarioRemoved} {
		report := simulate(t, b, target, scenario)
		want := access.ObservationUnknown
		if scenario == access.ScenarioRemoved {
			want = access.ObservationRemoved
		}
		if report.Outcome != want || len(report.Samples) != 0 || len(report.Issues) == 0 {
			t.Fatalf("%s: %+v", scenario, report)
		}
	}
	gone := simulate(t, b, target, access.ScenarioOffline)
	if got := sample(t, gone, online); got.Value != false || got.OnlineReason == 0 {
		t.Fatalf("empty complete list: %+v", got)
	}
	replay := simulate(t, b, target, access.ScenarioReplay)
	if !reflect.DeepEqual(gone, replay) {
		t.Fatalf("replay changed metadata: %+v", replay)
	}
	delayed := sample(t, simulate(t, b, target, access.ScenarioOldSample), online)
	if delayed != onlineFirst {
		t.Fatalf("delayed report = %+v, want %+v", delayed, onlineFirst)
	}
	normal := simulate(t, b, target, access.ScenarioNormal)
	wrongUnit := simulate(t, b, target, access.ScenarioUnknownUnit)
	if wrongUnit.Outcome != access.ObservationPartial || len(wrongUnit.Issues) != 2 || wrongUnit.Issues[0].ReasonCode != "unknown_unit" ||
		sample(t, wrongUnit, hardware).Value != sample(t, normal, hardware).Value {
		t.Fatalf("unit failure stopped other fields: %+v", wrongUnit)
	}
	for _, item := range wrongUnit.Samples {
		if item.Point == brightness1 || item.Point == brightness2 {
			t.Fatalf("unknown unit entered report: %+v", item)
		}
	}
	event := simulate(t, b, target, access.ScenarioFault).Events[0]
	old := simulate(t, b, target, access.ScenarioReplay).Events[0]
	next := simulate(t, b, target, access.ScenarioFault).Events[0]
	if event.Key != old.Key || !reflect.DeepEqual(event, old) || event.Key == next.Key || !reflect.DeepEqual(event.Params, next.Params) {
		t.Fatalf("event replay/new identity: %+v %+v %+v", event, old, next)
	}
}

func TestPendingRejectedAndTenantStates(t *testing.T) {
	b, target := access.NewSimB(), display()
	simulate(t, b, target, access.ScenarioReject)
	rejected := execute(t, b, target, "reject", 80)
	if rejected.Receipt.Status != access.StatusFailed || rejected.Receipt.ReasonCode != "device_rejected" || rejected.Diagnostic.ExecutionCount != 0 {
		t.Fatalf("rejected call: %+v", rejected)
	}
	simulate(t, b, target, access.ScenarioDelay)
	delayed := execute(t, b, target, "delay", 80)
	if got := refresh(t, b, target, delayed.Receipt); got.Receipt.Status != access.StatusAccepted || got.Diagnostic.ExecutionCount != 0 {
		t.Fatalf("premature result: %+v", got)
	}
	found := refresh(t, b, target, delayed.Receipt)
	if found.Receipt.Status != access.StatusSuccess || found.Diagnostic.ExecutionCount != 1 {
		t.Fatalf("late result: %+v", found)
	}
	other := target
	other.TenantID++
	if got := sample(t, query(t, b, other), brightness2); got.Value != 40.0 {
		t.Fatalf("tenant state leaked: %+v", got)
	}
	if d := b.Diagnostic(other); d.SendCount != 0 {
		t.Fatalf("tenant diagnostic leaked: %+v", d)
	}
	if _, err := b.Execute(context.Background(), access.ServiceRequest{Target: other, Point: reboot, RequestNo: "unsupported", Input: map[string]any{"reboot_delay": 0}}); !errors.Is(err, access.ErrUnsupported) || b.Diagnostic(other).SendCount != 0 {
		t.Fatalf("unsupported operation: %v", err)
	}
	b.Forget(target)
	if _, err := b.RefreshCall(context.Background(), found.Receipt.CallRef); !errors.Is(err, access.ErrResultUnavailable) {
		t.Fatalf("forgotten target: %v", err)
	}
}

func TestThirdProtocolRegistersWithoutSharedChanges(t *testing.T) {
	c := access.NewSimC()
	registry, err := access.NewRegistry(access.NewSimB(), c, access.NewSimA())
	if err != nil {
		t.Fatal(err)
	}
	list := registry.List()
	if len(list) != 3 || list[0].Code != access.SimACode || list[1].Code != access.SimBCode || list[2].Code != c.Info().Code || list[2].Simulation {
		t.Fatalf("registry = %+v", list)
	}
	if _, err := access.NewRegistry(c, access.NewSimC()); err == nil {
		t.Fatal("duplicate adapter code accepted")
	}
	if _, ok := registry.Lookup(access.ManualCode); ok {
		t.Fatal("unexpected manual protocol")
	}
	a, ok := registry.Lookup(c.Info().Code)
	if !ok {
		t.Fatal("C missing from registry")
	}
	target := display()
	sent := execute(t, a, target, "C-1", 80)
	done := refresh(t, a, target, sent.Receipt)
	if sent.Diagnostic.RawRequest["level_permille"] != 800 || sent.Diagnostic.RawRequest["output"] != 2 || done.Receipt.Status != access.StatusSuccess ||
		sample(t, query(t, a, target), brightness2).Value != 80.0 {
		t.Fatalf("C translation: %+v %+v", sent, done)
	}
	if _, err := a.Execute(context.Background(), access.ServiceRequest{Target: target, Point: reboot, RequestNo: "C-2"}); !errors.Is(err, access.ErrUnsupported) {
		t.Fatalf("C reboot: %v", err)
	}
	if got := sample(t, query(t, a, sensor()), interval).Value; got != int64(60) {
		t.Fatalf("C sampling interval = %v", got)
	}
	if _, err := a.SyncDesired(context.Background(), sensor(), []access.DesiredValue{{Point: interval, Value: 30, Version: 1}}); !errors.Is(err, access.ErrUnsupported) {
		t.Fatalf("C config write: %v", err)
	}
}

func TestConcurrentTransportAndDiagnostics(t *testing.T) {
	a, target := access.NewSimA(), display()
	var group sync.WaitGroup
	for i := range 20 {
		group.Add(1)
		go func() {
			defer group.Done()
			result, err := a.Execute(context.Background(), access.ServiceRequest{
				Target: target, Point: setBrightness, RequestNo: fmt.Sprintf("A-%d", i), Input: map[string]any{"brightness": 80},
			})
			if err != nil {
				t.Error(err)
				return
			}
			a.Acknowledge(result.Receipt.CallRef)
			_ = a.Diagnostic(target)
		}()
	}
	group.Wait()
	diagnostic := a.Diagnostic(target)
	if diagnostic.SendCount != 20 || diagnostic.ExecutionCount != 20 {
		t.Fatalf("concurrent actions: %+v", diagnostic)
	}
}
