package iot

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"go-ai-baseline/internal/access"
	"go-ai-baseline/internal/migrate"
	"go-ai-baseline/internal/thingmodel"
)

// 真实 PG 集成测试：需同时设置 TEST_DATABASE_URL 与 TEST_TIMESERIES_URL，会清空两个库的 public schema。
func integrationService(t *testing.T) (*Service, *pgxpool.Pool, *pgxpool.Pool) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	tsURL := os.Getenv("TEST_TIMESERIES_URL")
	if url == "" || tsURL == "" {
		t.Skip("TEST_DATABASE_URL or TEST_TIMESERIES_URL not set; skipping integration test")
	}
	ctx := adminContext(1)
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect business: %v", err)
	}
	t.Cleanup(pool.Close)
	tsPool, err := pgxpool.New(ctx, tsURL)
	if err != nil {
		t.Fatalf("connect timeseries: %v", err)
	}
	t.Cleanup(tsPool.Close)
	for _, p := range []*pgxpool.Pool{pool, tsPool} {
		if _, err := p.Exec(ctx, `DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public`); err != nil {
			t.Fatalf("reset schema: %v", err)
		}
	}
	if _, err := migrate.RunBusiness(ctx, pool); err != nil {
		t.Fatalf("migrate business: %v", err)
	}
	if _, err := migrate.RunTimeseries(ctx, tsPool); err != nil {
		t.Fatalf("migrate timeseries: %v", err)
	}
	reg, err := thingmodel.LoadEmbedded()
	if err != nil {
		t.Fatalf("load thing models: %v", err)
	}
	svc := NewService(NewPostgresStore(pool), NewTimeseriesPG(tsPool), reg)
	adapters, err := access.NewRegistry(access.NewSimA(), access.NewSimB())
	if err != nil {
		t.Fatal(err)
	}
	svc.SetAdapters(adapters)
	t.Cleanup(svc.Close)
	return svc, pool, tsPool
}

// 取前天 UTC 正午，样本及次日对照点都在压缩和清理窗口之前，查询窗口也不会跨日。
func historyTestBase() time.Time {
	day := time.Now().UTC().AddDate(0, 0, -2)
	return time.Date(day.Year(), day.Month(), day.Day(), 12, 0, 0, 0, time.UTC)
}

