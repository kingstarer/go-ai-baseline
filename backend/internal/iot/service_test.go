package iot

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go-ai-baseline/internal/thingmodel"
)

type fakeStore struct {
	products map[int64]Product
	devices  map[int64]Device
	latest   map[int64][]TelemetryValue
	models   map[int64][]byte
	samples  map[int64][]TelemetrySample
	seq      int64
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		products: map[int64]Product{},
		devices:  map[int64]Device{},
		latest:   map[int64][]TelemetryValue{},
		models:   map[int64][]byte{},
		samples:  map[int64][]TelemetrySample{},
	}
}

type fakeTimeseries struct {
	rows        []TelemetryHistoryRow
	points      []HistoryPoint
	lastQuery   HistoryQuery
	lastType    string
	appendCalls int
	appendErr   error
}

func (f *fakeTimeseries) AppendHistory(_ context.Context, rows []TelemetryHistoryRow) error {
	f.appendCalls++
	if f.appendErr != nil {
		return f.appendErr
	}
	f.rows = append(f.rows, rows...)
	return nil
}

func (f *fakeTimeseries) QueryHistory(_ context.Context, _ int64, q HistoryQuery, dataType string) ([]HistoryPoint, error) {
	f.lastQuery = q
	f.lastType = dataType
	return f.points, nil
}

func (f *fakeStore) ListProducts(context.Context) ([]Product, error) {
	out := make([]Product, 0, len(f.products))
	for _, p := range f.products {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeStore) CreateProduct(_ context.Context, p Product, modelDefinition []byte) (Product, error) {
	f.seq++
	p.ID = f.seq
	f.products[p.ID] = p
	f.models[p.ID] = modelDefinition
	return p, nil
}

func (f *fakeStore) GetProductModel(_ context.Context, productID int64) ([]byte, error) {
	def, ok := f.models[productID]
	if !ok {
		return nil, newError(CodeModelNotFound, "thing model for product %d not found", productID)
	}
	return def, nil
}

func (f *fakeStore) ObservedTelemetryKeys(ctx context.Context, productID int64) (map[string]bool, error) {
	keys := make(map[string]bool)
	for did, d := range f.devices {
		if d.ProductID != productID || d.TenantID != TenantIDFromContext(ctx) {
			continue
		}
		for _, v := range f.samples[did] {
			keys[thingmodel.ModuleOf(v.ModuleInstance)+"."+v.Identifier] = true
		}
	}
	return keys, nil
}

func (f *fakeStore) UpdateProductModel(_ context.Context, productID int64, definition []byte) error {
	if _, ok := f.models[productID]; !ok {
		return newError(CodeModelNotFound, "thing model for product %d not found", productID)
	}
	f.models[productID] = definition
	return nil
}

func (f *fakeStore) GetProduct(_ context.Context, id int64) (Product, error) {
	p, ok := f.products[id]
	if !ok {
		return Product{}, newError(CodeProductNotFound, "product %d not found", id)
	}
	return p, nil
}

func (f *fakeStore) UpdateProduct(_ context.Context, id int64, name, description string, params map[string]any) (Product, error) {
	p, ok := f.products[id]
	if !ok {
		return Product{}, newError(CodeProductNotFound, "product %d not found", id)
	}
	p.Name = name
	p.Description = description
	p.Params = params
	f.products[id] = p
	return p, nil
}

func (f *fakeStore) DeleteProduct(_ context.Context, id int64) error {
	if _, ok := f.products[id]; !ok {
		return newError(CodeProductNotFound, "product %d not found", id)
	}
	for _, d := range f.devices {
		if d.ProductID == id {
			return newError(CodeConflict, "product still has devices")
		}
	}
	delete(f.products, id)
	return nil
}

func (f *fakeStore) ListDevices(context.Context) ([]Device, error) {
	out := make([]Device, 0, len(f.devices))
	for _, d := range f.devices {
		out = append(out, d)
	}
	return out, nil
}

func (f *fakeStore) CreateDevice(_ context.Context, d Device) (Device, error) {
	f.seq++
	d.ID = f.seq
	d.AdapterCode = f.products[d.ProductID].AdapterCode
	if d.ParentID == nil {
		d.RootID = d.ID
	} else {
		d.RootID = f.devices[*d.ParentID].RootID
	}
	d.LifecycleState = LifecycleEnabled
	f.devices[d.ID] = d
	return d, nil
}

func (f *fakeStore) GetDevice(_ context.Context, id int64) (Device, error) {
	d, ok := f.devices[id]
	if !ok {
		return Device{}, newError(CodeDeviceNotFound, "device %d not found", id)
	}
	return d, nil
}

func (f *fakeStore) UpdateDevice(_ context.Context, id int64, name string, lifecycleState int16) (Device, error) {
	d, ok := f.devices[id]
	if !ok {
		return Device{}, newError(CodeDeviceNotFound, "device %d not found", id)
	}
	d.Name = name
	d.LifecycleState = lifecycleState
	f.devices[id] = d
	return d, nil
}

func (f *fakeStore) DeleteDevice(_ context.Context, id int64) error {
	if _, ok := f.devices[id]; !ok {
		return newError(CodeDeviceNotFound, "device %d not found", id)
	}
	for _, d := range f.devices {
		if d.ParentID != nil && *d.ParentID == id {
			return newError(CodeConflict, "device still has child devices")
		}
	}
	delete(f.devices, id)
	delete(f.latest, id)
	return nil
}

func (f *fakeStore) ListLatestTelemetry(_ context.Context, did int64) ([]TelemetryValue, error) {
	return f.latest[did], nil
}

func (f *fakeStore) SaveSamples(_ context.Context, did int64, samples []TelemetrySample) ([]TelemetryHistoryRow, error) {
	f.samples[did] = append(f.samples[did], samples...)
	rows := make([]TelemetryHistoryRow, 0, len(samples))
	for _, s := range samples {
		if s.History.Mode == thingmodel.HistoryModeNone {
			continue
		}
		rows = append(rows, TelemetryHistoryRow{
			TenantID: 1, Did: did,
			ModuleInstance: s.ModuleInstance,
			Identifier:     s.Identifier,
			Bool:           s.Bool,
			Long:           s.Long,
			Double:         s.Double,
			Str:            s.Str,
			JSON:           s.JSON,
			ObservedAt:     s.ObservedAt,
			History:        s.History,
		})
	}
	return rows, nil
}

func newTestServiceWithTS(t *testing.T) (*Service, *fakeStore, *fakeTimeseries) {
	t.Helper()
	reg, err := thingmodel.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded() error = %v", err)
	}
	store := newFakeStore()
	ts := &fakeTimeseries{}
	svc := NewService(store, ts, reg)
	t.Cleanup(svc.Close)
	return svc, store, ts
}

