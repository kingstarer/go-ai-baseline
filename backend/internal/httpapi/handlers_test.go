package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"go-ai-baseline/internal/iot"
	"go-ai-baseline/internal/thingmodel"
)

type memStore struct {
	seq      int64
	products map[int64]iot.Product
	devices  map[int64]iot.Device
	latest   map[int64][]iot.TelemetryValue
	models   map[int64][]byte
}

func newMemStore() *memStore {
	return &memStore{
		products: map[int64]iot.Product{},
		devices:  map[int64]iot.Device{},
		latest:   map[int64][]iot.TelemetryValue{},
		models:   map[int64][]byte{},
	}
}

type memTimeseries struct {
	rows []iot.TelemetryHistoryRow
}

func (m *memTimeseries) AppendHistory(_ context.Context, rows []iot.TelemetryHistoryRow) error {
	m.rows = append(m.rows, rows...)
	return nil
}

func (m *memTimeseries) QueryHistory(_ context.Context, did int64, q iot.HistoryQuery, _ string) ([]iot.HistoryPoint, error) {
	points := make([]iot.HistoryPoint, 0)
	for _, r := range m.rows {
		if r.Did != did || r.ModuleInstance != q.ModuleInstance || r.Identifier != q.Identifier {
			continue
		}
		if r.ObservedAt.Before(q.From) || r.ObservedAt.After(q.To) {
			continue
		}
		points = append(points, iot.HistoryPoint{T: r.ObservedAt.UnixMilli(), Value: memRowValue(r)})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].T < points[j].T })
	return points, nil
}

func memRowValue(r iot.TelemetryHistoryRow) any {
	switch {
	case r.Bool != nil:
		return *r.Bool
	case r.Long != nil:
		return *r.Long
	case r.Double != nil:
		return *r.Double
	case r.Str != nil:
		return *r.Str
	case len(r.JSON) > 0:
		var decoded any
		_ = json.Unmarshal(r.JSON, &decoded)
		return decoded
	default:
		return nil
	}
}

func (s *memStore) ListProducts(context.Context) ([]iot.Product, error) {
	out := make([]iot.Product, 0, len(s.products))
	for _, p := range s.products {
		out = append(out, p)
	}
	return out, nil
}

func (s *memStore) CreateProduct(_ context.Context, p iot.Product, modelDefinition []byte) (iot.Product, error) {
	s.seq++
	p.ID = s.seq
	p.CreatedAt = time.Now()
	s.products[p.ID] = p
	s.models[p.ID] = modelDefinition
	return p, nil
}

func (s *memStore) GetProductModel(_ context.Context, productID int64) ([]byte, error) {
	def, ok := s.models[productID]
	if !ok {
		return nil, &iot.Error{Code: iot.CodeModelNotFound, Message: fmt.Sprintf("thing model for product %d not found", productID)}
	}
	return def, nil
}

func (s *memStore) UpdateProductModel(_ context.Context, productID int64, definition []byte) error {
	if _, ok := s.models[productID]; !ok {
		return &iot.Error{Code: iot.CodeModelNotFound, Message: fmt.Sprintf("thing model for product %d not found", productID)}
	}
	s.models[productID] = definition
	return nil
}

func (s *memStore) GetProduct(_ context.Context, id int64) (iot.Product, error) {
	p, ok := s.products[id]
	if !ok {
		return iot.Product{}, &iot.Error{Code: iot.CodeProductNotFound, Message: fmt.Sprintf("product %d not found", id)}
	}
	return p, nil
}

func (s *memStore) UpdateProduct(_ context.Context, id int64, name, description string, params map[string]any) (iot.Product, error) {
	p, ok := s.products[id]
	if !ok {
		return iot.Product{}, &iot.Error{Code: iot.CodeProductNotFound, Message: fmt.Sprintf("product %d not found", id)}
	}
	p.Name = name
	p.Description = description
	p.Params = params
	s.products[id] = p
	return p, nil
}

func (s *memStore) DeleteProduct(_ context.Context, id int64) error {
	if _, ok := s.products[id]; !ok {
		return &iot.Error{Code: iot.CodeProductNotFound, Message: fmt.Sprintf("product %d not found", id)}
	}
	for _, d := range s.devices {
		if d.ProductID == id {
			return &iot.Error{Code: iot.CodeConflict, Message: "product still has devices"}
		}
	}
	delete(s.products, id)
	return nil
}

func (s *memStore) ListDevices(context.Context) ([]iot.Device, error) {
	out := make([]iot.Device, 0, len(s.devices))
	for _, d := range s.devices {
		out = append(out, d)
	}
	return out, nil
}

func (s *memStore) CreateDevice(_ context.Context, d iot.Device) (iot.Device, error) {
	s.seq++
	d.ID = s.seq
	if d.ParentID == nil {
		d.RootID = d.ID
	} else {
		d.RootID = s.devices[*d.ParentID].RootID
	}
	d.CreatedAt = time.Now()
	d.LifecycleState = 1
	s.devices[d.ID] = d
	return d, nil
}