func TestIntegrationDeviceTreeAndTelemetry(t *testing.T) {
	svc, pool, tsPool := integrationService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual",
		Code: "env-demo", Name: "Env Demo", TemplateID: "env_sensor",
	})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	if product.ModelID != product.Code {
		t.Fatalf("product.ModelID = %q, want product code %q (1:1)", product.ModelID, product.Code)
	}
	var storedModelID, storedModelName string
	if err := pool.QueryRow(ctx, `SELECT model_id, definition->'model'->'name'->>'en' FROM iot_thing_model WHERE product_id = $1`,
		product.ID).Scan(&storedModelID, &storedModelName); err != nil {
		t.Fatalf("query product thing model: %v", err)
	}
	if storedModelID != product.Code || storedModelName != "Environment sensor" {
		t.Fatalf("stored thing model = (%q, %q), want model id = code and template content", storedModelID, storedModelName)
	}
	if _, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "env-demo", Name: "dup", TemplateID: "env_sensor"}); err == nil {
		t.Fatal("duplicate product code should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeConflict {
			t.Fatalf("duplicate product err = %v, want conflict", err)
		}
	}

	root, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "gateway-1", SN: "SN-ROOT"})
	if err != nil {
		t.Fatalf("CreateDevice root: %v", err)
	}
	if root.RootID != root.ID {
		t.Fatalf("root.RootID = %d, want %d", root.RootID, root.ID)
	}

	child, err := svc.CreateDevice(ctx, CreateDeviceInput{
		ProductID: product.ID, Name: "sensor-1", SN: "SN-CHILD", ParentID: &root.ID,
	})
	if err != nil {
		t.Fatalf("CreateDevice child: %v", err)
	}
	if child.RootID != root.ID {
		t.Fatalf("child.RootID = %d, want %d", child.RootID, root.ID)
	}

	if _, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dup", SN: "SN-CHILD"}); err == nil {
		t.Fatal("duplicate sn should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeConflict {
			t.Fatalf("duplicate sn err = %v, want conflict", err)
		}
	}
	if _, err := svc.CreateDevice(ctx, CreateDeviceInput{
		ProductID: product.ID, Name: "orphan", SN: "SN-ORPHAN", ParentID: new(int64),
	}); err == nil {
		t.Fatal("missing parent should fail")
	}

	observed := historyTestBase()
	applied, err := svc.reportManualAt(ctx, child.ID, []TelemetryInput{
		{ModuleInstance: "env_sensor", Identifier: "temperature", Value: 23.5},
		{ModuleInstance: "device", Identifier: "online", Value: true},
	}, observed)
	if err != nil || applied != 2 {
		t.Fatalf("ReportTelemetry = %d, %v; want 2, nil", applied, err)
	}
	// 再上报一次（距上次 10 分钟且 temperature 改变），验证最新值 upsert 与历史追加。
	later := observed.Add(10 * time.Minute)
	if _, err := svc.reportManualAt(ctx, child.ID, []TelemetryInput{
		{ModuleInstance: "env_sensor", Identifier: "temperature", Value: 24.25},
	}, later); err != nil {
		t.Fatalf("second ReportTelemetry: %v", err)
	}

	_, values, err := svc.GetDevice(ctx, child.ID)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	got := map[string]any{}
	for _, v := range values {
		got[v.ModuleInstance+"."+v.Identifier] = v.Value
	}
	if got["env_sensor.temperature"] != 24.25 {
		t.Fatalf("latest temperature = %v, want 24.25", got["env_sensor.temperature"])
	}
	if got["device.online"] != true {
		t.Fatalf("latest online = %v, want true", got["device.online"])
	}
	if len(values) != 2 {
		t.Fatalf("latest rows = %d, want 2", len(values))
	}

	if err := svc.FlushHistory(ctx); err != nil {
		t.Fatalf("FlushHistory: %v", err)
	}
	var historyRows int
	if err := tsPool.QueryRow(ctx, `SELECT count(*) FROM iot_telemetry_history WHERE did = $1 AND identifier = 'temperature'`,
		child.ID).Scan(&historyRows); err != nil {
		t.Fatal(err)
	}
	if historyRows != 2 {
		t.Fatalf("temperature history rows = %d, want 2", historyRows)
	}

	// device.online 的 history.mode=1 也写历史；firmware_version 未上报无历史。
	if _, err := svc.ReportTelemetry(ctx, child.ID, []TelemetryInput{
		{ModuleInstance: "device", Identifier: "firmware_version", Value: "1.2.3"},
	}); err != nil {
		t.Fatalf("report firmware_version: %v", err)
	}
	if _, err := svc.ReportTelemetry(ctx, child.ID, []TelemetryInput{
		{ModuleInstance: "env_sensor", Identifier: "humidity", Value: "not-a-number"},
	}); err == nil {
		t.Fatal("wrong value type should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeInvalidValue {
			t.Fatalf("wrong value type err = %v, want invalid_value", err)
		}
	}
}

func TestIntegrationGetDeviceNotFound(t *testing.T) {
	svc, _, _ := integrationService(t)
	_, _, err := svc.GetDevice(adminContext(1), 999999)
	if err == nil {
		t.Fatal("expected not found")
	}
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeDeviceNotFound {
		t.Fatalf("err = %v, want device_not_found", err)
	}
}