func newTestService(t *testing.T) (*Service, *fakeStore) {
	t.Helper()
	svc, store, _ := newTestServiceWithTS(t)
	return svc, store
}

func errorCode(err error) string {
	var iotErr *Error
	if errors.As(err, &iotErr) {
		return iotErr.Code
	}
	return ""
}

func adminContext(tenant int64) context.Context {
	return WithPrincipal(context.Background(), Principal{TenantID: tenant, Username: "demo", Permissions: []string{PermRead, PermWrite, PermServiceCall}})
}

func TestCreateProductValidation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := adminContext(1)

	p, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-01", Name: "传感器一号", TemplateID: "env_sensor"})
	if err != nil {
		t.Fatalf("CreateProduct() error = %v", err)
	}
	if p.ID == 0 || p.ModelID != "sensor-01" {
		t.Fatalf("created product = %+v", p)
	}

	cases := []CreateProductInput{
		{AdapterCode: "manual", Code: "sensor-02", Name: "传感器", TemplateID: "nope"},
		{AdapterCode: "manual", Code: "Bad Code", Name: "传感器", TemplateID: "env_sensor"},
		{AdapterCode: "manual", Code: "sensor-03", Name: "  ", TemplateID: "env_sensor"},
	}
	for _, in := range cases {
		if _, err := svc.CreateProduct(ctx, in); errorCode(err) != CodeInvalidRequest {
			t.Fatalf("CreateProduct(%+v) error = %v, want %s", in, err, CodeInvalidRequest)
		}
	}
}

