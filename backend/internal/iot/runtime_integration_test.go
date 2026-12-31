package iot

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"go-ai-baseline/internal/access"
)

func runtimeDevice(t *testing.T, svc *Service, ctx context.Context, code, adapter, template string, parent *int64) (Product, Device) {
	t.Helper()
	var params map[string]any
	if template == "sending_card" {
		params = map[string]any{"outputCount": 2}
	}
	p, err := svc.CreateProduct(ctx, CreateProductInput{Code: code, Name: code, AdapterCode: adapter, TemplateID: template, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	d, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: p.ID, SN: code, Name: code, ParentID: parent})
	if err != nil {
		t.Fatal(err)
	}
	return p, d
}

func brightnessCall(t *testing.T, svc *Service, ctx context.Context, did int64, no string, level int) ServiceCall {
	t.Helper()
	call, _, err := svc.CallService(ctx, did, "output:2", "set_brightness", ServiceCallInput{RequestNo: no, Input: map[string]any{"brightness": level}})
	if err != nil {
		t.Fatal(err)
	}
	return call
}

func readback(t *testing.T, svc *Service, ctx context.Context, did int64, point access.Point) AttributeValue {
	t.Helper()
	attrs, _, err := svc.DeviceAttributes(ctx, did)
	if err != nil {
		t.Fatal(err)
	}
	for _, attr := range attrs {
		if attr.Category == point.Category && attr.ModuleInstance == point.ModuleInstance && attr.Identifier == point.Identifier {
			return attr
		}
	}
	t.Fatalf("no attribute for %+v", point)
	return AttributeValue{}
}

func assertCode(t *testing.T, err error, code string) {
	t.Helper()
	if errorCodeOf(err) != code {
		t.Fatalf("error = %v, want %s", err, code)
	}
}