func TestIntegrationHistoryPolicyAndQueries(t *testing.T) {
	svc, _, _ := integrationService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "env-hist", Name: "Env Hist", TemplateID: "env_sensor"})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "hist-dev", SN: "SN-HIST"})
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	base := historyTestBase()
	at := func(sec int) *time.Time {
		observed := base.Add(time.Duration(sec) * time.Second)
		return &observed
	}
	report := func(module, id string, value any, sec int) {
		t.Helper()
		if _, err := svc.reportManualAt(ctx, dev.ID, []TelemetryInput{{
			ModuleInstance: module, Identifier: id, Value: value}}, *at(sec)); err != nil {
			t.Fatalf("ReportTelemetry(%s.%s, %v): %v", module, id, value, err)
		}
		if err := svc.FlushHistory(ctx); err != nil {
			t.Fatalf("FlushHistory: %v", err)
		}
	}
	history := func(module, id string, from, to time.Time) HistoryResult {
		t.Helper()
		res, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
			ModuleInstance: module, Identifier: id, From: from, To: to,
		})
		if err != nil {
			t.Fatalf("HistoryTelemetry(%s.%s): %v", module, id, err)
		}
		return res
	}
	countHistory := func(module, identifier string) int {
		t.Helper()
		return len(history(module, identifier, base.Add(-time.Hour), base.Add(2*time.Hour)).Points)
	}

	// mode=2 signal_strength: 900-second interval; temperature uses mode=1.
	report("device", "signal_strength", -80, 0)
	report("device", "signal_strength", -79, 899)
	if got := countHistory("device", "signal_strength"); got != 1 {
		t.Fatalf("signal history within interval = %d, want 1", got)
	}
	report("device", "signal_strength", -78, 900)
	if got := countHistory("device", "signal_strength"); got != 2 {
		t.Fatalf("signal history at interval = %d, want 2", got)
	}
	report("env_sensor", "temperature", 20.0, 0)
	report("env_sensor", "temperature", 20.0, 299)
	report("env_sensor", "temperature", 20.5, 300)

	// mode=1（online）：值变化才追加；最新值始终刷新。
	report("device", "online", true, 0)
	report("device", "online", true, 5)
	if got := countHistory("device", "online"); got != 1 {
		t.Fatalf("online history unchanged = %d, want 1", got)
	}
	report("device", "online", false, 10)
	report("device", "online", false, 15)
	if got := countHistory("device", "online"); got != 2 {
		t.Fatalf("online history after change = %d, want 2", got)
	}

	// mode=1（firmware_version）：文本值同样按变化判断。
	report("device", "firmware_version", "1.0.0", 0)
	report("device", "firmware_version", "1.0.0", 1)
	report("device", "firmware_version", "1.0.1", 2)
	if got := countHistory("device", "firmware_version"); got != 2 {
		t.Fatalf("firmware_version history = %d, want 2", got)
	}

	// 最新值仍是最新一次上报。
	_, latest, err := svc.GetDevice(ctx, dev.ID)
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	gotLatest := map[string]any{}
	for _, v := range latest {
		gotLatest[v.ModuleInstance+"."+v.Identifier] = v.Value
	}
	if gotLatest["env_sensor.temperature"] != 20.5 || gotLatest["device.online"] != false {
		t.Fatalf("latest = %v", gotLatest)
	}

	// 历史查询：raw 按时间升序返回。
	res := history("env_sensor", "temperature", base.Add(-time.Hour), base.Add(2*time.Hour))
	if res.Interval != HistoryIntervalRaw || len(res.Points) != 2 ||
		res.Points[0].Value != 20.0 || res.Points[1].Value != 20.5 {
		t.Fatalf("temperature history = %+v, want [20.0, 20.5]", res)
	}
	if res.Points[0].T >= res.Points[1].T {
		t.Fatalf("history not ordered asc: %+v", res.Points)
	}

	// 时间窗过滤：从第 5 分钟开始，包含起点。
	res = history("env_sensor", "temperature", base.Add(5*time.Minute), base.Add(2*time.Hour))
	if len(res.Points) != 1 || res.Points[0].Value != 20.5 {
		t.Fatalf("temperature history from = %+v, want only 20.5", res)
	}

	// 设备更新：名称与生命周期状态持久化。
	name := "  hist-dev-renamed "
	state := LifecycleDisabled
	updated, err := svc.UpdateDevice(ctx, dev.ID, UpdateDeviceInput{Name: &name, LifecycleState: &state})
	if err != nil {
		t.Fatalf("UpdateDevice: %v", err)
	}
	if updated.Name != "hist-dev-renamed" || updated.LifecycleState != LifecycleDisabled {
		t.Fatalf("updated = %+v", updated)
	}
	reloaded, _, err := svc.GetDevice(ctx, dev.ID)
	if err != nil {
		t.Fatalf("GetDevice after update: %v", err)
	}
	if reloaded.Name != "hist-dev-renamed" || reloaded.LifecycleState != LifecycleDisabled {
		t.Fatalf("reloaded = %+v", reloaded)
	}
	if _, err := svc.UpdateDevice(ctx, 999999, UpdateDeviceInput{Name: &name}); err == nil {
		t.Fatal("UpdateDevice missing should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeDeviceNotFound {
			t.Fatalf("UpdateDevice missing err = %v, want device_not_found", err)
		}
	}
}