func TestCreateDeviceAndReportTelemetry(t *testing.T) {
	svc, store := newTestService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-01", Name: "传感器一号", TemplateID: "env_sensor"})
	if err != nil {
		t.Fatalf("CreateProduct() error = %v", err)
	}
	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev-1", SN: "SN-001"})
	if err != nil {
		t.Fatalf("CreateDevice() error = %v", err)
	}
	if dev.RootID != dev.ID {
		t.Fatalf("RootID = %d, want %d", dev.RootID, dev.ID)
	}

	n, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{
		{ModuleInstance: "env_sensor", Identifier: "temperature", Value: json.Number("23.5")},
		{ModuleInstance: "device", Identifier: "online", Value: true},
	})
	if err != nil || n != 2 {
		t.Fatalf("ReportTelemetry() = %d, %v; want 2, nil", n, err)
	}

	samples := store.samples[dev.ID]
	if len(samples) != 2 {
		t.Fatalf("saved samples = %d, want 2", len(samples))
	}
	if samples[0].Double == nil || *samples[0].Double != 23.5 {
		t.Fatalf("temperature sample = %+v", samples[0])
	}
	if samples[0].History.Mode != thingmodel.HistoryModeOnChange {
		t.Fatalf("temperature history policy = %+v, want mode 1", samples[0].History)
	}
	if samples[1].Bool == nil || !*samples[1].Bool {
		t.Fatalf("online sample = %+v", samples[1])
	}
	if samples[1].History.Mode != thingmodel.HistoryModeOnChange {
		t.Fatalf("online history policy = %+v, want mode 1", samples[1].History)
	}
}

func TestChildDeviceInheritsRoot(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := adminContext(1)

	product, _ := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-01", Name: "传感器一号", TemplateID: "env_sensor"})
	parent, _ := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "gateway", SN: "GW-001"})
	child, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "child", SN: "CH-001", ParentID: &parent.ID})
	if err != nil {
		t.Fatalf("CreateDevice(child) error = %v", err)
	}
	if child.RootID != parent.ID {
		t.Fatalf("child RootID = %d, want parent root %d", child.RootID, parent.ID)
	}
}

func TestReportTelemetryErrors(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := adminContext(1)

	product, _ := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-01", Name: "传感器一号", TemplateID: "env_sensor"})
	dev, _ := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev-1", SN: "SN-001"})

	if _, err := svc.ReportTelemetry(ctx, 999, []TelemetryInput{{ModuleInstance: "env_sensor", Identifier: "temperature", Value: 1.0}}); errorCode(err) != CodeDeviceNotFound {
		t.Fatalf("unknown device error = %v, want %s", err, CodeDeviceNotFound)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, nil); errorCode(err) != CodeInvalidRequest {
		t.Fatalf("empty items error = %v, want %s", err, CodeInvalidRequest)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{{ModuleInstance: "env_sensor", Identifier: "pressure", Value: 1.0}}); errorCode(err) != CodeUnknownTelemetry {
		t.Fatalf("unknown telemetry error = %v, want %s", err, CodeUnknownTelemetry)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{{ModuleInstance: "env_sensor", Identifier: "temperature", Value: "hot"}}); errorCode(err) != CodeInvalidValue {
		t.Fatalf("invalid value error = %v, want %s", err, CodeInvalidValue)
	}
}

func TestUpdateDevice(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := adminContext(1)

	product, _ := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-01", Name: "传感器一号", TemplateID: "env_sensor"})
	dev, _ := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev-1", SN: "SN-001"})

	newName := "  网关一号  "
	updated, err := svc.UpdateDevice(ctx, dev.ID, UpdateDeviceInput{Name: &newName})
	if err != nil {
		t.Fatalf("UpdateDevice(name) error = %v", err)
	}
	if updated.Name != "网关一号" || updated.LifecycleState != LifecycleEnabled {
		t.Fatalf("updated device = %+v", updated)
	}

	disabled := LifecycleDisabled
	updated, err = svc.UpdateDevice(ctx, dev.ID, UpdateDeviceInput{LifecycleState: &disabled})
	if err != nil {
		t.Fatalf("UpdateDevice(state) error = %v", err)
	}
	if updated.Name != "网关一号" || updated.LifecycleState != LifecycleDisabled {
		t.Fatalf("updated device = %+v", updated)
	}

	blank := "   "
	badState := int16(9)
	cases := []struct {
		name string
		id   int64
		in   UpdateDeviceInput
		code string
	}{
		{"empty patch", dev.ID, UpdateDeviceInput{}, CodeInvalidRequest},
		{"blank name", dev.ID, UpdateDeviceInput{Name: &blank}, CodeInvalidRequest},
		{"invalid state", dev.ID, UpdateDeviceInput{LifecycleState: &badState}, CodeInvalidRequest},
		{"missing device", 999, UpdateDeviceInput{Name: &newName}, CodeDeviceNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.UpdateDevice(ctx, tc.id, tc.in); errorCode(err) != tc.code {
				t.Fatalf("UpdateDevice(%+v) error = %v, want %s", tc.in, err, tc.code)
			}
		})
	}
}