func (s *memStore) GetDevice(_ context.Context, id int64) (iot.Device, error) {
	d, ok := s.devices[id]
	if !ok {
		return iot.Device{}, &iot.Error{Code: iot.CodeDeviceNotFound, Message: fmt.Sprintf("device %d not found", id)}
	}
	return d, nil
}

func (s *memStore) UpdateDevice(_ context.Context, id int64, name string, lifecycleState int16) (iot.Device, error) {
	d, ok := s.devices[id]
	if !ok {
		return iot.Device{}, &iot.Error{Code: iot.CodeDeviceNotFound, Message: fmt.Sprintf("device %d not found", id)}
	}
	d.Name = name
	d.LifecycleState = lifecycleState
	s.devices[id] = d
	return d, nil
}

func (s *memStore) DeleteDevice(_ context.Context, id int64) error {
	if _, ok := s.devices[id]; !ok {
		return &iot.Error{Code: iot.CodeDeviceNotFound, Message: fmt.Sprintf("device %d not found", id)}
	}
	for _, d := range s.devices {
		if d.ParentID != nil && *d.ParentID == id {
			return &iot.Error{Code: iot.CodeConflict, Message: "device still has child devices"}
		}
	}
	delete(s.devices, id)
	delete(s.latest, id)
	return nil
}

func (s *memStore) ListLatestTelemetry(_ context.Context, did int64) ([]iot.TelemetryValue, error) {
	return s.latest[did], nil
}

func (s *memStore) SaveSamples(_ context.Context, did int64, samples []iot.TelemetrySample) ([]iot.TelemetryHistoryRow, error) {
	rows := make([]iot.TelemetryHistoryRow, 0, len(samples))
	for _, sample := range samples {
		var value any
		switch {
		case sample.Bool != nil:
			value = *sample.Bool
		case sample.Long != nil:
			value = *sample.Long
		case sample.Double != nil:
			value = *sample.Double
		case sample.Str != nil:
			value = *sample.Str
		case len(sample.JSON) > 0:
			var decoded any
			_ = json.Unmarshal(sample.JSON, &decoded)
			value = decoded
		}
		v := iot.TelemetryValue{
			ModuleInstance: sample.ModuleInstance,
			Identifier:     sample.Identifier,
			Value:          value,
			ObservedAt:     sample.ObservedAt,
			ReceivedAt:     time.Now(),
		}
		if sample.History.Mode != 0 {
			rows = append(rows, iot.TelemetryHistoryRow{
				Did:            did,
				ModuleInstance: sample.ModuleInstance,
				Identifier:     sample.Identifier,
				Bool:           sample.Bool,
				Long:           sample.Long,
				Double:         sample.Double,
				Str:            sample.Str,
				JSON:           sample.JSON,
				ObservedAt:     sample.ObservedAt,
				History:        sample.History,
			})
		}
		items := s.latest[did]
		idx := slices.IndexFunc(items, func(it iot.TelemetryValue) bool {
			return it.ModuleInstance == v.ModuleInstance && it.Identifier == v.Identifier
		})
		if idx >= 0 {
			items[idx] = v
		} else {
			items = append(items, v)
		}
		s.latest[did] = items
	}
	return rows, nil
}

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	h, _ := newTestHandlerSvc(t)
	return h
}