func TestIntegrationUpdateAndDelete(t *testing.T) {
	svc, pool, tsPool := integrationService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "env-del", Name: "Env Del", TemplateID: "env_sensor"})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	root, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "root", SN: "SN-DEL-ROOT"})
	if err != nil {
		t.Fatalf("CreateDevice root: %v", err)
	}
	child, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "child", SN: "SN-DEL-CHILD", ParentID: &root.ID})
	if err != nil {
		t.Fatalf("CreateDevice child: %v", err)
	}
	if _, err := svc.ReportTelemetry(ctx, child.ID, []TelemetryInput{
		{ModuleInstance: "env_sensor", Identifier: "temperature", Value: 21.5},
	}); err != nil {
		t.Fatalf("ReportTelemetry: %v", err)
	}
	if err := svc.FlushHistory(ctx); err != nil {
		t.Fatalf("FlushHistory: %v", err)
	}

	// 产品更新：名称/描述生效，code 与 modelId 保持。
	name := "  Env Del Renamed  "
	desc := "  更新后的描述  "
	updated, err := svc.UpdateProduct(ctx, product.ID, UpdateProductInput{Name: &name, Description: &desc})
	if err != nil {
		t.Fatalf("UpdateProduct: %v", err)
	}
	if updated.Name != "Env Del Renamed" || updated.Description != "更新后的描述" || updated.Code != "env-del" || updated.ModelID != "env-del" {
		t.Fatalf("updated product = %+v", updated)
	}
	if _, err := svc.UpdateProduct(ctx, 999999, UpdateProductInput{Name: &name}); err == nil {
		t.Fatal("UpdateProduct missing should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeProductNotFound {
			t.Fatalf("UpdateProduct missing err = %v, want product_not_found", err)
		}
	}

	// 产品下有设备时拒绝删除。
	if err := svc.DeleteProduct(ctx, product.ID); err == nil {
		t.Fatal("DeleteProduct with devices should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeConflict {
			t.Fatalf("DeleteProduct with devices err = %v, want conflict", err)
		}
	}

	// 有子设备的父设备拒绝删除。
	if err := svc.DeleteDevice(ctx, root.ID); err == nil {
		t.Fatal("DeleteDevice with children should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeConflict {
			t.Fatalf("DeleteDevice with children err = %v, want conflict", err)
		}
	}

	// 叶子设备删除成功：业务库设备与最新值删除，时序库历史保留到保留期。
	if err := svc.DeleteDevice(ctx, child.ID); err != nil {
		t.Fatalf("DeleteDevice child: %v", err)
	}
	var latestRows, historyRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM iot_telemetry_latest WHERE did = $1`, child.ID).Scan(&latestRows); err != nil {
		t.Fatal(err)
	}
	if err := tsPool.QueryRow(ctx, `SELECT count(*) FROM iot_telemetry_history WHERE did = $1`, child.ID).Scan(&historyRows); err != nil {
		t.Fatal(err)
	}
	if latestRows != 0 || historyRows == 0 {
		t.Fatalf("child telemetry after delete = latest %d, history %d; want latest 0 and history kept", latestRows, historyRows)
	}
	if err := svc.DeleteDevice(ctx, child.ID); err == nil {
		t.Fatal("DeleteDevice twice should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeDeviceNotFound {
			t.Fatalf("DeleteDevice twice err = %v, want device_not_found", err)
		}
	}

	// 删掉根设备后产品可删，产品名变更同步反映在设备查询里。
	if err := svc.DeleteDevice(ctx, root.ID); err != nil {
		t.Fatalf("DeleteDevice root: %v", err)
	}
	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "root-2", SN: "SN-DEL-ROOT2"})
	if err != nil {
		t.Fatalf("CreateDevice root-2: %v", err)
	}
	if dev.ProductName != "Env Del Renamed" {
		t.Fatalf("device.ProductName = %q, want updated product name", dev.ProductName)
	}
	if err := svc.DeleteDevice(ctx, dev.ID); err != nil {
		t.Fatalf("DeleteDevice root-2: %v", err)
	}
	if err := svc.DeleteProduct(ctx, product.ID); err != nil {
		t.Fatalf("DeleteProduct: %v", err)
	}
	var modelRows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM iot_thing_model WHERE product_id = $1`, product.ID).Scan(&modelRows); err != nil {
		t.Fatal(err)
	}
	if modelRows != 0 {
		t.Fatalf("thing model rows after product delete = %d, want 0", modelRows)
	}
	if err := svc.DeleteProduct(ctx, product.ID); err == nil {
		t.Fatal("DeleteProduct twice should fail")
	} else {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeProductNotFound {
			t.Fatalf("DeleteProduct twice err = %v, want product_not_found", err)
		}
	}
}