func TestHistoryTelemetry(t *testing.T) {
	svc, _, ts := newTestServiceWithTS(t)
	ctx := adminContext(1)

	product, _ := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-01", Name: "传感器一号", TemplateID: "env_sensor"})
	dev, _ := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev-1", SN: "SN-001"})
	ts.points = []HistoryPoint{{T: 1766365200000, Value: 23.5}}

	from := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	res, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: " env_sensor ", Identifier: "temperature", From: from, To: to,
	})
	if err != nil {
		t.Fatalf("HistoryTelemetry error = %v", err)
	}
	if res.Interval != HistoryIntervalRaw || res.DataType != "double" || res.Unit != "°C" {
		t.Fatalf("HistoryTelemetry meta = %+v", res)
	}
	if len(res.Points) != 1 || res.Points[0].Value != 23.5 {
		t.Fatalf("HistoryTelemetry points = %+v", res.Points)
	}
	if ts.lastType != "double" || ts.lastQuery.Interval != HistoryIntervalRaw ||
		ts.lastQuery.ModuleInstance != "env_sensor" || !ts.lastQuery.From.Equal(from) || !ts.lastQuery.To.Equal(to) {
		t.Fatalf("query passed to timeseries = %+v (type %s)", ts.lastQuery, ts.lastType)
	}

	// 自动粒度：超过 1 天选 5m/1h/1d 中最细且点数不超限的。
	longTo := from.Add(48 * time.Hour)
	res, err = svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: "env_sensor", Identifier: "temperature", From: from, To: longTo,
	})
	if err != nil || res.Interval != HistoryInterval5m {
		t.Fatalf("48h auto interval = %q, %v; want 5m", res.Interval, err)
	}
	monthTo := from.Add(31 * 24 * time.Hour)
	res, err = svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{
		ModuleInstance: "env_sensor", Identifier: "temperature", From: from, To: monthTo,
	})
	if err != nil || res.Interval != HistoryInterval1h {
		t.Fatalf("31d auto interval = %q, %v; want 1h", res.Interval, err)
	}

	reversedFrom := time.Date(2026, 12, 22, 2, 0, 0, 0, time.UTC)
	reversedTo := time.Date(2026, 12, 22, 1, 0, 0, 0, time.UTC)
	base := HistoryQuery{ModuleInstance: "env_sensor", Identifier: "temperature", From: from, To: to}
	with := func(mut func(*HistoryQuery)) HistoryQuery {
		q := base
		mut(&q)
		return q
	}
	cases := []struct {
		name string
		id   int64
		q    HistoryQuery
		code string
	}{
		{"missing telemetry key", dev.ID, HistoryQuery{From: from, To: to}, CodeInvalidRequest},
		{"missing from", dev.ID, HistoryQuery{ModuleInstance: "env_sensor", Identifier: "temperature", To: to}, CodeInvalidRequest},
		{"from after to", dev.ID, HistoryQuery{ModuleInstance: "env_sensor", Identifier: "temperature", From: reversedFrom, To: reversedTo}, CodeInvalidRequest},
		{"span over 31d", dev.ID, with(func(q *HistoryQuery) { q.To = from.Add(MaxHistorySpan + time.Second) }), CodeInvalidRequest},
		{"bad interval", dev.ID, with(func(q *HistoryQuery) { q.Interval = "10m" }), CodeInvalidRequest},
		{"raw over 1d", dev.ID, with(func(q *HistoryQuery) { q.To = from.Add(25 * time.Hour); q.Interval = HistoryIntervalRaw }), CodeInvalidRequest},
		{"5m over 1000 buckets", dev.ID, with(func(q *HistoryQuery) { q.To = from.Add(4 * 24 * time.Hour); q.Interval = HistoryInterval5m }), CodeInvalidRequest},
		{"non numeric aggregate", dev.ID, HistoryQuery{ModuleInstance: "device", Identifier: "firmware_version", From: from, To: to, Interval: HistoryInterval5m}, CodeInvalidRequest},
		{"non numeric over 1d", dev.ID, HistoryQuery{ModuleInstance: "device", Identifier: "firmware_version", From: from, To: longTo}, CodeInvalidRequest},
		{"unknown telemetry", dev.ID, with(func(q *HistoryQuery) { q.Identifier = "pressure" }), CodeUnknownTelemetry},
		{"missing device", 999, base, CodeDeviceNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.HistoryTelemetry(ctx, tc.id, tc.q); errorCode(err) != tc.code {
				t.Fatalf("HistoryTelemetry(%+v) error = %v, want %s", tc.q, err, tc.code)
			}
		})
	}
}