func newTestHandlerSvc(t *testing.T) (http.Handler, *iot.Service) {
	t.Helper()
	reg, err := thingmodel.LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded() error = %v", err)
	}
	svc := iot.NewService(newMemStore(), &memTimeseries{}, reg)
	t.Cleanup(svc.Close)
	return New(Deps{
		Iot:         svc,
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		CORSOrigins: []string{"http://localhost:5173"},
	}), svc
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, path, nil)
	} else {
		req = httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestThingModelTemplateEndpoint(t *testing.T) {
	h := newTestHandler(t)
	res := do(t, h, http.MethodGet, "/api/v1/thing-model-templates", "")
	if res.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.Code)
	}
	body := res.Body.String()
	for _, want := range []string{`"templates"`, `"id":"env_sensor"`, `"identifier":"temperature"`, `"moduleInstance":"device"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %s: %s", want, body)
		}
	}
}

func TestIoTFlow(t *testing.T) {
	h := newTestHandler(t)

	res := do(t, h, http.MethodPost, "/api/v1/products",
		`{"code":"sensor-01","name":"传感器一号","templateId":"env_sensor"}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("create product status = %d, body = %s", res.Code, res.Body.String())
	}
	var createdProduct struct {
		Product iot.Product `json:"product"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &createdProduct); err != nil {
		t.Fatalf("unmarshal product: %v", err)
	}
	productID := createdProduct.Product.ID

	res = do(t, h, http.MethodPost, "/api/v1/devices",
		fmt.Sprintf(`{"productId":%d,"name":"温度节点 1","sn":"SN-0001"}`, productID))
	if res.Code != http.StatusCreated {
		t.Fatalf("create device status = %d, body = %s", res.Code, res.Body.String())
	}
	var createdDevice struct {
		Device iot.Device `json:"device"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &createdDevice); err != nil {
		t.Fatalf("unmarshal device: %v", err)
	}
	deviceID := createdDevice.Device.ID
	if createdDevice.Device.RootID != deviceID {
		t.Fatalf("device rootId = %d, want %d", createdDevice.Device.RootID, deviceID)
	}

	res = do(t, h, http.MethodPost, fmt.Sprintf("/api/v1/devices/%d/telemetry", deviceID),
		`{"items":[{"moduleInstance":"env_sensor","identifier":"temperature","value":23.5}]}`)
	if res.Code != http.StatusOK {
		t.Fatalf("report telemetry status = %d, body = %s", res.Code, res.Body.String())
	}
	if !strings.Contains(res.Body.String(), `"stored":1`) {
		t.Fatalf("report telemetry body = %s", res.Body.String())
	}

	res = do(t, h, http.MethodGet, fmt.Sprintf("/api/v1/devices/%d", deviceID), "")
	if res.Code != http.StatusOK {
		t.Fatalf("get device status = %d, body = %s", res.Code, res.Body.String())
	}
	body := res.Body.String()
	for _, want := range []string{`"identifier":"temperature"`, `"value":23.5`} {
		if !strings.Contains(body, want) {
			t.Fatalf("get device body missing %s: %s", want, body)
		}
	}
}

