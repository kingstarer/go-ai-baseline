package iot

import (
	"testing"
	"time"

	"go-ai-baseline/internal/access"
)

func TestIntegrationReportOrderingAndEventRollback(t *testing.T) {
	svc, pool, _ := integrationService(t)
	ctx := adminContext(1)
	_, dev := runtimeDevice(t, svc, ctx, "reported-b", access.SimBCode, "sending_card", nil)
	_, manual := runtimeDevice(t, svc, ctx, "input-manual", access.ManualCode, "sending_card", nil)
	input := TelemetryInput{ModuleInstance: "output:2", Identifier: "brightness", Value: 80}
	if _, err := svc.ReportTelemetry(ctx, manual.ID, []TelemetryInput{input}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.ReportTelemetry(ctx, manual.ID, []TelemetryInput{input, input})
	assertCode(t, err, CodeInvalidRequest)
	_, err = svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{input})
	assertCode(t, err, CodeUnsupported)
	start := time.Now().Add(-time.Minute)
	if _, err := svc.RefreshDevice(ctx, dev.ID); err != nil {
		t.Fatal(err)
	}
	online := access.Point{ModuleInstance: "device", Category: access.Telemetry, Identifier: "online"}
	afterBaseline := readback(t, svc, ctx, dev.ID, online)
	if afterBaseline.Value != true || afterBaseline.ReceivedAt == nil {
		t.Fatalf("first online observation = %+v", afterBaseline)
	}
	q := EventQuery{From: start, To: time.Now().Add(time.Minute)}
	events, err := svc.QueryEvents(ctx, dev.ID, q)
	if err != nil || len(events) != 0 {
		t.Fatalf("baseline generated event: %+v %v", events, err)
	}
	if observation, err := svc.Simulate(ctx, dev.ID, "truncated"); err != nil || observation.Outcome != access.ObservationUnknown {
		t.Fatalf("truncated list = %+v %v", observation, err)
	}
	if got := readback(t, svc, ctx, dev.ID, online); got.Value != true || !got.ReceivedAt.Equal(*afterBaseline.ReceivedAt) {
		t.Fatalf("incomplete list changed observation = %+v", got)
	}
	if observation, err := svc.Simulate(ctx, dev.ID, "removed"); err != nil || observation.Outcome != access.ObservationRemoved {
		t.Fatalf("remote removal = %+v %v", observation, err)
	}
	if got := readback(t, svc, ctx, dev.ID, online); got.Value != true || !got.ReceivedAt.Equal(*afterBaseline.ReceivedAt) {
		t.Fatalf("remote removal changed observation = %+v", got)
	}
	if _, err := svc.Simulate(ctx, dev.ID, "offline"); err != nil {
		t.Fatal(err)
	}
	afterOffline := readback(t, svc, ctx, dev.ID, online)
	if afterOffline.Value != false || !afterOffline.ObservedAt.After(*afterBaseline.ObservedAt) {
		t.Fatalf("complete empty list = %+v", afterOffline)
	}
	for _, scenario := range []string{"replay", "old_sample"} {
		observation, err := svc.Simulate(ctx, dev.ID, scenario)
		if err != nil || observation.Updated != 0 {
			t.Fatalf("%s: %+v %v", scenario, observation, err)
		}
	}
	if got := readback(t, svc, ctx, dev.ID, online); got.Value != false || !got.ReceivedAt.Equal(*afterOffline.ReceivedAt) {
		t.Fatalf("ordering/replay changed observation = %+v", got)
	}
	if _, err := svc.RefreshDevice(ctx, dev.ID); err != nil {
		t.Fatal(err)
	}
	if got := readback(t, svc, ctx, dev.ID, online); got.Value != false || !got.ReceivedAt.After(*afterOffline.ReceivedAt) {
		t.Fatalf("new same value failed to advance timestamp = %+v", got)
	}
	if err := svc.FlushHistory(ctx); err != nil {
		t.Fatal(err)
	}
	history, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{ModuleInstance: "device", Identifier: "online", From: q.From, To: q.To, Interval: HistoryIntervalRaw})
	if err != nil || len(history.Points) != 2 || history.Points[0].Value != true || history.Points[1].Value != false {
		t.Fatalf("online history = %+v %v", history, err)
	}
	for _, scenario := range []string{"fault", "replay", "fault"} {
		if _, err := svc.Simulate(ctx, dev.ID, scenario); err != nil {
			t.Fatal(err)
		}
	}
	events, err = svc.QueryEvents(ctx, dev.ID, q)
	if err != nil || len(events) != 3 || events[0].Identifier != "device_error" || events[1].Identifier != "device_error" || events[2].Identifier != "online_changed" {
		t.Fatalf("event dedupe = %+v %v", events, err)
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE iot_device_event ADD CONSTRAINT test_reject_online CHECK (identifier <> 'online_changed') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Simulate(ctx, dev.ID, "normal"); err == nil {
		t.Fatal("expected event check to fail the report transaction")
	}
	if got := readback(t, svc, ctx, dev.ID, online); got.Value != false {
		t.Fatalf("latest value survived rollback: %+v", got)
	}
	events, err = svc.QueryEvents(ctx, dev.ID, q)
	if err != nil || len(events) != 3 {
		t.Fatalf("event survived rollback: %+v %v", events, err)
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE iot_device_event DROP CONSTRAINT test_reject_online"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Simulate(ctx, dev.ID, "replay"); err != nil {
		t.Fatal(err)
	}
	if got := readback(t, svc, ctx, dev.ID, online); got.Value != true {
		t.Fatalf("retry did not persist latest value: %+v", got)
	}
	events, err = svc.QueryEvents(ctx, dev.ID, q)
	if err != nil || len(events) != 4 || events[0].Identifier != "online_changed" {
		t.Fatalf("rollback retry did not persist event: %+v %v", events, err)
	}
}