func TestUpdateAndDeleteProduct(t *testing.T) {
	svc, store := newTestService(t)
	ctx := adminContext(1)

	product, _ := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-01", Name: "传感器一号", TemplateID: "env_sensor"})
	newName := "  环境传感器  "
	newDesc := "  室内温湿度  "
	updated, err := svc.UpdateProduct(ctx, product.ID, UpdateProductInput{Name: &newName, Description: &newDesc})
	if err != nil {
		t.Fatalf("UpdateProduct error = %v", err)
	}
	if updated.Name != "环境传感器" || updated.Description != "室内温湿度" || updated.Code != "sensor-01" {
		t.Fatalf("updated product = %+v", updated)
	}

	dev, _ := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev-1", SN: "SN-001"})

	blank := "   "
	cases := []struct {
		name string
		id   int64
		in   UpdateProductInput
		code string
	}{
		{"empty patch", product.ID, UpdateProductInput{}, CodeInvalidRequest},
		{"blank name", product.ID, UpdateProductInput{Name: &blank}, CodeInvalidRequest},
		{"missing product", 999, UpdateProductInput{Name: &newName}, CodeProductNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := svc.UpdateProduct(ctx, tc.id, tc.in); errorCode(err) != tc.code {
				t.Fatalf("UpdateProduct(%+v) error = %v, want %s", tc.in, err, tc.code)
			}
		})
	}

	if err := svc.DeleteProduct(ctx, product.ID); errorCode(err) != CodeConflict {
		t.Fatalf("DeleteProduct with devices error = %v, want conflict", err)
	}
	if err := svc.DeleteDevice(ctx, dev.ID); err != nil {
		t.Fatalf("DeleteDevice error = %v", err)
	}
	if err := svc.DeleteDevice(ctx, dev.ID); errorCode(err) != CodeDeviceNotFound {
		t.Fatalf("DeleteDevice again error = %v, want device_not_found", err)
	}
	if err := svc.DeleteProduct(ctx, product.ID); err != nil {
		t.Fatalf("DeleteProduct error = %v", err)
	}
	if _, ok := store.products[product.ID]; ok {
		t.Fatal("product still in store after delete")
	}
	if err := svc.DeleteProduct(ctx, product.ID); errorCode(err) != CodeProductNotFound {
		t.Fatalf("DeleteProduct again error = %v, want product_not_found", err)
	}
}

