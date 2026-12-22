package iot

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"

	"go-ai-baseline/internal/thingmodel"
)

var productCodeRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,63}$`)

// Service 承载产品/设备/遥测的业务校验与编排。
// models 是内置物模型模板；每个产品创建时复制出自己的物模型快照，并缓存在 modelCache（按产品 ID）。
type Service struct {
	store      BusinessStore
	ts         TimeseriesStore
	history    *historyWriter
	models     *thingmodel.Registry
	modelCache sync.Map // productID(int64) -> *thingmodel.Registry
}

func NewService(store BusinessStore, ts TimeseriesStore, models *thingmodel.Registry) *Service {
	return &Service{
		store:   store,
		ts:      ts,
		history: newHistoryWriter(ts, nil),
		models:  models,
	}
}

// FlushHistory 等待异步历史写入队列清空；测试与退出时使用。
func (s *Service) FlushHistory(ctx context.Context) error {
	return s.history.Flush(ctx)
}

// Close 停止异步历史写入 worker 并排空已入队历史。
func (s *Service) Close() {
	s.history.Close()
}

// Templates 返回内置物模型模板摘要（按 id 排序），用于创建产品时选择模板。
func (s *Service) Templates() []thingmodel.ModelSummary {
	return s.models.ModelSummaries()
}

// ModelDetail 返回产品自有物模型的完整定义（产品与物模型 1:1）。
func (s *Service) ModelDetail(ctx context.Context, productID int64) (thingmodel.ModelDetail, error) {
	product, err := s.store.GetProduct(ctx, productID)
	if err != nil {
		return thingmodel.ModelDetail{}, err
	}
	reg, err := s.registryForProduct(ctx, product.ID)
	if err != nil {
		return thingmodel.ModelDetail{}, err
	}
	detail, ok := reg.ModelDetail(product.ModelID, product.Params)
	if !ok {
		return thingmodel.ModelDetail{}, fmt.Errorf("thing model %q missing in product %d snapshot", product.ModelID, product.ID)
	}
	return detail, nil
}

// registryForProduct 加载并缓存产品自有物模型（模型定义创建后不再变化）。
func (s *Service) registryForProduct(ctx context.Context, productID int64) (*thingmodel.Registry, error) {
	if cached, ok := s.modelCache.Load(productID); ok {
		return cached.(*thingmodel.Registry), nil
	}
	definition, err := s.store.GetProductModel(ctx, productID)
	if err != nil {
		return nil, err
	}
	reg, err := thingmodel.LoadSnapshot(definition)
	if err != nil {
		return nil, fmt.Errorf("load thing model for product %d: %w", productID, err)
	}
	actual, _ := s.modelCache.LoadOrStore(productID, reg)
	return actual.(*thingmodel.Registry), nil
}

// ---- 产品 ----

// CreateProductInput 创建产品：templateId 选择内置模板，产品据此获得自己的物模型（modelId = code）；
// params 按模板模型的 productParams 校验并补必填默认值，省略时按空对象处理（必填项须有 default）。
type CreateProductInput struct {
	Code        string         `json:"code"`
	Name        string         `json:"name"`
	TemplateID  string         `json:"templateId"`
	Description string         `json:"description"`
	Params      map[string]any `json:"params,omitempty"`
}

func (s *Service) ListProducts(ctx context.Context) ([]Product, error) {
	products, err := s.store.ListProducts(ctx)
	if err != nil {
		return nil, err
	}
	if products == nil {
		products = []Product{}
	}
	return products, nil
}

func (s *Service) CreateProduct(ctx context.Context, in CreateProductInput) (Product, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.TemplateID = strings.TrimSpace(in.TemplateID)
	in.Description = strings.TrimSpace(in.Description)

	if !productCodeRe.MatchString(in.Code) {
		return Product{}, newError(CodeInvalidRequest, "code must match %s", productCodeRe)
	}
	if in.Name == "" {
		return Product{}, newError(CodeInvalidRequest, "name is required")
	}
	if !s.models.HasModel(in.TemplateID) {
		return Product{}, newError(CodeInvalidRequest, "unknown templateId %q", in.TemplateID)
	}
	// 产品与物模型 1:1：复制模板生成产品自己的物模型，modelId 取产品编码（保持唯一且可读）。
	definition, err := s.models.ExportModel(in.TemplateID, in.Code)
	if err != nil {
		return Product{}, fmt.Errorf("export thing model template %q: %w", in.TemplateID, err)
	}
	paramsInput := in.Params
	if paramsInput == nil {
		paramsInput = map[string]any{}
	}
	params, err := s.models.ValidateProductParams(in.TemplateID, paramsInput)
	if err != nil {
		return Product{}, newError(CodeInvalidRequest, "invalid product params: %v", err)
	}
	return s.store.CreateProduct(ctx, Product{
		Code:        in.Code,
		Name:        in.Name,
		ModelID:     in.Code,
		Description: in.Description,
		Params:      params,
	}, definition)
}

// UpdateProductInput 是产品局部更新的字段；nil 表示不修改。code 与物模型创建后不可改。
// Params 非 nil 时整体替换并按产品自有物模型的 productParams 重新校验（缺省必填项取默认值）。
type UpdateProductInput struct {
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	Params      *map[string]any `json:"params"`
}

// UpdateProduct 修改产品名称、描述与产品参数；code 与物模型（产品自有）创建后不可改。
func (s *Service) UpdateProduct(ctx context.Context, id int64, in UpdateProductInput) (Product, error) {
	if in.Name == nil && in.Description == nil && in.Params == nil {
		return Product{}, newError(CodeInvalidRequest, "name, description or params is required")
	}
	p, err := s.store.GetProduct(ctx, id)
	if err != nil {
		return Product{}, err
	}
	name := p.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return Product{}, newError(CodeInvalidRequest, "name must not be empty")
		}
	}
	description := p.Description
	if in.Description != nil {
		description = strings.TrimSpace(*in.Description)
	}
	params := p.Params
	if in.Params != nil {
		reg, err := s.registryForProduct(ctx, p.ID)
		if err != nil {
			return Product{}, err
		}
		validated, err := reg.ValidateProductParams(p.ModelID, *in.Params)
		if err != nil {
			return Product{}, newError(CodeInvalidRequest, "invalid product params: %v", err)
		}
		params = validated
	}
	return s.store.UpdateProduct(ctx, id, name, description, params)
}

// DeleteProduct 删除产品（自有物模型随产品级联删除）；仍有设备挂在其下时由 store 返回 conflict。
func (s *Service) DeleteProduct(ctx context.Context, id int64) error {
	if err := s.store.DeleteProduct(ctx, id); err != nil {
		return err
	}
	s.modelCache.Delete(id)
	return nil
}

// ---- 设备 ----

type CreateDeviceInput struct {
	ProductID int64  `json:"productId"`
	Name      string `json:"name"`
	SN        string `json:"sn"`
	ParentID  *int64 `json:"parentId"`
}

func (s *Service) ListDevices(ctx context.Context) ([]Device, error) {
	devices, err := s.store.ListDevices(ctx)
	if err != nil {
		return nil, err
	}
	if devices == nil {
		devices = []Device{}
	}
	return devices, nil
}

func (s *Service) CreateDevice(ctx context.Context, in CreateDeviceInput) (Device, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.SN = strings.TrimSpace(in.SN)

	if in.ProductID <= 0 {
		return Device{}, newError(CodeInvalidRequest, "productId is required")
	}
	if in.Name == "" {
		return Device{}, newError(CodeInvalidRequest, "name is required")
	}
	if in.SN == "" {
		return Device{}, newError(CodeInvalidRequest, "sn is required")
	}

	product, err := s.store.GetProduct(ctx, in.ProductID)
	if err != nil {
		return Device{}, err
	}
	if in.ParentID != nil {
		if _, err := s.store.GetDevice(ctx, *in.ParentID); err != nil {
			return Device{}, err
		}
	}
	dev, err := s.store.CreateDevice(ctx, Device{
		ProductID:   in.ProductID,
		ProductName: product.Name,
		ModelID:     product.ModelID,
		Name:        in.Name,
		SN:          in.SN,
		ParentID:    in.ParentID,
	})
	if err != nil {
		return Device{}, err
	}
	return dev, nil
}

// GetDevice 返回设备及其全部遥测最新值。
func (s *Service) GetDevice(ctx context.Context, id int64) (Device, []TelemetryValue, error) {
	dev, err := s.store.GetDevice(ctx, id)
	if err != nil {
		return Device{}, nil, err
	}
	latest, err := s.store.ListLatestTelemetry(ctx, id)
	if err != nil {
		return Device{}, nil, err
	}
	if latest == nil {
		latest = []TelemetryValue{}
	}
	return dev, latest, nil
}

// UpdateDeviceInput 是设备局部更新的字段；nil 表示不修改。
type UpdateDeviceInput struct {
	Name           *string `json:"name"`
	LifecycleState *int16  `json:"lifecycleState"`
}

// UpdateDevice 修改设备名称与生命周期状态（1 启用、2 停用）。
func (s *Service) UpdateDevice(ctx context.Context, id int64, in UpdateDeviceInput) (Device, error) {
	if in.Name == nil && in.LifecycleState == nil {
		return Device{}, newError(CodeInvalidRequest, "name or lifecycleState is required")
	}
	dev, err := s.store.GetDevice(ctx, id)
	if err != nil {
		return Device{}, err
	}

	name := dev.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return Device{}, newError(CodeInvalidRequest, "name must not be empty")
		}
	}
	state := dev.LifecycleState
	if in.LifecycleState != nil {
		state = *in.LifecycleState
		if state != LifecycleEnabled && state != LifecycleDisabled {
			return Device{}, newError(CodeInvalidRequest,
				"lifecycleState must be %d (enabled) or %d (disabled)", LifecycleEnabled, LifecycleDisabled)
		}
	}
	return s.store.UpdateDevice(ctx, id, name, state)
}

// DeleteDevice 删除设备（业务库设备与最新值随之删除）；时序库历史保留到保留期整块清理。
// 仍有子设备时由 store 返回 conflict。
func (s *Service) DeleteDevice(ctx context.Context, id int64) error {
	return s.store.DeleteDevice(ctx, id)
}

// ---- 遥测 ----

type TelemetryInput struct {
	ModuleInstance string     `json:"moduleInstance"`
	Identifier     string     `json:"identifier"`
	Value          any        `json:"value"`
	ObservedAt     *time.Time `json:"observedAt,omitempty"`
}

// ReportTelemetry 按设备所属产品的物模型校验遥测项，写入最新值（并按历史策略写历史）。
func (s *Service) ReportTelemetry(ctx context.Context, did int64, inputs []TelemetryInput) (int, error) {
	dev, err := s.store.GetDevice(ctx, did)
	if err != nil {
		return 0, err
	}
	product, err := s.store.GetProduct(ctx, dev.ProductID)
	if err != nil {
		return 0, err
	}
	if len(inputs) == 0 {
		return 0, newError(CodeInvalidRequest, "items must not be empty")
	}
	reg, err := s.registryForProduct(ctx, product.ID)
	if err != nil {
		return 0, err
	}

	now := time.Now().UTC()
	samples := make([]TelemetrySample, 0, len(inputs))
	for _, in := range inputs {
		in.ModuleInstance = strings.TrimSpace(in.ModuleInstance)
		in.Identifier = strings.TrimSpace(in.Identifier)

		fn, ok := reg.LookupTelemetry(product.ModelID, in.ModuleInstance, in.Identifier, product.Params)
		if !ok {
			return 0, newError(CodeUnknownTelemetry,
				"unknown telemetry %s.%s for model %s", in.ModuleInstance, in.Identifier, product.ModelID)
		}
		sample, err := buildSample(in, fn, reg)
		if err != nil {
			return 0, err
		}
		sample.ObservedAt = now
		if in.ObservedAt != nil && !in.ObservedAt.IsZero() {
			sample.ObservedAt = in.ObservedAt.UTC()
		}
		sample.History = historyPolicy(fn)
		samples = append(samples, sample)
	}

	rows, err := s.store.SaveSamples(ctx, did, samples)
	if err != nil {
		return 0, err
	}
	// 业务事务已提交；历史候选行投递到异步写入队列，失败不影响本次上报。
	s.history.enqueue(rows)
	return len(samples), nil
}

// HistoryTelemetry 按时间范围与粒度查询设备历史遥测；时间条件由时序库实现写成 SQL 字面量。
func (s *Service) HistoryTelemetry(ctx context.Context, did int64, q HistoryQuery) (HistoryResult, error) {
	q.ModuleInstance = strings.TrimSpace(q.ModuleInstance)
	q.Identifier = strings.TrimSpace(q.Identifier)
	q.Interval = strings.TrimSpace(q.Interval)
	if q.ModuleInstance == "" || q.Identifier == "" {
		return HistoryResult{}, newError(CodeInvalidRequest, "moduleInstance and identifier are required")
	}
	if q.From.IsZero() || q.To.IsZero() {
		return HistoryResult{}, newError(CodeInvalidRequest, "from and to are required")
	}
	if q.From.After(q.To) {
		return HistoryResult{}, newError(CodeInvalidRequest, "from must not be after to")
	}
	span := q.To.Sub(q.From)
	if span > MaxHistorySpan {
		return HistoryResult{}, newError(CodeInvalidRequest, "time span must not exceed 31 days")
	}

	dev, err := s.store.GetDevice(ctx, did)
	if err != nil {
		return HistoryResult{}, err
	}
	product, err := s.store.GetProduct(ctx, dev.ProductID)
	if err != nil {
		return HistoryResult{}, err
	}
	reg, err := s.registryForProduct(ctx, product.ID)
	if err != nil {
		return HistoryResult{}, err
	}
	fn, ok := reg.LookupTelemetry(dev.ModelID, q.ModuleInstance, q.Identifier, product.Params)
	if !ok {
		return HistoryResult{}, newError(CodeUnknownTelemetry,
			"unknown telemetry %s.%s for model %s", q.ModuleInstance, q.Identifier, dev.ModelID)
	}

	interval, err := resolveHistoryInterval(span, fn.DataType, q.Interval)
	if err != nil {
		return HistoryResult{}, err
	}
	q.Interval = interval
	points, err := s.ts.QueryHistory(ctx, did, q, fn.DataType)
	if err != nil {
		return HistoryResult{}, err
	}
	if points == nil {
		points = []HistoryPoint{}
	}
	return HistoryResult{
		ModuleInstance: q.ModuleInstance,
		Identifier:     q.Identifier,
		DataType:       fn.DataType,
		Unit:           fn.Unit,
		Interval:       interval,
		Points:         points,
	}, nil
}

func isNumericDataType(dataType string) bool {
	switch dataType {
	case "int32", "int64", "float", "double":
		return true
	default:
		return false
	}
}

func historyBucketDuration(interval string) time.Duration {
	switch interval {
	case HistoryInterval5m:
		return 5 * time.Minute
	case HistoryInterval1h:
		return time.Hour
	default:
		return 24 * time.Hour
	}
}

func resolveHistoryInterval(span time.Duration, dataType, requested string) (string, error) {
	numeric := isNumericDataType(dataType)
	if requested != "" {
		switch requested {
		case HistoryIntervalRaw:
			if span > RawHistoryMaxSpan {
				return "", newError(CodeInvalidRequest, "raw interval time span must not exceed 1 day")
			}
			return HistoryIntervalRaw, nil
		case HistoryInterval5m, HistoryInterval1h, HistoryInterval1d:
			if !numeric {
				return "", newError(CodeInvalidRequest, "non-numeric telemetry only supports raw interval")
			}
			if span/historyBucketDuration(requested) > MaxHistoryPoints {
				return "", newError(CodeInvalidRequest,
					"interval %s yields more than %d points; use a coarser interval", requested, MaxHistoryPoints)
			}
			return requested, nil
		default:
			return "", newError(CodeInvalidRequest, "interval must be raw, 5m, 1h or 1d")
		}
	}
	if span <= RawHistoryMaxSpan {
		return HistoryIntervalRaw, nil
	}
	if numeric {
		for _, candidate := range []string{HistoryInterval5m, HistoryInterval1h, HistoryInterval1d} {
			if span/historyBucketDuration(candidate) <= MaxHistoryPoints {
				return candidate, nil
			}
		}
	}
	return "", newError(CodeInvalidRequest, "non-numeric telemetry only supports raw interval within 1 day")
}

func historyPolicy(fn *thingmodel.Function) HistoryPolicy {
	if fn.History == nil {
		return HistoryPolicy{}
	}
	mode := fn.History.EffectiveMode()
	if mode == thingmodel.HistoryModeNone {
		return HistoryPolicy{}
	}
	policy := HistoryPolicy{Mode: mode}
	if mode == thingmodel.HistoryModeInterval && fn.History.IntervalSeconds != nil {
		policy.Interval = time.Duration(*fn.History.IntervalSeconds) * time.Second
	}
	return policy
}

func buildSample(in TelemetryInput, fn *thingmodel.Function, reg *thingmodel.Registry) (TelemetrySample, error) {
	if err := reg.ValidateTelemetryValue(fn, in.Value); err != nil {
		return TelemetrySample{}, newError(CodeInvalidValue,
			"value for %s.%s is invalid: %v", in.ModuleInstance, in.Identifier, err)
	}
	sample := TelemetrySample{ModuleInstance: in.ModuleInstance, Identifier: in.Identifier}
	invalid := func() (TelemetrySample, error) {
		return TelemetrySample{}, newError(CodeInvalidValue,
			"value for %s.%s must be %s", in.ModuleInstance, in.Identifier, fn.DataType)
	}

	// 落库列映射：bool→bool_val；int32/int64/enum/date→long_val（date 为毫秒时间戳）；
	// float/double→double_val；text→str_val；struct/array→json_val。
	switch fn.DataType {
	case "bool":
		v, ok := in.Value.(bool)
		if !ok {
			return invalid()
		}
		sample.Bool = &v
	case "int32", "int64", "enum", "date":
		v, ok := toInt64(in.Value)
		if !ok {
			return invalid()
		}
		sample.Long = &v
	case "float", "double":
		v, ok := toFloat64(in.Value)
		if !ok {
			return invalid()
		}
		sample.Double = &v
	case "text":
		v, ok := in.Value.(string)
		if !ok {
			return invalid()
		}
		sample.Str = &v
	case "struct", "array":
		raw, err := json.Marshal(in.Value)
		if err != nil {
			return invalid()
		}
		sample.JSON = raw
	default:
		return invalid()
	}
	return sample, nil
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float32:
		return float64(n), true
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || n < math.MinInt64 || n > math.MaxInt64 {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}