func TestIoTErrors(t *testing.T) {
	h := newTestHandler(t)
	ctx := context.Background()
	_ = ctx

	// 未知 modelId。
	res := do(t, h, http.MethodPost, "/api/v1/products", `{"code":"p1","name":"p","templateId":"nope"}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"code":"invalid_request"`) {
		t.Fatalf("unknown model: status = %d, body = %s", res.Code, res.Body.String())
	}
	// 不存在的设备。
	res = do(t, h, http.MethodGet, "/api/v1/devices/999", "")
	if res.Code != http.StatusNotFound || !strings.Contains(res.Body.String(), `"code":"device_not_found"`) {
		t.Fatalf("missing device: status = %d, body = %s", res.Code, res.Body.String())
	}
	// 非法 id。
	res = do(t, h, http.MethodGet, "/api/v1/devices/abc", "")
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"code":"invalid_id"`) {
		t.Fatalf("bad id: status = %d, body = %s", res.Code, res.Body.String())
	}
}

func TestTelemetryValidationErrors(t *testing.T) {
	h := newTestHandler(t)

	res := do(t, h, http.MethodPost, "/api/v1/products", `{"code":"sensor-01","name":"传感器一号","templateId":"env_sensor"}`)
	var p struct {
		Product iot.Product `json:"product"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &p)

	res = do(t, h, http.MethodPost, "/api/v1/devices", fmt.Sprintf(`{"productId":%d,"name":"dev","sn":"SN-1"}`, p.Product.ID))
	var d struct {
		Device iot.Device `json:"device"`
	}
	_ = json.Unmarshal(res.Body.Bytes(), &d)

	cases := []struct {
		name string
		body string
		code string
	}{
		{"unknown telemetry", `{"items":[{"moduleInstance":"env_sensor","identifier":"pressure","value":1}]}`, `"code":"unknown_telemetry"`},
		{"invalid value", `{"items":[{"moduleInstance":"env_sensor","identifier":"temperature","value":"hot"}]}`, `"code":"invalid_value"`},
		{"empty items", `{"items":[]}`, `"code":"invalid_request"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := do(t, h, http.MethodPost, fmt.Sprintf("/api/v1/devices/%d/telemetry", d.Device.ID), tc.body)
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), tc.code) {
				t.Fatalf("status = %d, body = %s, want 400 %s", res.Code, res.Body.String(), tc.code)
			}
		})
	}
}

func TestCORSPreflight(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/devices", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allow-origin = %q", got)
	}
}

func TestDeviceUpdateAndHistoryEndpoints(t *testing.T) {
	h, svc := newTestHandlerSvc(t)

	res := do(t, h, http.MethodPost, "/api/v1/products", `{"code":"sensor-01","name":"传感器一号","templateId":"env_sensor"}`)
	var p struct {
		Product iot.Product `json:"product"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &p); err != nil {
		t.Fatalf("unmarshal product: %v", err)
	}
	res = do(t, h, http.MethodPost, "/api/v1/devices", fmt.Sprintf(`{"productId":%d,"name":"dev","sn":"SN-1"}`, p.Product.ID))
	var d struct {
		Device iot.Device `json:"device"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &d); err != nil {
		t.Fatalf("unmarshal device: %v", err)
	}
	deviceID := d.Device.ID

	// 两次不同观测时间，形成两条温度历史。
	res = do(t, h, http.MethodPost, fmt.Sprintf("/api/v1/devices/%d/telemetry", deviceID),
		`{"items":[{"moduleInstance":"env_sensor","identifier":"temperature","value":23.5,"observedAt":"2026-12-22T01:00:00Z"}]}`)
	if res.Code != http.StatusOK {
		t.Fatalf("first report status = %d, body = %s", res.Code, res.Body.String())
	}
	res = do(t, h, http.MethodPost, fmt.Sprintf("/api/v1/devices/%d/telemetry", deviceID),
		`{"items":[{"moduleInstance":"env_sensor","identifier":"temperature","value":24.5,"observedAt":"2026-12-22T02:00:00Z"}]}`)
	if res.Code != http.StatusOK {
		t.Fatalf("second report status = %d, body = %s", res.Code, res.Body.String())
	}
	if err := svc.FlushHistory(context.Background()); err != nil {
		t.Fatalf("FlushHistory: %v", err)
	}

	// PATCH 名称与状态。
	res = do(t, h, http.MethodPatch, fmt.Sprintf("/api/v1/devices/%d", deviceID),
		`{"name":"  网关一号 ","lifecycleState":2}`)
	if res.Code != http.StatusOK {
		t.Fatalf("patch device status = %d, body = %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &d); err != nil {
		t.Fatalf("unmarshal patched device: %v", err)
	}
	if d.Device.Name != "网关一号" || d.Device.LifecycleState != iot.LifecycleDisabled {
		t.Fatalf("patched device = %+v", d.Device)
	}

	// 历史查询：raw 按时间升序，返回完整契约。
	res = do(t, h, http.MethodGet,
		fmt.Sprintf("/api/v1/devices/%d/telemetry/history?moduleInstance=env_sensor&identifier=temperature&from=2026-12-22T00:00:00Z&to=2026-12-22T03:00:00Z", deviceID), "")
	if res.Code != http.StatusOK {
		t.Fatalf("history status = %d, body = %s", res.Code, res.Body.String())
	}
	var hist iot.HistoryResult
	if err := json.Unmarshal(res.Body.Bytes(), &hist); err != nil {
		t.Fatalf("unmarshal history: %v", err)
	}
	if hist.Interval != iot.HistoryIntervalRaw || hist.DataType != "double" || len(hist.Points) != 2 {
		t.Fatalf("history = %+v, want raw double with 2 points", hist)
	}
	if hist.Points[0].Value != 23.5 || hist.Points[1].Value != 24.5 {
		t.Fatalf("history points = %+v, want [23.5, 24.5]", hist.Points)
	}

	// 时间窗过滤。
	res = do(t, h, http.MethodGet,
		fmt.Sprintf("/api/v1/devices/%d/telemetry/history?moduleInstance=env_sensor&identifier=temperature&from=2026-12-22T00:00:00Z&to=2026-12-22T01:30:00Z", deviceID), "")
	if err := json.Unmarshal(res.Body.Bytes(), &hist); err != nil {
		t.Fatalf("unmarshal history: %v", err)
	}
	if len(hist.Points) != 1 || hist.Points[0].Value != 23.5 {
		t.Fatalf("filtered history points = %+v, want only 23.5", hist.Points)
	}

	// 参数与领域错误。
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"patch empty", http.MethodPatch, fmt.Sprintf("/api/v1/devices/%d", deviceID), `{}`, http.StatusBadRequest, `"code":"invalid_request"`},
		{"patch bad state", http.MethodPatch, fmt.Sprintf("/api/v1/devices/%d", deviceID), `{"lifecycleState":9}`, http.StatusBadRequest, `"code":"invalid_request"`},
		{"patch missing", http.MethodPatch, "/api/v1/devices/999", `{"name":"x"}`, http.StatusNotFound, `"code":"device_not_found"`},
		{"history missing range", http.MethodGet, fmt.Sprintf("/api/v1/devices/%d/telemetry/history?moduleInstance=env_sensor&identifier=temperature", deviceID), "", http.StatusBadRequest, `"code":"invalid_request"`},
		{"history bad from", http.MethodGet, fmt.Sprintf("/api/v1/devices/%d/telemetry/history?moduleInstance=env_sensor&identifier=temperature&from=yesterday&to=2026-12-22T01:00:00Z", deviceID), "", http.StatusBadRequest, `"code":"invalid_request"`},
		{"history bad interval", http.MethodGet, fmt.Sprintf("/api/v1/devices/%d/telemetry/history?moduleInstance=env_sensor&identifier=temperature&from=2026-12-22T00:00:00Z&to=2026-12-22T01:00:00Z&interval=10m", deviceID), "", http.StatusBadRequest, `"code":"invalid_request"`},
		{"history missing device", http.MethodGet, "/api/v1/devices/999/telemetry/history?moduleInstance=env_sensor&identifier=temperature&from=2026-12-22T00:00:00Z&to=2026-12-22T01:00:00Z", "", http.StatusNotFound, `"code":"device_not_found"`},
		{"history unknown telemetry", http.MethodGet, fmt.Sprintf("/api/v1/devices/%d/telemetry/history?moduleInstance=env_sensor&identifier=pressure&from=2026-12-22T00:00:00Z&to=2026-12-22T01:00:00Z", deviceID), "", http.StatusBadRequest, `"code":"unknown_telemetry"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := do(t, h, tc.method, tc.path, tc.body)
			if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.code) {
				t.Fatalf("status = %d, body = %s, want %d %s", res.Code, res.Body.String(), tc.status, tc.code)
			}
		})
	}
}