func TestReportTelemetryMapsValuesToColumns(t *testing.T) {
	svc, store := newTestService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual",
		Code: "screen-01", Name: "屏", TemplateID: "screen",
		Params: map[string]any{"outputCount": json.Number("1")},
	})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev", SN: "SN-1"})
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{
		{ModuleInstance: "device", Identifier: "online", Value: true},
		{ModuleInstance: "device", Identifier: "firmware_version", Value: "1.2.3"},
		{ModuleInstance: "output:1", Identifier: "brightness", Value: json.Number("50")},
		{ModuleInstance: "output:1", Identifier: "screen_state", Value: json.Number("1")},
	}); err != nil {
		t.Fatalf("ReportTelemetry: %v", err)
	}
	samples := store.samples[dev.ID]
	if len(samples) != 4 {
		t.Fatalf("samples = %d, want 4", len(samples))
	}
	if samples[0].Bool == nil || !*samples[0].Bool {
		t.Fatalf("bool sample = %+v", samples[0])
	}
	if samples[1].Str == nil || *samples[1].Str != "1.2.3" {
		t.Fatalf("text sample = %+v", samples[1])
	}
	if samples[2].Double == nil || *samples[2].Double != 50 {
		t.Fatalf("float sample = %+v", samples[2])
	}
	if samples[3].Long == nil || *samples[3].Long != 1 {
		t.Fatalf("enum sample = %+v", samples[3])
	}

	reg, err := thingmodel.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	mappingCases := []struct {
		name string
		fn   *thingmodel.Function
		in   any
	}{
		{"date", &thingmodel.Function{Identifier: "d", DataType: "date"}, json.Number("1766365200000")},
		{"struct", &thingmodel.Function{Identifier: "s", DataType: "struct"}, map[string]any{"a": float64(1)}},
		{"array", &thingmodel.Function{Identifier: "a", DataType: "array", Specs: &thingmodel.Specs{
			Item: &thingmodel.ItemSpec{DataType: "text"},
		}}, []any{"mp4", "jpg"}},
	}
	for _, tc := range mappingCases {
		sample, err := buildSample(TelemetryInput{ModuleInstance: "m", Identifier: tc.fn.Identifier, Value: tc.in}, tc.fn, reg)
		if err != nil {
			t.Fatalf("buildSample(%s): %v", tc.name, err)
		}
		switch tc.name {
		case "date":
			if sample.Long == nil || *sample.Long != 1766365200000 {
				t.Fatalf("date sample = %+v", sample)
			}
		case "struct", "array":
			if len(sample.JSON) == 0 {
				t.Fatalf("%s sample = %+v", tc.name, sample)
			}
		}
	}

	fn, ok := reg.LookupTelemetry("screen", "output:1", "brightness", map[string]any{"outputCount": json.Number("1")})
	if !ok {
		t.Fatal("brightness telemetry not found")
	}
	invalidCases := []struct {
		name string
		fn   *thingmodel.Function
		in   any
	}{
		{"float out of range", fn, json.Number("101")},
		{"float not number", fn, "50"},
	}
	for _, tc := range invalidCases {
		if _, err := buildSample(TelemetryInput{ModuleInstance: "output:1", Identifier: tc.fn.Identifier, Value: tc.in}, tc.fn, reg); errorCode(err) != CodeInvalidValue {
			t.Fatalf("buildSample(%s) error = %v, want invalid_value", tc.name, err)
		}
	}
}

func TestHistoryWriterMode2ThrottleAndFailure(t *testing.T) {
	svc, _, ts := newTestServiceWithTS(t)
	ctx := adminContext(1)

	product, _ := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "sensor-01", Name: "传感器", TemplateID: "env_sensor"})
	dev, _ := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "dev", SN: "SN-1"})
	at := func(sec int) *time.Time {
		v := time.Date(2026, 12, 22, 2, 0, 0, 0, time.UTC).Add(time.Duration(sec) * time.Second)
		return &v
	}
	report := func(sec int) {
		t.Helper()
		if _, err := svc.reportManualAt(ctx, dev.ID, []TelemetryInput{{
			ModuleInstance: "device", Identifier: "signal_strength", Value: json.Number("-80"),
		}}, *at(sec)); err != nil {
			t.Fatalf("ReportTelemetry(%d): %v", sec, err)
		}
	}
	report(0)
	report(899)
	report(900)
	report(100) // observed_at 倒退不写
	if err := svc.FlushHistory(ctx); err != nil {
		t.Fatalf("FlushHistory: %v", err)
	}
	if len(ts.rows) != 2 {
		t.Fatalf("history rows = %d, want 2 (0s, 900s)", len(ts.rows))
	}

	// 历史写入失败不影响上报，且只重试一次。
	ts.appendErr = errors.New("timeseries down")
	before := ts.appendCalls
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{{
		ModuleInstance: "device", Identifier: "online", Value: true,
	}}); err != nil {
		t.Fatalf("ReportTelemetry should succeed when history fails: %v", err)
	}
	if err := svc.FlushHistory(ctx); err != nil {
		t.Fatalf("FlushHistory: %v", err)
	}
	if ts.appendCalls-before != 2 {
		t.Fatalf("append attempts = %d, want 2 (one retry)", ts.appendCalls-before)
	}
}