func TestIntegrationTenantScope(t *testing.T) {
	svc, _, ts := integrationService(t)
	a, b := adminContext(1), adminContext(2)
	pa, da := runtimeDevice(t, svc, a, "same-code", access.SimACode, "sending_card", nil)
	pb, db := runtimeDevice(t, svc, b, "same-code", access.SimACode, "sending_card", nil)
	if da.ID == db.ID || pa.ID == pb.ID || da.TenantID != 1 || db.TenantID != 2 {
		t.Fatalf("scoped identity mismatch: %+v %+v", da, db)
	}
	products, err := svc.ListProducts(b)
	if err != nil || len(products) != 1 || products[0].ID != pb.ID {
		t.Fatalf("tenant 2 products = %+v, %v", products, err)
	}
	if _, err = svc.ModelDetail(a, pa.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ModelDetail(b, pa.ID)
	assertCode(t, err, CodeProductNotFound)
	_, _, err = svc.GetDevice(b, da.ID)
	assertCode(t, err, CodeDeviceNotFound)
	_, err = svc.CreateDevice(b, CreateDeviceInput{ProductID: pb.ID, SN: "foreign-parent", Name: "foreign", ParentID: &da.ID})
	assertCode(t, err, CodeDeviceNotFound)
	tree, err := svc.DeviceTree(b)
	if err != nil || len(tree) != 1 || tree[0].ID != db.ID {
		t.Fatalf("tenant 2 tree = %+v, %v", tree, err)
	}
	_, err = svc.ListDesired(b, da.ID)
	assertCode(t, err, CodeDeviceNotFound)
	_, err = svc.QueryEvents(b, da.ID, EventQuery{From: time.Now().Add(-time.Hour), To: time.Now()})
	assertCode(t, err, CodeDeviceNotFound)
	ca := brightnessCall(t, svc, a, da.ID, "same-request", 80)
	cb := brightnessCall(t, svc, b, db.ID, "same-request", 50)
	if ca.Status != access.StatusSuccess || cb.Status != access.StatusSuccess || ca.TenantID != 1 || cb.TenantID != 2 || ca.Diagnostic == nil || ca.Diagnostic.SendCount != 1 || cb.Diagnostic == nil || cb.Diagnostic.SendCount != 1 {
		t.Fatalf("tenant calls = %+v %+v", ca, cb)
	}
	_, err = svc.GetServiceCall(b, db.ID, ca.ID)
	assertCode(t, err, CodeNotFound)
	_, err = svc.RefreshServiceCall(b, da.ID, ca.ID)
	assertCode(t, err, CodeDeviceNotFound)
	if err := svc.FlushHistory(a); err != nil {
		t.Fatal(err)
	}
	q := HistoryQuery{ModuleInstance: "output:2", Identifier: "brightness", From: time.Now().Add(-time.Minute), To: time.Now().Add(time.Minute), Interval: HistoryIntervalRaw}
	_, err = svc.HistoryTelemetry(b, da.ID, q)
	assertCode(t, err, CodeDeviceNotFound)
	var scopedRows int
	if err := ts.QueryRow(a, "SELECT count(*) FROM iot_telemetry_history WHERE (tenant_id=1 AND did=$1) OR (tenant_id=2 AND did=$2)", da.ID, db.ID).Scan(&scopedRows); err != nil || scopedRows == 0 {
		t.Fatalf("tenant-tagged history rows = %d, %v", scopedRows, err)
	}
	// A malformed cross-tenant row in the asynchronous store must remain invisible.
	// Insert it in the isolated test database to verify that the history query itself scopes the rows.
	now := time.Now().UTC()
	foreignValue := 123.0
	rawStore := NewTimeseriesPG(ts)
	if err := rawStore.AppendHistory(context.Background(), []TelemetryHistoryRow{{TenantID: 1, Did: db.ID, ModuleInstance: q.ModuleInstance, Identifier: q.Identifier, Double: &foreignValue, ObservedAt: now, ReceivedAt: now, Source: access.SourcePush, Reporter: access.ReporterDevice}}); err != nil {
		t.Fatal(err)
	}
	history, err := svc.HistoryTelemetry(b, db.ID, q)
	if err != nil || len(history.Points) != 1 || history.Points[0].Value != 50.0 {
		t.Fatalf("tenant 2 raw history = %+v, %v", history, err)
	}
	q.Interval = HistoryInterval5m
	agg, err := svc.HistoryTelemetry(b, db.ID, q)
	if err != nil || len(agg.Points) != 1 || agg.Points[0].Avg == nil || *agg.Points[0].Avg != 50 {
		t.Fatalf("tenant 2 aggregated history = %+v, %v", agg, err)
	}
	_, err = svc.CreateProduct(context.Background(), CreateProductInput{Code: "no-tenant", AdapterCode: access.ManualCode})
	assertCode(t, err, CodeUnauthorized)
	err = rawStore.AppendHistory(context.Background(), []TelemetryHistoryRow{{Did: db.ID, ObservedAt: now, ReceivedAt: now}})
	assertCode(t, err, CodeInvalidRequest)
	viewer := WithPrincipal(context.Background(), Principal{TenantID: 2, Username: "viewer", Permissions: []string{PermRead}})
	_, _, err = svc.CallService(viewer, db.ID, "output:2", "set_brightness", ServiceCallInput{RequestNo: "viewer", Input: map[string]any{"brightness": 80}})
	assertCode(t, err, CodeForbidden)
	calls, err := svc.ListServiceCalls(viewer, db.ID, 0)
	if err != nil || len(calls) != 1 || calls[0].ID != cb.ID || calls[0].RefreshAllowed {
		t.Fatalf("viewer calls = %+v, %v", calls, err)
	}
}

func TestIntegrationVendorCallAndDesired(t *testing.T) {
	svc, _, _ := integrationService(t)
	ctx := adminContext(1)
	_, a := runtimeDevice(t, svc, ctx, "device-a", access.SimACode, "sending_card", nil)
	_, b := runtimeDevice(t, svc, ctx, "device-b", access.SimBCode, "sending_card", nil)
	if _, err := svc.Simulate(ctx, a.ID, "normal"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.RefreshDevice(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	brightness := access.Point{ModuleInstance: "output:2", Identifier: "brightness", Category: access.Telemetry}
	if got := readback(t, svc, ctx, b.ID, brightness).Value; got != 40.0 {
		t.Fatalf("B initial brightness=%v", got)
	}
	aCall := brightnessCall(t, svc, ctx, a.ID, "config-a", 80)
	if aCall.Status != access.StatusSuccess || aCall.Diagnostic == nil || aCall.Diagnostic.RawRequest["port"] != float64(2) || aCall.Diagnostic.RawRequest["brightness"] != float64(80) {
		t.Fatalf("A call=%+v", aCall)
	}
	if got := readback(t, svc, ctx, a.ID, brightness).Value; got != 80.0 {
		t.Fatalf("A push=%v", got)
	}
	first := brightnessCall(t, svc, ctx, b.ID, "first", 80)
	second := brightnessCall(t, svc, ctx, b.ID, "second", 50)
	if first.Status != access.StatusAccepted || second.Status != access.StatusAccepted || first.CorrelationID == second.CorrelationID || first.Diagnostic == nil || first.Diagnostic.RawRequest["channel"] != float64(1) || first.Diagnostic.RawRequest["light_level"] != float64(204) {
		t.Fatalf("B accepts: %+v %+v", first, second)
	}
	if got := readback(t, svc, ctx, b.ID, brightness).Value; got != 40.0 {
		t.Fatalf("accepted changed B: %v", got)
	}
	second, err := svc.RefreshServiceCall(ctx, b.ID, second.ID)
	if err != nil || second.Status != access.StatusSuccess || second.Diagnostic == nil || second.Diagnostic.RawResponse["light_level"] != float64(128) {
		t.Fatalf("second B call = %+v, %v", second, err)
	}
	first, err = svc.RefreshServiceCall(ctx, b.ID, first.ID)
	if err != nil || first.Status != access.StatusSuccess || first.Diagnostic == nil || first.Diagnostic.RawResponse["light_level"] != float64(204) {
		t.Fatalf("first B call = %+v, %v", first, err)
	}
	if _, err := svc.RefreshDevice(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if got := readback(t, svc, ctx, b.ID, brightness).Value; got != 50.2 {
		t.Fatalf("B readback after reverse retrieval=%v", got)
	}
	brightness.ModuleInstance = "output:1"
	if got := readback(t, svc, ctx, b.ID, brightness).Value; got != 40.0 {
		t.Fatalf("B first output changed=%v", got)
	}
	_, _, err = svc.CallService(ctx, b.ID, "device", "reboot", ServiceCallInput{RequestNo: "unsupported", Input: map[string]any{"reboot_delay": 0}})
	assertCode(t, err, CodeUnsupported)
	if diag := svcDiagnostic(svc, b); diag.SendCount != 2 || diag.ExecutionCount != 2 {
		t.Fatalf("B send/execute = %+v", diag)
	}

	_, sensor := runtimeDevice(t, svc, ctx, "sensor-b", access.SimBCode, "env_sensor", nil)
	if _, err := svc.RefreshDevice(ctx, sensor.ID); err != nil {
		t.Fatal(err)
	}
	property := access.Point{ModuleInstance: "env_sensor", Identifier: "sample_interval", Category: access.Properties}
	if got := readback(t, svc, ctx, sensor.ID, property).Value; got != int64(60) {
		t.Fatalf("initial sample interval=%v", got)
	}
	_, err = svc.SetProperty(ctx, sensor.ID, "device", "hardware_version", PropertyInput{Value: "changed"})
	assertCode(t, err, CodePropertyNotWritable)
	_, err = svc.SetProperty(ctx, sensor.ID, property.ModuleInstance, property.Identifier, PropertyInput{Value: 0})
	assertCode(t, err, CodeInvalidValue)
	set := func(value, version int) (DesiredValue, error) {
		return svc.SetProperty(ctx, sensor.ID, property.ModuleInstance, property.Identifier, PropertyInput{Value: value, ExpectedVersion: version})
	}
	desired, err := set(30, 0)
	if err != nil || desired.DesiredVersion != 1 || desired.SyncState != syncPending {
		t.Fatalf("desired 30=%+v %v", desired, err)
	}
	desired, err = set(30, 0)
	if err != nil || desired.DesiredVersion != 1 {
		t.Fatalf("repeat desired=%+v %v", desired, err)
	}
	_, err = set(15, 0)
	assertCode(t, err, CodeConflict)
	for i := 0; i < 2; i++ {
		observation, err := svc.SyncDesired(ctx, sensor.ID)
		if err != nil || observation.Diagnostic.RawRequest["interval_ms"] != 30000 || observation.Diagnostic.ConfigApplyCount != 1 {
			t.Fatalf("sync 30=%+v, %v", observation, err)
		}
	}
	latest, err := svc.ListDesired(ctx, sensor.ID)
	if err != nil || len(latest) != 1 || latest[0].SyncState != syncDone || latest[0].Value != json.Number("30") || readback(t, svc, ctx, sensor.ID, property).Value != int64(30) {
		t.Fatalf("confirmed 30: %+v, %v", latest, err)
	}
	desired, err = set(15, 1)
	if err != nil || desired.DesiredVersion != 2 || desired.SyncState != syncPending {
		t.Fatalf("desired 15=%+v %v", desired, err)
	}
	if _, err := svc.Simulate(ctx, sensor.ID, "replay"); err != nil {
		t.Fatal(err)
	}
	latest, err = svc.ListDesired(ctx, sensor.ID)
	if err != nil || len(latest) != 1 || latest[0].DesiredVersion != 2 || latest[0].SyncState == syncDone {
		t.Fatalf("old readback overwrote desired: %+v %v", latest, err)
	}
	if observation, err := svc.SyncDesired(ctx, sensor.ID); err != nil || observation.Diagnostic.ConfigApplyCount != 2 {
		t.Fatalf("sync 15: %+v %v", observation, err)
	}
	latest, err = svc.ListDesired(ctx, sensor.ID)
	if err != nil || len(latest) != 1 || latest[0].SyncState != syncDone || readback(t, svc, ctx, sensor.ID, property).Value != int64(15) {
		t.Fatalf("confirmed 15: %+v, %v", latest, err)
	}
}

func TestIntegrationFirstDesiredSyncForEachAdapter(t *testing.T) {
	svc, _, _ := integrationService(t)
	ctx := adminContext(1)
	property := access.Point{ModuleInstance: "env_sensor", Identifier: "sample_interval", Category: access.Properties}
	for _, scenario := range []struct {
		code, adapter, rawField string
		rawSeconds              int
	}{{"sensor-a", access.SimACode, "interval_s", 30}, {"sensor-b", access.SimBCode, "interval_ms", 30000}} {
		t.Run(scenario.adapter, func(t *testing.T) {
			_, device := runtimeDevice(t, svc, ctx, scenario.code, scenario.adapter, "env_sensor", nil)
			if scenario.adapter == access.SimACode {
				if _, err := svc.Simulate(ctx, device.ID, "normal"); err != nil {
					t.Fatal(err)
				}
			} else if _, err := svc.RefreshDevice(ctx, device.ID); err != nil {
				t.Fatal(err)
			}
			desired, err := svc.SetProperty(ctx, device.ID, property.ModuleInstance, property.Identifier, PropertyInput{Value: json.Number("30"), ExpectedVersion: 0})
			if err != nil || desired.SyncState != syncPending || desired.DesiredVersion != 1 || desired.SyncedAt != nil {
				t.Fatalf("first desired write = %+v, %v", desired, err)
			}
			if got := readback(t, svc, ctx, device.ID, property); got.Value != int64(60) {
				t.Fatalf("desired write changed reported value before sync: %+v", got)
			}
			observation, err := svc.SyncDesired(ctx, device.ID)
			if err != nil || observation.Updated != 1 || observation.Diagnostic.ConfigApplyCount != 1 || observation.Diagnostic.RawRequest[scenario.rawField] != scenario.rawSeconds {
				t.Fatalf("first desired sync = %+v, %v", observation, err)
			}
			rows, err := svc.ListDesired(ctx, device.ID)
			if err != nil || len(rows) != 1 || rows[0].SyncState != syncDone || rows[0].DesiredVersion != 1 || rows[0].SyncedAt == nil {
				t.Fatalf("persisted desired after first sync = %+v, %v", rows, err)
			}
			got := readback(t, svc, ctx, device.ID, property)
			if got.Value != int64(30) || got.Source != access.SourceCommandReadback || got.ReceivedAt == nil || !rows[0].SyncedAt.Equal(*got.ReceivedAt) {
				t.Fatalf("readback after first sync = %+v", got)
			}
		})
	}
}

func TestIntegrationDesiredReadbackDriftAfterRestart(t *testing.T) {
	svc, pool, _ := integrationService(t)
	ctx := adminContext(1)
	_, device := runtimeDevice(t, svc, ctx, "sensor-restart", access.SimBCode, "env_sensor", nil)
	property := access.Point{ModuleInstance: "env_sensor", Identifier: "sample_interval", Category: access.Properties}
	readDesired := func() DesiredValue {
		t.Helper()
		rows, err := svc.ListDesired(ctx, device.ID)
		if err != nil || len(rows) != 1 {
			t.Fatalf("desired values = %+v %v, want 1 row", rows, err)
		}
		return rows[0]
	}
	if _, err := svc.RefreshDevice(ctx, device.ID); err != nil {
		t.Fatal(err)
	}
	baseline := readback(t, svc, ctx, device.ID, property)
	if baseline.Value != int64(60) || baseline.ObservedAt == nil {
		t.Fatalf("before sync: actual=%+v, want 60", baseline)
	}
	if _, err := svc.SetProperty(ctx, device.ID, property.ModuleInstance, property.Identifier, PropertyInput{Value: 30, ExpectedVersion: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SyncDesired(ctx, device.ID); err != nil {
		t.Fatal(err)
	}
	confirmed := readDesired()
	if value := readback(t, svc, ctx, device.ID, property).Value; value != int64(30) || confirmed.SyncState != syncDone || confirmed.DesiredVersion != 1 || confirmed.SyncedAt == nil {
		t.Fatalf("before restart: actual=%v, desired=%+v", value, confirmed)
	}
	t.Logf("before restart: actual=30 desired=30 version=1 state=%d", confirmed.SyncState)

	bound, err := svc.bindDevice(ctx, device.ID)
	if err != nil {
		t.Fatal(err)
	}
	report := func(value int, observedAt time.Time, version *int) Observation {
		t.Helper()
		observation, err := svc.applyReport(ctx, bound, access.Report{Target: bound.target, Outcome: access.ObservationComplete, Samples: []access.Sample{{
			Point: property, Value: value, Source: access.SourceQuery, Reporter: access.ReporterDevice, ObservedAt: observedAt, ReceivedAt: time.Now(), AppliedVersion: version,
		}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return observation
	}
	if got := report(60, *baseline.ObservedAt, nil); got.Updated != 0 {
		t.Fatalf("late older mismatched sample updated latest: %+v", got)
	}
	if got := readDesired(); got.SyncState != syncDone || got.SyncedAt == nil || !got.SyncedAt.Equal(*confirmed.SyncedAt) {
		t.Fatalf("late older sample invalidated sync: %+v", got)
	}

	registry, err := access.NewRegistry(access.NewSimB())
	if err != nil {
		t.Fatal(err)
	}
	svc.SetAdapters(registry)
	// Force only the shadow downgrade to fail. The latest property must roll back with it.
	if _, err := pool.Exec(ctx, "ALTER TABLE iot_device_desired ADD CONSTRAINT test_reject_config_drift CHECK (sync_reason <> 'value_mismatch') NOT VALID"); err != nil {
		t.Fatal(err)
	}
	_, syncErr := svc.RefreshDevice(ctx, device.ID)
	if _, err := pool.Exec(ctx, "ALTER TABLE iot_device_desired DROP CONSTRAINT test_reject_config_drift"); err != nil {
		t.Fatal(err)
	}
	if syncErr == nil {
		t.Errorf("drift constraint did not abort the paired update")
	}
	if value := readback(t, svc, ctx, device.ID, property).Value; value != int64(30) {
		t.Errorf("actual after failed paired update = %v, want 30", value)
	}

	if _, err := svc.RefreshDevice(ctx, device.ID); err != nil {
		t.Fatal(err)
	}
	actual := readback(t, svc, ctx, device.ID, property)
	drift := readDesired()
	t.Logf("after restart and refresh: actual=%v desired=%v version=%d state=%d reason=%q", actual.Value, drift.Value, drift.DesiredVersion, drift.SyncState, drift.SyncReason)
	if actual.Value != int64(60) || actual.Source != access.SourceQuery || drift.SyncState != syncFailed || drift.SyncReason != "value_mismatch" || drift.DesiredVersion != 1 || drift.Value != json.Number("30") || drift.SyncedAt != nil {
		t.Fatalf("fresh unversioned readback must invalidate the previous sync: actual=%+v desired=%+v", actual, drift)
	}
	observation, err := svc.SyncDesired(ctx, device.ID)
	if err != nil || observation.Diagnostic.ConfigApplyCount != 1 {
		t.Fatalf("sync after restart = %+v %v", observation, err)
	}
	recovered := readDesired()
	if value := readback(t, svc, ctx, device.ID, property).Value; value != int64(30) || recovered.SyncState != syncDone || recovered.DesiredVersion != 1 || recovered.SyncReason != "" || recovered.SyncedAt == nil {
		t.Fatalf("recovered: actual=%v desired=%+v", value, recovered)
	}
	t.Logf("after resync: actual=30 desired=30 version=1 state=%d", recovered.SyncState)

	if _, err := svc.RefreshDevice(ctx, device.ID); err != nil {
		t.Fatal(err)
	}
	if got := readDesired(); got.SyncState != syncDone || got.SyncedAt == nil || !got.SyncedAt.Equal(*recovered.SyncedAt) {
		t.Fatalf("unversioned same value changed the confirmation time: %+v", got)
	}
	if _, err := svc.SetProperty(ctx, device.ID, property.ModuleInstance, property.Identifier, PropertyInput{Value: 15, ExpectedVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if got := report(15, time.Now(), nil); got.Updated != 1 {
		t.Fatalf("fresh report without version = %+v", got)
	}
	if got := readDesired(); got.DesiredVersion != 2 || got.SyncState != syncPending || got.SyncedAt != nil {
		t.Fatalf("unversioned same value confirmed new desired: %+v", got)
	}
	version := 1
	if got := report(15, time.Now(), &version); got.Updated != 1 {
		t.Fatalf("fresh report with prior version = %+v", got)
	}
	if got := readDesired(); got.DesiredVersion != 2 || got.SyncState != syncFailed || got.SyncReason != "version_mismatch" || got.SyncedAt != nil {
		t.Fatalf("same value from older version confirmed new desired: %+v", got)
	}
	if _, err := svc.SyncDesired(ctx, device.ID); err != nil {
		t.Fatal(err)
	}
	if got := readDesired(); got.SyncState != syncDone || got.DesiredVersion != 2 {
		t.Fatalf("version 2 confirmation = %+v", got)
	}
	if got := report(30, time.Now(), &version); got.Updated != 1 {
		t.Fatalf("fresh report of a reverted device config = %+v", got)
	}
	if got := readDesired(); got.DesiredVersion != 2 || got.SyncState != syncFailed || got.SyncReason != "value_mismatch" || got.SyncedAt != nil {
		t.Fatalf("fresh mismatching value with an older version did not revoke sync: %+v", got)
	}

}

func svcDiagnostic(svc *Service, d Device) access.Diagnostic {
	adapter, _ := svc.adapters.Lookup(d.AdapterCode)
	return adapter.Diagnostic(targetFor(d, d.TenantID))
}

func TestIntegrationRequestDedupAndLateReceipt(t *testing.T) {
	svc, pool, ts := integrationService(t)
	second := NewService(NewPostgresStore(pool), NewTimeseriesPG(ts), svc.models)
	second.SetAdapters(svc.adapters)
	t.Cleanup(second.Close)
	ctx := adminContext(1)
	p, dev := runtimeDevice(t, svc, ctx, "concurrent", access.SimBCode, "sending_card", nil)
	var wg sync.WaitGroup
	type result struct {
		call    ServiceCall
		created bool
		err     error
	}
	out := make(chan result, 8)
	for i := 0; i < cap(out); i++ {
		server := svc
		if i%2 == 1 {
			server = second
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			call, created, err := server.CallService(ctx, dev.ID, "output:2", "set_brightness", ServiceCallInput{RequestNo: "duplicate", Input: map[string]any{"brightness": json.Number("80.0")}})
			out <- result{call, created, err}
		}()
	}
	wg.Wait()
	close(out)
	var id int64
	createdCount := 0
	for result := range out {
		if result.err != nil {
			t.Fatal(result.err)
		}
		if id == 0 {
			id = result.call.ID
		}
		if result.call.ID != id {
			t.Fatalf("duplicate request returned %d, expected %d", result.call.ID, id)
		}
		if result.created {
			createdCount++
		}
	}
	if createdCount != 1 || svcDiagnostic(svc, dev).SendCount != 1 {
		t.Fatalf("duplicate sent: %d %+v", createdCount, svcDiagnostic(svc, dev))
	}
	_, _, err := svc.CallService(ctx, dev.ID, "output:2", "set_brightness", ServiceCallInput{RequestNo: "duplicate", Input: map[string]any{"brightness": 70}})
	assertCode(t, err, CodeConflict)
	if _, err := pool.Exec(ctx, "UPDATE iot_service_call SET started_at=started_at-interval '1 minute' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	call, err := svc.GetServiceCall(ctx, dev.ID, id)
	if err != nil || call.Status != callTimeout || call.TimedOutAt == nil {
		t.Fatalf("timeout=%+v %v", call, err)
	}
	b, err := svc.bindDevice(ctx, dev.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.persistCallResult(ctx, b, call, access.ServiceResult{Receipt: access.Receipt{CallRef: access.CallRef{Target: b.target, RequestNo: call.RequestNo, CorrelationID: "invalid"}, Status: access.StatusSuccess}})
	assertCode(t, err, CodeConflict)
	unchanged, err := svc.GetServiceCall(ctx, dev.ID, id)
	if err != nil || unchanged.Status != callTimeout || unchanged.CorrelationID != call.CorrelationID {
		t.Fatalf("invalid receipt affected call: %+v %v", unchanged, err)
	}
	call, err = svc.RefreshServiceCall(ctx, dev.ID, id)
	if err != nil || call.Status != access.StatusSuccess || call.TimedOutAt == nil || call.Diagnostic == nil || call.Diagnostic.ExecutionCount != 1 {
		t.Fatalf("late result=%+v %v", call, err)
	}
	if _, err = svc.RefreshServiceCall(ctx, dev.ID, id); err != nil || svcDiagnostic(svc, dev).ExecutionCount != 1 {
		t.Fatalf("refresh final result executed again: %v", err)
	}
	lost := brightnessCall(t, svc, ctx, dev.ID, "lost", 70)
	registry, err := access.NewRegistry(access.NewSimB())
	if err != nil {
		t.Fatal(err)
	}
	svc.SetAdapters(registry)
	lost, err = svc.RefreshServiceCall(ctx, dev.ID, lost.ID)
	if err != nil || lost.ErrorCode != "result_unavailable" || svcDiagnostic(svc, dev).SendCount != 0 {
		t.Fatalf("restart loss=%+v %v", lost, err)
	}
	if err := svc.DeleteDevice(ctx, dev.ID); err != nil {
		t.Fatal(err)
	}
	renewed, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: p.ID, SN: dev.SN, Name: dev.Name})
	if err != nil || renewed.ID == dev.ID {
		t.Fatalf("renewed=%+v %v", renewed, err)
	}
	_, _, err = svc.CallService(ctx, renewed.ID, "output:2", "set_brightness", ServiceCallInput{RequestNo: "duplicate", Input: map[string]any{"brightness": 80}})
	assertCode(t, err, CodeConflict)
	_, err = svc.RefreshServiceCall(ctx, dev.ID, id)
	assertCode(t, err, CodeDeviceNotFound)
}

func TestIntegrationModelResetAndParamsSerialize(t *testing.T) {
	svc, _, _ := integrationService(t)
	ctx := adminContext(1)
	p, root := runtimeDevice(t, svc, ctx, "model-serial", access.SimACode, "sending_card", nil)
	child, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: p.ID, SN: "model-child", Name: "child", ParentID: &root.ID})
	if err != nil {
		t.Fatal(err)
	}
	if child.RootID != root.ID {
		t.Fatalf("child root = %d, want %d", child.RootID, root.ID)
	}
	if _, err := svc.EditThingModel(ctx, p.ID, ThingModelEditInput{Op: "add", Kind: "service", ModuleID: "output", Identifier: "calibrate", Name: testNames("calibrate", "calibrate", "calibrate"), CallType: "sync"}); err != nil {
		t.Fatal(err)
	}
	_, caps, err := svc.DeviceAttributes(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, capability := range caps {
		if capability.Category == access.Services && capability.ModuleInstance == "output:2" && capability.Identifier == "calibrate" {
			found = true
			if capability.Supported || capability.Allowed || capability.Reason != "unsupported" {
				t.Fatalf("custom service unexpectedly executable: %+v", capability)
			}
		}
	}
	if !found {
		t.Fatal("custom service capability is missing")
	}
	unsupported, _, err := svc.CallService(ctx, child.ID, "output:2", "calibrate", ServiceCallInput{RequestNo: "calibrate"})
	assertCode(t, err, CodeUnsupported)
	if unsupported.ID != 0 || svcDiagnostic(svc, child).SendCount != 0 {
		t.Fatalf("unsupported service sent: %+v", unsupported)
	}
	call := brightnessCall(t, svc, ctx, child.ID, "child-output", 80)
	if call.RootDid != root.ID || call.Did != child.ID {
		t.Fatalf("call routing = %+v", call)
	}
	before := readback(t, svc, ctx, child.ID, access.Point{Category: access.Telemetry, ModuleInstance: "output:2", Identifier: "brightness"})
	if before.Value != 80.0 {
		t.Fatalf("child row = %+v", before)
	}
	errors := make(chan error, 2)
	go func() {
		params := map[string]any{"outputCount": 1}
		_, err := svc.UpdateProduct(ctx, p.ID, UpdateProductInput{Params: &params})
		errors <- err
	}()
	go func() { _, err := svc.ResetThingModel(ctx, p.ID); errors <- err }()
	for range 2 {
		if err := <-errors; err != nil {
			t.Fatal(err)
		}
	}
	detail, err := svc.ModelDetail(ctx, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range detail.Modules {
		if m.ModuleID == "output" && (len(m.ExpandedInstances) != 1 || m.ExpandedInstances[0] != "output:1") {
			t.Fatalf("serialized model/params = %+v", m.ExpandedInstances)
		}
	}
	_, latest, err := svc.GetDevice(ctx, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range latest {
		if v.ModuleInstance == "output:2" {
			t.Fatalf("removed output remains in latest responses: %+v", v)
		}
	}
	_, _, err = svc.CallService(ctx, child.ID, "output:01", "set_brightness", ServiceCallInput{RequestNo: "bad-port", Input: map[string]any{"brightness": 80}})
	assertCode(t, err, CodeUnknownService)
	_, _, err = svc.CallService(ctx, child.ID, "output:2", "set_brightness", ServiceCallInput{RequestNo: "removed-port", Input: map[string]any{"brightness": 80}})
	assertCode(t, err, CodeUnknownService)
	_, _, err = svc.CallService(ctx, child.ID, "output:1", "calibrate", ServiceCallInput{RequestNo: "removed-function"})
	assertCode(t, err, CodeUnknownService)
}