func TestProductAndDeviceDeleteEndpoints(t *testing.T) {
	h := newTestHandler(t)

	res := do(t, h, http.MethodPost, "/api/v1/products", `{"code":"sensor-01","name":"传感器一号","templateId":"env_sensor","description":"旧描述"}`)
	var p struct {
		Product iot.Product `json:"product"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &p); err != nil {
		t.Fatalf("unmarshal product: %v", err)
	}
	productID := p.Product.ID

	// 新建的产品可编辑，code / modelId 不变。
	res = do(t, h, http.MethodPatch, fmt.Sprintf("/api/v1/products/%d", productID),
		`{"name":" 环境传感器 ","description":"新描述"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("patch product status = %d, body = %s", res.Code, res.Body.String())
	}
	if err := json.Unmarshal(res.Body.Bytes(), &p); err != nil {
		t.Fatalf("unmarshal patched product: %v", err)
	}
	if p.Product.Name != "环境传感器" || p.Product.Description != "新描述" || p.Product.Code != "sensor-01" {
		t.Fatalf("patched product = %+v", p.Product)
	}

	// 挂上级联设备：有设备时不能删产品。
	res = do(t, h, http.MethodPost, "/api/v1/devices", fmt.Sprintf(`{"productId":%d,"name":"gateway","sn":"SN-GW"}`, productID))
	var d struct {
		Device iot.Device `json:"device"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &d); err != nil {
		t.Fatalf("unmarshal device: %v", err)
	}
	rootID := d.Device.ID
	res = do(t, h, http.MethodPost, "/api/v1/devices", fmt.Sprintf(`{"productId":%d,"name":"child","sn":"SN-CH","parentId":%d}`, productID, rootID))
	if err := json.Unmarshal(res.Body.Bytes(), &d); err != nil {
		t.Fatalf("unmarshal child: %v", err)
	}
	childID := d.Device.ID

	res = do(t, h, http.MethodDelete, fmt.Sprintf("/api/v1/products/%d", productID), "")
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), `"code":"conflict"`) {
		t.Fatalf("delete product with devices: status = %d, body = %s", res.Code, res.Body.String())
	}

	// 有子设备时不能删父设备；叶子设备可删，删除后详情 404。
	res = do(t, h, http.MethodDelete, fmt.Sprintf("/api/v1/devices/%d", rootID), "")
	if res.Code != http.StatusConflict || !strings.Contains(res.Body.String(), `"code":"conflict"`) {
		t.Fatalf("delete root with child: status = %d, body = %s", res.Code, res.Body.String())
	}
	res = do(t, h, http.MethodDelete, fmt.Sprintf("/api/v1/devices/%d", childID), "")
	if res.Code != http.StatusNoContent {
		t.Fatalf("delete child: status = %d, body = %s", res.Code, res.Body.String())
	}
	res = do(t, h, http.MethodGet, fmt.Sprintf("/api/v1/devices/%d", childID), "")
	if res.Code != http.StatusNotFound {
		t.Fatalf("get deleted child: status = %d, body = %s", res.Code, res.Body.String())
	}

	// 设备清空后产品可删；重复删除 404。
	res = do(t, h, http.MethodDelete, fmt.Sprintf("/api/v1/devices/%d", rootID), "")
	if res.Code != http.StatusNoContent {
		t.Fatalf("delete root: status = %d, body = %s", res.Code, res.Body.String())
	}
	res = do(t, h, http.MethodDelete, fmt.Sprintf("/api/v1/products/%d", productID), "")
	if res.Code != http.StatusNoContent {
		t.Fatalf("delete product: status = %d, body = %s", res.Code, res.Body.String())
	}
	res = do(t, h, http.MethodDelete, fmt.Sprintf("/api/v1/products/%d", productID), "")
	if res.Code != http.StatusNotFound || !strings.Contains(res.Body.String(), `"code":"product_not_found"`) {
		t.Fatalf("delete missing product: status = %d, body = %s", res.Code, res.Body.String())
	}

	// 错误分支。
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"patch product empty", http.MethodPatch, fmt.Sprintf("/api/v1/products/%d", productID), `{}`, http.StatusBadRequest, `"code":"invalid_request"`},
		{"patch product missing", http.MethodPatch, "/api/v1/products/999", `{"name":"x"}`, http.StatusNotFound, `"code":"product_not_found"`},
		{"delete device bad id", http.MethodDelete, "/api/v1/devices/abc", "", http.StatusBadRequest, `"code":"invalid_id"`},
		{"delete device missing", http.MethodDelete, "/api/v1/devices/999", "", http.StatusNotFound, `"code":"device_not_found"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := do(t, h, tc.method, tc.path, tc.body)
			if res.Code != tc.status || !strings.Contains(res.Body.String(), tc.code) {
				t.Fatalf("status = %d, body = %s, want %d %s", res.Code, res.Body.String(), tc.status, tc.code)
			}
		})
	}
}