func TestIntegrationProductParamsAndMultiInstance(t *testing.T) {
	svc, pool, _ := integrationService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual",
		Code: "screen-demo", Name: "Screen Demo", TemplateID: "sending_card",
		Params: map[string]any{"outputCount": 2, "maxResolutionWidth": json.Number("3840")},
	})
	if err != nil {
		t.Fatalf("CreateProduct(screen): %v", err)
	}
	if got := paramInt(product.Params["outputCount"]); got != 2 {
		t.Fatalf("product params = %#v, want outputCount 2", product.Params)
	}
	var storedCount, storedWidth string
	if err := pool.QueryRow(ctx, `SELECT params->>'outputCount', params->>'maxResolutionWidth' FROM iot_product WHERE id = $1`,
		product.ID).Scan(&storedCount, &storedWidth); err != nil {
		t.Fatalf("query product params: %v", err)
	}
	if storedCount != "2" || storedWidth != "3840" {
		t.Fatalf("stored params = (%q, %q), want outputCount 2 and maxResolutionWidth", storedCount, storedWidth)
	}
	if _, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual",
		Code: "screen-bad", Name: "Bad", TemplateID: "sending_card", Params: map[string]any{"outputCount": 17},
	}); errorCode(err) != CodeInvalidRequest {
		t.Fatalf("CreateProduct(bad params) error = %v, want invalid_request", err)
	}

	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "screen-1", SN: "SC-DB-1"})
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{
		{ModuleInstance: "output:2", Identifier: "brightness", Value: json.Number("50")},
	}); err != nil {
		t.Fatalf("ReportTelemetry(output:2): %v", err)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{
		{ModuleInstance: "output:3", Identifier: "brightness", Value: json.Number("50")},
	}); errorCode(err) != CodeUnknownTelemetry {
		t.Fatalf("ReportTelemetry(output:3) error = %v, want unknown_telemetry", err)
	}
	_, latest, err := svc.GetDevice(ctx, dev.ID)
	if err != nil || len(latest) != 1 || latest[0].ModuleInstance != "output:2" || latest[0].Identifier != "brightness" {
		t.Fatalf("latest = %+v, %v; want output:2 brightness", latest, err)
	}

	// 修改产品参数持久化并立即影响实例寻址。
	shrunk := map[string]any{"outputCount": 1}
	updated, err := svc.UpdateProduct(ctx, product.ID, UpdateProductInput{Params: &shrunk})
	if err != nil || paramInt(updated.Params["outputCount"]) != 1 {
		t.Fatalf("UpdateProduct(params) = %+v, %v; want outputCount 1", updated, err)
	}
	reloaded, err := svc.store.GetProduct(ctx, product.ID)
	if err != nil || paramInt(reloaded.Params["outputCount"]) != 1 {
		t.Fatalf("GetProduct reloaded params = %#v, %v; want outputCount 1", reloaded.Params, err)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{
		{ModuleInstance: "output:2", Identifier: "brightness", Value: json.Number("50")},
	}); errorCode(err) != CodeUnknownTelemetry {
		t.Fatalf("ReportTelemetry(output:2) after shrink error = %v, want unknown_telemetry", err)
	}
}