func TestProductParamsAndMultiInstanceTelemetry(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := adminContext(1)

	product, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual",
		Code:       "card-01",
		Name:       "多路发送卡",
		TemplateID: "sending_card",
		Params:     map[string]any{"outputCount": json.Number("2"), "maxResolutionWidth": json.Number("3840")},
	})
	if err != nil {
		t.Fatalf("CreateProduct(screen) error = %v", err)
	}
	if product.ModelID != "card-01" {
		t.Fatalf("product modelId = %q, want card-01", product.ModelID)
	}
	if v, ok := product.Params["outputCount"].(json.Number); !ok || v.String() != "2" {
		t.Fatalf("product params = %#v, want outputCount 2", product.Params)
	}

	// 缺省参数按默认值补齐；非法参数拒绝。
	defaultProduct, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual", Code: "card-02", Name: "单路发送卡", TemplateID: "sending_card"})
	if err != nil {
		t.Fatalf("CreateProduct(default params) error = %v", err)
	}
	if v, ok := defaultProduct.Params["outputCount"].(json.Number); !ok || v.String() != "1" {
		t.Fatalf("default product params = %#v, want outputCount 1", defaultProduct.Params)
	}
	for _, params := range []map[string]any{
		{"outputCount": json.Number("17")},
		{"outputCount": json.Number("0")},
		{"unknown": json.Number("1")},
		{"maxResolutionWidth": json.Number("-1")},
	} {
		if _, err := svc.CreateProduct(ctx, CreateProductInput{AdapterCode: "manual",
			Code: "card-bad", Name: "坏卡", TemplateID: "sending_card", Params: params,
		}); errorCode(err) != CodeInvalidRequest {
			t.Fatalf("CreateProduct(params=%v) error = %v, want invalid_request", params, err)
		}
	}

	detail, err := svc.ModelDetail(ctx, product.ID)
	if err != nil {
		t.Fatalf("ModelDetail error = %v", err)
	}
	if detail.ID != "card-01" || len(detail.ProductParams) != 3 {
		t.Fatalf("ModelDetail = %+v", detail)
	}
	for _, mod := range detail.Modules {
		if mod.ModuleID == "output" {
			if len(mod.ExpandedInstances) != 2 || mod.ExpandedInstances[0] != "output:1" || mod.ExpandedInstances[1] != "output:2" {
				t.Fatalf("output expanded = %v, want output:1 output:2", mod.ExpandedInstances)
			}
		}
	}

	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "屏一号", SN: "SC-001"})
	if err != nil {
		t.Fatalf("CreateDevice error = %v", err)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{
		{ModuleInstance: "output:2", Identifier: "brightness", Value: json.Number("50")},
		{ModuleInstance: "output:1", Identifier: "screen_state", Value: json.Number("1")},
		{ModuleInstance: "device", Identifier: "online", Value: true},
	}); err != nil {
		t.Fatalf("ReportTelemetry(multi instance) error = %v", err)
	}
	for _, tc := range []TelemetryInput{
		{ModuleInstance: "output:3", Identifier: "brightness", Value: json.Number("50")},
		{ModuleInstance: "output:01", Identifier: "brightness", Value: json.Number("50")},
		{ModuleInstance: "output", Identifier: "brightness", Value: json.Number("50")},
	} {
		if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{tc}); errorCode(err) != CodeUnknownTelemetry {
			t.Fatalf("ReportTelemetry(%+v) error = %v, want unknown_telemetry", tc, err)
		}
	}
	from := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	to := from.Add(time.Hour)
	if _, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{ModuleInstance: "output:2", Identifier: "brightness", From: from, To: to}); err != nil {
		t.Fatalf("HistoryTelemetry(output:2) error = %v", err)
	}
	if _, err := svc.HistoryTelemetry(ctx, dev.ID, HistoryQuery{ModuleInstance: "output:3", Identifier: "brightness", From: from, To: to}); errorCode(err) != CodeUnknownTelemetry {
		t.Fatalf("HistoryTelemetry(output:3) error = %v, want unknown_telemetry", err)
	}

	// 修改产品参数：收缩到 1 路后，output:2 立即不再合法。
	one := map[string]any{"outputCount": json.Number("1")}
	updated, err := svc.UpdateProduct(ctx, product.ID, UpdateProductInput{Params: &one})
	if err != nil {
		t.Fatalf("UpdateProduct(params) error = %v", err)
	}
	if v, ok := updated.Params["outputCount"].(json.Number); !ok || v.String() != "1" {
		t.Fatalf("updated params = %#v, want outputCount 1", updated.Params)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{
		{ModuleInstance: "output:2", Identifier: "brightness", Value: json.Number("50")},
	}); errorCode(err) != CodeUnknownTelemetry {
		t.Fatalf("ReportTelemetry after shrink error = %v, want unknown_telemetry", err)
	}
	bad := map[string]any{"outputCount": json.Number("17")}
	if _, err := svc.UpdateProduct(ctx, product.ID, UpdateProductInput{Params: &bad}); errorCode(err) != CodeInvalidRequest {
		t.Fatalf("UpdateProduct(bad params) error = %v, want invalid_request", err)
	}
}