func TestProductThingModelEndpoint(t *testing.T) {
	h := newTestHandler(t)

	res := do(t, h, http.MethodPost, "/api/v1/products",
		`{"code":"sensor-01","name":"传感器一号","templateId":"env_sensor"}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("create product status = %d, body = %s", res.Code, res.Body.String())
	}
	var created struct {
		Product iot.Product `json:"product"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal product: %v", err)
	}
	if created.Product.ModelID != "sensor-01" {
		t.Fatalf("product.ModelID = %q, want product code sensor-01", created.Product.ModelID)
	}

	res = do(t, h, http.MethodGet, fmt.Sprintf("/api/v1/products/%d/thing-model", created.Product.ID), "")
	if res.Code != http.StatusOK {
		t.Fatalf("product model status = %d, body = %s", res.Code, res.Body.String())
	}
	body := res.Body.String()
	for _, want := range []string{`"id":"sensor-01"`, `"moduleId":"device"`, `"moduleId":"env_sensor"`, `"identifier":"reboot"`, `"identifier":"temperature"`, `"callType":"async"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("product model missing %s: %s", want, body)
		}
	}

	res = do(t, h, http.MethodGet, "/api/v1/products/999/thing-model", "")
	if res.Code != http.StatusNotFound || !strings.Contains(res.Body.String(), `"code":"product_not_found"`) {
		t.Fatalf("missing product model: status = %d, body = %s", res.Code, res.Body.String())
	}
}

func TestProductThingModelEditEndpoints(t *testing.T) {
	h := newTestHandler(t)

	res := do(t, h, http.MethodPost, "/api/v1/products",
		`{"code":"sensor-edit-http","name":"可编辑传感","templateId":"env_sensor"}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("create product status = %d, body = %s", res.Code, res.Body.String())
	}
	var created struct {
		Product iot.Product `json:"product"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	productID := created.Product.ID
	modelPath := fmt.Sprintf("/api/v1/products/%d/thing-model", productID)

	decodeModel := func(body []byte) thingmodel.ModelDetail {
		t.Helper()
		var wrap struct {
			Model thingmodel.ModelDetail `json:"model"`
		}
		if err := json.Unmarshal(body, &wrap); err != nil {
			t.Fatalf("decode model: %v body=%s", err, body)
		}
		return wrap.Model
	}

	res = do(t, h, http.MethodGet, modelPath, "")
	if res.Code != http.StatusOK {
		t.Fatalf("get model status = %d body = %s", res.Code, res.Body.String())
	}
	detail := decodeModel(res.Body.Bytes())
	for _, mod := range detail.Modules {
		if mod.Origin != thingmodel.OriginStandard {
			t.Fatalf("initial module %s origin = %q", mod.ModuleID, mod.Origin)
		}
		for _, fn := range append(append(append(append([]thingmodel.Function{}, mod.Properties...), mod.Telemetry...), mod.Services...), mod.Events...) {
			if fn.Origin != thingmodel.OriginStandard {
				t.Fatalf("initial function %s.%s origin = %q", mod.ModuleID, fn.Identifier, fn.Origin)
			}
		}
	}

	// 改名仍是 standard。
	res = do(t, h, http.MethodPatch, modelPath,
		`{"op":"rename","kind":"module","moduleId":"device","name":{"zh-CN":"设备信息","en":"Device Info","th":"ข้อมูลอุปกรณ์"}}`)
	if res.Code != http.StatusOK {
		t.Fatalf("rename status = %d body = %s", res.Code, res.Body.String())
	}
	detail = decodeModel(res.Body.Bytes())
	for _, mod := range detail.Modules {
		if mod.ModuleID == "device" && (mod.Origin != thingmodel.OriginStandard || mod.Name["zh-CN"] != "设备信息") {
			t.Fatalf("renamed module = %+v", mod)
		}
	}

	// 新增模块 + 四类功能都是 custom。
	res = do(t, h, http.MethodPatch, modelPath,
		`{"op":"add","kind":"module","moduleId":"custom_sensor","name":{"zh-CN":"自定义传感","en":"Custom Sensor","th":"เซ็นเซอร์กำหนดเอง"},"instances":{"kind":"SINGLE"}}`)
	if res.Code != http.StatusOK {
		t.Fatalf("add module status = %d body = %s", res.Code, res.Body.String())
	}
	editBodies := []string{
		`{"op":"add","kind":"property","moduleId":"custom_sensor","identifier":"level","name":{"zh-CN":"等级","en":"Level","th":"ระดับ"},"dataType":"int32","sourceMode":"device_only","valueSource":"device_report"}`,
		`{"op":"add","kind":"telemetry","moduleId":"custom_sensor","identifier":"voltage","name":{"zh-CN":"电压","en":"Voltage","th":"แรงดัน"},"dataType":"double","sourceMode":"device_only","history":{"mode":1}}`,
		`{"op":"add","kind":"service","moduleId":"device","identifier":"self_test","name":{"zh-CN":"自检","en":"Self Test","th":"ทดสอบตัวเอง"},"callType":"async"}`,
		`{"op":"add","kind":"event","moduleId":"env_sensor","identifier":"overheat","name":{"zh-CN":"过热","en":"Overheat","th":"ร้อนเกินไป"},"type":"alert"}`,
	}
	for _, body := range editBodies {
		res = do(t, h, http.MethodPatch, modelPath, body)
		if res.Code != http.StatusOK {
			t.Fatalf("edit %s status = %d body = %s", body, res.Code, res.Body.String())
		}
		detail = decodeModel(res.Body.Bytes())
	}
	checkOrigin := func(kind, moduleID, identifier, want string) {
		t.Helper()
		for _, mod := range detail.Modules {
			if mod.ModuleID != moduleID {
				continue
			}
			if kind == "module" {
				if mod.Origin != want {
					t.Fatalf("module %s origin = %q, want %q", moduleID, mod.Origin, want)
				}
				return
			}
			var list []thingmodel.Function
			switch kind {
			case "property":
				list = mod.Properties
			case "telemetry":
				list = mod.Telemetry
			case "service":
				list = mod.Services
			case "event":
				list = mod.Events
			}
			for _, fn := range list {
				if fn.Identifier == identifier {
					if fn.Origin != want {
						t.Fatalf("%s %s.%s origin = %q, want %q", kind, moduleID, identifier, fn.Origin, want)
					}
					return
				}
			}
			t.Fatalf("%s %s.%s not found", kind, moduleID, identifier)
		}
		t.Fatalf("module %s not found", moduleID)
	}
	checkOrigin("module", "custom_sensor", "", thingmodel.OriginCustom)
	checkOrigin("property", "custom_sensor", "level", thingmodel.OriginCustom)
	checkOrigin("telemetry", "custom_sensor", "voltage", thingmodel.OriginCustom)
	checkOrigin("service", "device", "self_test", thingmodel.OriginCustom)
	checkOrigin("event", "env_sensor", "overheat", thingmodel.OriginCustom)
	checkOrigin("telemetry", "env_sensor", "temperature", thingmodel.OriginStandard)

	// 恢复标准模板。
	res = do(t, h, http.MethodPost, modelPath+"/reset", "")
	if res.Code != http.StatusOK {
		t.Fatalf("reset status = %d body = %s", res.Code, res.Body.String())
	}
	detail = decodeModel(res.Body.Bytes())
	for _, mod := range detail.Modules {
		if mod.ModuleID == "custom_sensor" || mod.Origin != thingmodel.OriginStandard {
			t.Fatalf("module after reset = %+v", mod)
		}
		if mod.ModuleID == "device" && mod.Name["zh-CN"] == "设备信息" {
			t.Fatal("renamed module not restored after reset")
		}
		for _, fn := range append(append(append(append([]thingmodel.Function{}, mod.Properties...), mod.Telemetry...), mod.Services...), mod.Events...) {
			if fn.Origin != thingmodel.OriginStandard {
				t.Fatalf("function after reset origin = %q", fn.Origin)
			}
		}
	}

	// 参数/领域错误。
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"bad json", http.MethodPatch, modelPath, `{`, http.StatusBadRequest, `"code":"invalid_request"`},
		{"bad op", http.MethodPatch, modelPath, `{"op":"delete","kind":"module","moduleId":"device"}`, http.StatusBadRequest, `"code":"invalid_request"`},
		{"bad kind", http.MethodPatch, modelPath, `{"op":"rename","kind":"field","moduleId":"device","name":{"zh-CN":"a","en":"a","th":"a"}}`, http.StatusBadRequest, `"code":"invalid_request"`},
		{"missing product patch", http.MethodPatch, "/api/v1/products/999/thing-model", `{"op":"rename","kind":"module","moduleId":"device","name":{"zh-CN":"a","en":"a","th":"a"}}`, http.StatusNotFound, `"code":"product_not_found"`},
		{"missing product reset", http.MethodPost, "/api/v1/products/999/thing-model/reset", "", http.StatusNotFound, `"code":"product_not_found"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := do(t, h, tc.method, tc.path, tc.body)
			if r.Code != tc.status || !strings.Contains(r.Body.String(), tc.code) {
				t.Fatalf("status = %d body = %s, want %d %s", r.Code, r.Body.String(), tc.status, tc.code)
			}
		})
	}
}