func TestIntegrationHistoryAggregationAndLimits(t *testing.T) {
	svc, _, tsPool := integrationService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual",
		Code: "screen-agg", Name: "屏聚合", TemplateID: "sending_card",
		Params: map[string]any{"outputCount": json.Number("1")},
	})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev", SN: "SN-AGG"})
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	base := historyTestBase()
	report := func(identifier string, value any, offset time.Duration) {
		t.Helper()
		at := base.Add(offset)
		if _, err := svc.reportManualAt(ctx, dev.ID, []TelemetryInput{{
			ModuleInstance: "output:1", Identifier: identifier, Value: value}}, at); err != nil {
			t.Fatalf("ReportTelemetry(%s): %v", identifier, err)
		}
		if err := svc.FlushHistory(ctx); err != nil {
			t.Fatalf("FlushHistory: %v", err)
		}
	}
	report("brightness", json.Number("10"), 0)
	report("brightness", json.Number("20"), time.Minute)
	report("brightness", json.Number("30"), 6*time.Minute)
	report("screen_state", json.Number("1"), 0)

	from, to := base.Add(-5*time.Minute), base.Add(10*time.Minute)
	agg, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: "output:1", Identifier: "brightness", From: from, To: to, Interval: HistoryInterval5m,
	})
	if err != nil {
		t.Fatalf("aggregate HistoryTelemetry: %v", err)
	}
	if agg.Interval != HistoryInterval5m || agg.DataType != "float" || len(agg.Points) != 2 {
		t.Fatalf("aggregate result = %+v, want 2 buckets", agg)
	}
	p0, p1 := agg.Points[0], agg.Points[1]
	if p0.T != base.UnixMilli() || p0.Avg == nil || *p0.Avg != 15 || p0.Min == nil || *p0.Min != 10 || p0.Max == nil || *p0.Max != 20 {
		t.Fatalf("bucket 0 = %+v, want avg 15 min 10 max 20", p0)
	}
	if p1.T != base.Add(5*time.Minute).UnixMilli() || p1.Avg == nil || *p1.Avg != 30 {
		t.Fatalf("bucket 1 = %+v, want avg 30", p1)
	}

	raw, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: "output:1", Identifier: "brightness", From: from, To: to,
	})
	if err != nil {
		t.Fatalf("raw HistoryTelemetry: %v", err)
	}
	if raw.Interval != HistoryIntervalRaw || len(raw.Points) != 3 {
		t.Fatalf("raw result = %+v, want 3 points", raw)
	}
	if raw.Points[0].Value != 10.0 || raw.Points[1].Value != 20.0 || raw.Points[2].Value != 30.0 {
		t.Fatalf("raw values = %+v, want float 10,20,30 in double_val", raw.Points)
	}
	state, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: "output:1", Identifier: "screen_state", From: from, To: to,
	})
	if err != nil {
		t.Fatalf("enum HistoryTelemetry: %v", err)
	}
	if len(state.Points) != 1 || state.Points[0].Value != int64(1) || state.DataType != "enum" {
		t.Fatalf("enum history = %+v, want long_val=1", state)
	}

	// raw 点数超过 1000 由 SQL LIMIT 1001 判定拒绝。
	tsStore := NewTimeseriesPG(tsPool)
	rows := make([]TelemetryHistoryRow, 0, 1001)
	for i := 0; i < 1001; i++ {
		v := float64(i % 100)
		rows = append(rows, TelemetryHistoryRow{TenantID: 1, ReceivedAt: base, Source: 3, Reporter: 3,
			Did: dev.ID, ModuleInstance: "output:1", Identifier: "brightness",
			Double: &v, ObservedAt: base.Add(time.Duration(i) * time.Second),
			History: HistoryPolicy{Mode: 1},
		})
	}
	if err := tsStore.AppendHistory(ctx, rows); err != nil {
		t.Fatalf("AppendHistory: %v", err)
	}
	if _, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: "output:1", Identifier: "brightness", From: from, To: base.Add(20 * time.Minute),
	}); errorCode(err) != CodeInvalidRequest {
		t.Fatalf("raw over 1000 points error = %v, want invalid_request", err)
	}
}

func TestIntegrationHistoryChunkPruning(t *testing.T) {
	svc, _, tsPool := integrationService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-prune", Name: "传感", TemplateID: "env_sensor"})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev", SN: "SN-PRUNE"})
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	base := historyTestBase()
	a, b := 20.0, 30.0
	ts := NewTimeseriesPG(tsPool)
	if err := ts.AppendHistory(ctx, []TelemetryHistoryRow{
		{TenantID: 1, ReceivedAt: base, Source: 3, Reporter: 3, Did: dev.ID, ModuleInstance: "env_sensor", Identifier: "temperature", Double: &a, ObservedAt: base},
		{TenantID: 1, ReceivedAt: base, Source: 3, Reporter: 3, Did: dev.ID, ModuleInstance: "env_sensor", Identifier: "temperature", Double: &b, ObservedAt: base.Add(24 * time.Hour)},
	}); err != nil {
		t.Fatalf("AppendHistory: %v", err)
	}
	var chunks int
	if err := tsPool.QueryRow(ctx, `SELECT count(*) FROM timescaledb_information.chunks
		WHERE hypertable_name = 'iot_telemetry_history'`).Scan(&chunks); err != nil {
		t.Fatal(err)
	}
	if chunks < 2 {
		t.Fatalf("chunks = %d, want at least 2", chunks)
	}

	from, to := base.Add(-time.Hour), base.Add(time.Hour)
	res, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: "env_sensor", Identifier: "temperature", From: from, To: to,
	})
	if err != nil {
		t.Fatalf("HistoryTelemetry: %v", err)
	}
	if len(res.Points) != 1 || res.Points[0].Value != 20.0 {
		t.Fatalf("history points = %+v, want only 20.0", res.Points)
	}

	// 时间条件为字面量时 TimescaleDB 规划期排除窗口外的 chunk：计划只引用 1 个 chunk。
	planSQL := fmt.Sprintf(`
		EXPLAIN (COSTS OFF)
		SELECT bool_val, long_val, double_val, str_val, json_val, observed_at
		FROM iot_telemetry_history
		WHERE did = $1 AND module_instance = $2 AND identifier = $3
		  AND observed_at BETWEEN %s AND %s
		ORDER BY observed_at ASC, id ASC
		LIMIT %d`, sqlTimestampLiteral(from), sqlTimestampLiteral(to), MaxHistoryPoints+1)
	rows, err := tsPool.Query(ctx, planSQL, dev.ID, "env_sensor", "temperature")
	if err != nil {
		t.Fatalf("EXPLAIN: %v", err)
	}
	defer rows.Close()
	chunkRe := regexp.MustCompile(`_hyper_\d+_\d+_chunk`)
	usedChunks := map[string]bool{}
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		for _, name := range chunkRe.FindAllString(line, -1) {
			usedChunks[name] = true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(usedChunks) != 1 {
		t.Fatalf("EXPLAIN plan references chunks %v, want exactly 1 (chunk pruning)", usedChunks)
	}
}

func TestIntegrationThingModelEditAndReset(t *testing.T) {
	svc, pool, _ := integrationService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-edit-pg", Name: "PG编辑", TemplateID: "env_sensor"})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "编辑设备", SN: "PG-EDIT-1"})
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	detail, err := svc.ModelDetail(ctx, product.ID)
	if err != nil {
		t.Fatalf("ModelDetail: %v", err)
	}
	origSerialName := findFunctionDetail(detail, "device", "property", "serial_number").Name["zh-CN"]

	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "rename", Kind: "property", ModuleID: "device", Identifier: "serial_number",
		Name: map[string]string{"zh-CN": "设备编号", "en": "Device No", "th": "รหัสอุปกรณ์"},
	})
	if err != nil {
		t.Fatalf("rename property: %v", err)
	}
	if fn := findFunctionDetail(detail, "device", "property", "serial_number"); fn == nil || fn.Origin != thingmodel.OriginStandard || fn.Name["zh-CN"] != "设备编号" {
		t.Fatalf("renamed property = %+v", fn)
	}
	if _, err := svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "add", Kind: "module", ModuleID: "custom_telemetry",
		Name:      map[string]string{"zh-CN": "自定义遥测", "en": "Custom Telemetry", "th": "กำหนดเอง"},
		Instances: &thingmodel.Instances{Kind: thingmodel.InstanceSingle},
	}); err != nil {
		t.Fatalf("add module: %v", err)
	}
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "add", Kind: "telemetry", ModuleID: "custom_telemetry", Identifier: "voltage",
		Name:       map[string]string{"zh-CN": "电压", "en": "Voltage", "th": "แรงดัน"},
		DataType:   "double",
		SourceMode: thingmodel.SourceModeDeviceOnly,
		History:    &thingmodel.History{Mode: intPtr(thingmodel.HistoryModeOnChange)},
	})
	if err != nil {
		t.Fatalf("add telemetry: %v", err)
	}
	if fn := findFunctionDetail(detail, "custom_telemetry", "telemetry", "voltage"); fn == nil || fn.Origin != thingmodel.OriginCustom {
		t.Fatalf("custom telemetry = %+v", fn)
	}

	var templateID string
	if err := pool.QueryRow(ctx, `SELECT definition->>'templateId' FROM iot_thing_model WHERE product_id = $1`, product.ID).Scan(&templateID); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := pool.QueryRow(ctx, `SELECT definition::text FROM iot_thing_model WHERE product_id = $1`, product.ID).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if templateID != "env_sensor" || !strings.Contains(raw, `"origin": "custom"`) || !strings.Contains(raw, "custom_telemetry") {
		t.Fatalf("stored definition templateId=%q raw=%s", templateID, raw)
	}

	at := historyTestBase()
	if _, err := svc.reportManualAt(ctx, dev.ID, []TelemetryInput{{
		ModuleInstance: "custom_telemetry", Identifier: "voltage", Value: json.Number("12.5")}}, at); err != nil {
		t.Fatalf("ReportTelemetry custom: %v", err)
	}
	if err := svc.FlushHistory(ctx); err != nil {
		t.Fatalf("FlushHistory: %v", err)
	}
	hist, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: "custom_telemetry", Identifier: "voltage",
		From: at.Add(-time.Minute), To: at.Add(time.Minute),
	})
	if err != nil {
		t.Fatalf("HistoryTelemetry custom: %v", err)
	}
	if len(hist.Points) != 1 || hist.Points[0].Value != 12.5 {
		t.Fatalf("custom history = %+v", hist)
	}

	detail, err = svc.ResetThingModel(ctx, product.ID)
	if err != nil {
		t.Fatalf("ResetThingModel: %v", err)
	}
	if findModuleDetail(detail, "custom_telemetry") != nil {
		t.Fatal("custom module still present after reset")
	}
	if fn := findFunctionDetail(detail, "device", "property", "serial_number"); fn == nil || fn.Origin != thingmodel.OriginStandard || fn.Name["zh-CN"] != origSerialName {
		t.Fatalf("standard property after reset = %+v", fn)
	}
	var rawAfter string
	if err := pool.QueryRow(ctx, `SELECT definition::text FROM iot_thing_model WHERE product_id = $1`, product.ID).Scan(&rawAfter); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rawAfter, `"custom_telemetry"`) || strings.Contains(rawAfter, `"origin": "custom"`) {
		t.Fatalf("definition after reset still has custom data: %s", rawAfter)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{{
		ModuleInstance: "custom_telemetry", Identifier: "voltage", Value: 12.5,
	}}); errorCode(err) != CodeUnknownTelemetry {
		t.Fatalf("report custom telemetry after reset error = %v, want unknown_telemetry", err)
	}
}