func TestProductParamsAndThingModelDetail(t *testing.T) {
	h := newTestHandler(t)

	res := do(t, h, http.MethodPost, "/api/v1/products",
		`{"code":"screen-01","name":"双通道屏","templateId":"screen","params":{"outputCount":2,"mediaFormats":["mp4","jpg"]}}`)
	if res.Code != http.StatusCreated {
		t.Fatalf("create product status = %d, body = %s", res.Code, res.Body.String())
	}
	var created struct {
		Product iot.Product `json:"product"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal product: %v", err)
	}
	if created.Product.Params["outputCount"] != float64(2) {
		t.Fatalf("product params = %#v, want outputCount 2", created.Product.Params)
	}
	productID := created.Product.ID

	res = do(t, h, http.MethodPost, "/api/v1/products",
		`{"code":"screen-bad","name":"坏参数","templateId":"screen","params":{"outputCount":9}}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"code":"invalid_request"`) {
		t.Fatalf("invalid params status = %d, body = %s", res.Code, res.Body.String())
	}

	res = do(t, h, http.MethodGet, fmt.Sprintf("/api/v1/products/%d/thing-model", productID), "")
	if res.Code != http.StatusOK {
		t.Fatalf("thing-model status = %d, body = %s", res.Code, res.Body.String())
	}
	body := res.Body.String()
	for _, want := range []string{
		`"productParams":[`, `"key":"outputCount"`, `"actionCard":{"actions":[`,
		`"countSource":"outputCount"`, `"expandedInstances":["output:1","output:2"]`,
		`"paramKey":"mediaFormats"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("thing-model body missing %s: %s", want, body)
		}
	}

	res = do(t, h, http.MethodPost, "/api/v1/devices",
		fmt.Sprintf(`{"productId":%d,"name":"屏一号","sn":"SC-HTTP-1"}`, productID))
	if res.Code != http.StatusCreated {
		t.Fatalf("create device status = %d, body = %s", res.Code, res.Body.String())
	}
	var dev struct {
		Device iot.Device `json:"device"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &dev); err != nil {
		t.Fatalf("unmarshal device: %v", err)
	}

	res = do(t, h, http.MethodPost, fmt.Sprintf("/api/v1/devices/%d/telemetry", dev.Device.ID),
		`{"items":[{"moduleInstance":"output:2","identifier":"brightness","value":50}]}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"stored":1`) {
		t.Fatalf("report output:2 status = %d, body = %s", res.Code, res.Body.String())
	}
	res = do(t, h, http.MethodPost, fmt.Sprintf("/api/v1/devices/%d/telemetry", dev.Device.ID),
		`{"items":[{"moduleInstance":"output:3","identifier":"brightness","value":50}]}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"code":"unknown_telemetry"`) {
		t.Fatalf("report output:3 status = %d, body = %s", res.Code, res.Body.String())
	}

	res = do(t, h, http.MethodPatch, fmt.Sprintf("/api/v1/products/%d", productID), `{"params":{"outputCount":1}}`)
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"outputCount":1`) {
		t.Fatalf("patch params status = %d, body = %s", res.Code, res.Body.String())
	}
	res = do(t, h, http.MethodPatch, fmt.Sprintf("/api/v1/products/%d", productID), `{"params":{"outputCount":9}}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"code":"invalid_request"`) {
		t.Fatalf("patch invalid params status = %d, body = %s", res.Code, res.Body.String())
	}
	res = do(t, h, http.MethodPost, fmt.Sprintf("/api/v1/devices/%d/telemetry", dev.Device.ID),
		`{"items":[{"moduleInstance":"output:2","identifier":"brightness","value":50}]}`)
	if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), `"code":"unknown_telemetry"`) {
		t.Fatalf("report output:2 after shrink status = %d, body = %s", res.Code, res.Body.String())
	}

	res = do(t, h, http.MethodGet, "/api/v1/thing-model-templates", "")
	if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), `"id":"screen"`) ||
		!strings.Contains(res.Body.String(), `"productParams"`) || !strings.Contains(res.Body.String(), `"moduleInstance":"output:1"`) {
		t.Fatalf("templates = %s", res.Body.String())
	}
}