func paramInt(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		i, _ := n.Int64()
		return int(i)
	default:
		return 0
	}
}

func TestIntegrationTelemetryReuseAfterReset(t *testing.T) {
	svc, _, _ := integrationService(t)
	ctx := adminContext(1)
	p, device := runtimeDevice(t, svc, ctx, "reuse-point", access.ManualCode, "sending_card", nil)
	add := func(identifier, dataType, unit string) error {
		_, err := svc.EditThingModel(ctx, p.ID, ThingModelEditInput{
			Op: "add", Kind: "telemetry", ModuleID: "output", Identifier: identifier,
			Name: testNames(identifier, identifier, identifier), DataType: dataType, Unit: unit,
			SourceMode: thingmodel.SourceModeDeviceOnly,
			History:    &thingmodel.History{Mode: intPtr(thingmodel.HistoryModeOnChange)},
		})
		return err
	}
	for _, key := range []string{"level", "unused"} {
		if err := add(key, "double", "%"); err != nil {
			t.Fatal(err)
		}
	}
	at := historyTestBase()
	if _, err := svc.reportManualAt(ctx, device.ID, []TelemetryInput{{ModuleInstance: "output:2", Identifier: "level", Value: 12.5}}, at); err != nil {
		t.Fatal(err)
	}
	if err := svc.FlushHistory(ctx); err != nil {
		t.Fatal(err)
	}
	outputs := func(n int) {
		params := map[string]any{"outputCount": n}
		if _, err := svc.UpdateProduct(ctx, p.ID, UpdateProductInput{Params: &params}); err != nil {
			t.Fatal(err)
		}
	}
	outputs(1)
	for range 2 {
		if _, err := svc.ResetThingModel(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
	}
	assertCode(t, add("level", "int32", "%"), CodeConflict)
	assertCode(t, add("level", "double", "s"), CodeConflict)
	if err := add("unused", "int32", "s"); err != nil {
		t.Fatal(err)
	}
	if err := add("level", "double", "%"); err != nil {
		t.Fatal(err)
	}
	outputs(2)
	hist, err := svc.HistoryTelemetry(ctx, device.ID, HistoryQuery{ModuleInstance: "output:2", Identifier: "level", From: at.Add(-time.Minute), To: at.Add(time.Minute), Interval: HistoryInterval5m})
	if err != nil || len(hist.Points) != 1 || hist.Points[0].Avg == nil || *hist.Points[0].Avg != 12.5 {
		t.Fatalf("restored aggregate %+v: %v", hist, err)
	}
}
