package iot

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"go-ai-baseline/internal/thingmodel"
)

// ThingModelEditInput 是一次产品物模型编辑操作：只允许改显示名称或新增模块/功能。
// 标识符是寻址键，不提供修改入口；新增节点由服务端标记为 custom。
type ThingModelEditInput struct {
	AccessMode  string                `json:"accessMode,omitempty"`
	WriteMode   string                `json:"writeMode,omitempty"`
	Op          string                `json:"op"`
	Kind        string                `json:"kind"`
	ModuleID    string                `json:"moduleId"`
	Identifier  string                `json:"identifier"`
	Name        map[string]string     `json:"name"`
	Description string                `json:"description,omitempty"`
	Instances   *thingmodel.Instances `json:"instances,omitempty"`
	DataType    string                `json:"dataType,omitempty"`
	Unit        string                `json:"unit,omitempty"`
	Specs       *thingmodel.Specs     `json:"specs,omitempty"`
	SourceMode  string                `json:"sourceMode,omitempty"`
	ValueSource string                `json:"valueSource,omitempty"`
	ParamKey    string                `json:"paramKey,omitempty"`
	History     *thingmodel.History   `json:"history,omitempty"`
	CallType    string                `json:"callType,omitempty"`
	Input       []thingmodel.ParamRef `json:"input,omitempty"`
	Output      []thingmodel.ParamRef `json:"output,omitempty"`
	Type        string                `json:"type,omitempty"`
	Params      []thingmodel.ParamRef `json:"params,omitempty"`
}

// EditThingModel 对产品自有物模型执行一次改名或新增操作，保存后刷新产品物模型缓存。
func (s *Service) EditThingModel(ctx context.Context, productID int64, in ThingModelEditInput) (thingmodel.ModelDetail, error) {
	if err := requirePermission(ctx, PermWrite); err != nil {
		return thingmodel.ModelDetail{}, err
	}
	s.modelEditMu.Lock()
	defer s.modelEditMu.Unlock()

	product, err := s.store.GetProduct(ctx, productID)
	if err != nil {
		return thingmodel.ModelDetail{}, err
	}
	definition, err := s.store.GetProductModel(ctx, product.ID)
	if err != nil {
		return thingmodel.ModelDetail{}, err
	}
	snap, err := thingmodel.ParseSnapshot(definition)
	if err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "invalid thing model snapshot: %v", err)
	}
	in.Op = strings.TrimSpace(in.Op)
	in.Kind = strings.TrimSpace(in.Kind)
	in.ModuleID = strings.TrimSpace(in.ModuleID)
	in.Identifier = strings.TrimSpace(in.Identifier)
	if err := applyThingModelEdit(&snap, in); err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "invalid thing model edit: %v", err)
	}
	if err := s.checkTelemetryReuse(ctx, product.ID, &snap, in); err != nil {
		return thingmodel.ModelDetail{}, err
	}
	updated, err := json.Marshal(snap)
	if err != nil {
		return thingmodel.ModelDetail{}, fmt.Errorf("marshal thing model snapshot: %w", err)
	}
	reg, err := thingmodel.LoadSnapshot(updated)
	if err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "invalid thing model edit: %v", err)
	}
	if _, err := reg.ValidateProductParams(product.ModelID, product.Params); err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "product params: %v", err)
	}
	if err := s.store.UpdateProductModel(ctx, product.ID, updated); err != nil {
		return thingmodel.ModelDetail{}, err
	}
	s.modelCache.Store(modelKey{TenantIDFromContext(ctx), product.ID}, reg)
	return detailFromRegistry(reg, product)
}

// ResetThingModel 把产品物模型恢复为创建时的标准模板。
func (s *Service) ResetThingModel(ctx context.Context, productID int64) (thingmodel.ModelDetail, error) {
	if err := requirePermission(ctx, PermWrite); err != nil {
		return thingmodel.ModelDetail{}, err
	}
	s.modelEditMu.Lock()
	defer s.modelEditMu.Unlock()

	product, err := s.store.GetProduct(ctx, productID)
	if err != nil {
		return thingmodel.ModelDetail{}, err
	}
	definition, err := s.store.GetProductModel(ctx, product.ID)
	if err != nil {
		return thingmodel.ModelDetail{}, err
	}
	snap, err := thingmodel.ParseSnapshot(definition)
	if err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "invalid thing model snapshot: %v", err)
	}
	templateID := snap.TemplateID
	if !s.models.HasModel(templateID) {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "unknown baseline template %q", templateID)
	}
	updated, err := s.models.ExportModel(templateID, product.ModelID)
	if err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "reset thing model: %v", err)
	}
	updated, err = s.retainTelemetryFormats(ctx, product.ID, snap, updated)
	if err != nil {
		return thingmodel.ModelDetail{}, err
	}
	reg, err := thingmodel.LoadSnapshot(updated)
	if err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "reset thing model: %v", err)
	}
	if _, err := reg.ValidateProductParams(product.ModelID, product.Params); err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "product params: %v", err)
	}
	if err := s.store.UpdateProductModel(ctx, product.ID, updated); err != nil {
		return thingmodel.ModelDetail{}, err
	}
	s.modelCache.Store(modelKey{TenantIDFromContext(ctx), product.ID}, reg)
	return detailFromRegistry(reg, product)
}

func (s *Service) checkTelemetryReuse(ctx context.Context, productID int64, snap *thingmodel.Snapshot, in ThingModelEditInput) error {
	if in.Op != "add" || in.Kind != "telemetry" {
		return nil
	}
	key := in.ModuleID + "." + in.Identifier
	prior, ok := snap.RetainedTelemetry[key]
	if !ok {
		return nil
	}
	if prior.DataType != in.DataType || prior.Unit != in.Unit {
		// The last device carrying this key may have been deleted since reset.
		observed, err := s.store.ObservedTelemetryKeys(ctx, productID)
		if err != nil {
			return err
		}
		if observed[key] {
			return newError(CodeConflict, "telemetry %s has observations with data type %s and unit %q, use another identifier", key, prior.DataType, prior.Unit)
		}
	}
	// Once restored the active definition records the format again.
	delete(snap.RetainedTelemetry, key)
	return nil
}

// A reset removes custom definitions, but the device's latest and history rows
// still share the same address. Keep format information only for observed keys.
func (s *Service) retainTelemetryFormats(ctx context.Context, productID int64, old thingmodel.Snapshot, template []byte) ([]byte, error) {
	observed, err := s.store.ObservedTelemetryKeys(ctx, productID)
	if err != nil {
		return nil, err
	}
	formats := make(map[string]thingmodel.TelemetryFormat)
	for key, format := range old.RetainedTelemetry {
		if observed[key] {
			formats[key] = format
		}
	}
	for _, module := range old.Modules {
		for _, fn := range module.Telemetry {
			key := module.ModuleID + "." + fn.Identifier
			if fn.Origin == thingmodel.OriginCustom && observed[key] {
				formats[key] = thingmodel.TelemetryFormat{DataType: fn.DataType, Unit: fn.Unit}
			}
		}
	}
	if len(formats) == 0 {
		return template, nil
	}
	reset, err := thingmodel.ParseSnapshot(template)
	if err != nil {
		return nil, err
	}
	reset.RetainedTelemetry = formats
	return json.Marshal(reset)
}

func detailFromRegistry(reg *thingmodel.Registry, product Product) (thingmodel.ModelDetail, error) {
	detail, ok := reg.ModelDetail(product.ModelID, product.Params)
	if !ok {
		return thingmodel.ModelDetail{}, fmt.Errorf("thing model %q missing in product %d snapshot", product.ModelID, product.ID)
	}
	return detail, nil
}

func applyThingModelEdit(snap *thingmodel.Snapshot, in ThingModelEditInput) error {
	if (in.Kind != "property" || in.Op != "add") && (in.AccessMode != "" || in.WriteMode != "") {
		return fmt.Errorf("accessMode and writeMode are only valid when adding properties")
	}
	switch in.Op {
	case "rename":
		return renameThingModelNode(snap, in)
	case "add":
		return addThingModelNode(snap, in)
	default:
		return fmt.Errorf("op must be rename or add")
	}
}

func renameThingModelNode(snap *thingmodel.Snapshot, in ThingModelEditInput) error {
	if in.Kind == "module" && in.Identifier != "" {
		return fmt.Errorf("module rename cannot carry identifier")
	}
	mod := findModule(snap, in.ModuleID)
	if mod == nil {
		return fmt.Errorf("module %q not found", in.ModuleID)
	}
	if in.Kind == "module" {
		mod.Name = thingmodel.I18n(in.Name)
		return nil
	}
	list, err := functionList(mod, in.Kind)
	if err != nil {
		return err
	}
	if in.Identifier == "" {
		return fmt.Errorf("%s rename requires identifier", in.Kind)
	}
	for i := range *list {
		if (*list)[i].Identifier == in.Identifier {
			(*list)[i].Name = thingmodel.I18n(in.Name)
			return nil
		}
	}
	return fmt.Errorf("%s %s.%s not found", in.Kind, in.ModuleID, in.Identifier)
}

func addThingModelNode(snap *thingmodel.Snapshot, in ThingModelEditInput) error {
	if in.Kind == "module" {
		if in.ModuleID == "" {
			return fmt.Errorf("moduleId is required")
		}
		if in.Identifier != "" {
			return fmt.Errorf("module add cannot carry identifier")
		}
		if findModule(snap, in.ModuleID) != nil {
			return fmt.Errorf("module %q already exists", in.ModuleID)
		}
		snap.Modules = append(snap.Modules, thingmodel.Definition{
			SchemaVersion: 1,
			ModuleID:      in.ModuleID,
			Revision:      "custom",
			Languages:     []string{"zh-CN", "en", "th"},
			Name:          thingmodel.I18n(in.Name),
			Description:   in.Description,
			Instances:     in.Instances,
			Origin:        thingmodel.OriginCustom,
		})
		snap.Model.ModuleRefs = append(snap.Model.ModuleRefs, in.ModuleID)
		return nil
	}
	if in.ModuleID == "" || in.Identifier == "" {
		return fmt.Errorf("%s add requires moduleId and identifier", in.Kind)
	}
	mod := findModule(snap, in.ModuleID)
	if mod == nil {
		return fmt.Errorf("module %q not found", in.ModuleID)
	}
	list, err := functionList(mod, in.Kind)
	if err != nil {
		return err
	}
	fn := thingmodel.Function{
		Identifier: in.Identifier,
		Name:       thingmodel.I18n(in.Name),
		Origin:     thingmodel.OriginCustom,
	}
	switch in.Kind {
	case "property":
		fn.DataType = in.DataType
		fn.Unit = in.Unit
		fn.Specs = in.Specs
		fn.SourceMode = in.SourceMode
		fn.ValueSource = in.ValueSource
		fn.ParamKey = in.ParamKey
		fn.AccessMode = in.AccessMode
		fn.WriteMode = in.WriteMode
	case "telemetry":
		fn.DataType = in.DataType
		fn.Unit = in.Unit
		fn.Specs = in.Specs
		fn.SourceMode = in.SourceMode
		fn.History = in.History
	case "service":
		fn.CallType = in.CallType
		fn.Input = in.Input
		fn.Output = in.Output
	case "event":
		fn.Type = in.Type
		fn.Params = in.Params
	}
	*list = append(*list, fn)
	return nil
}

func findModule(snap *thingmodel.Snapshot, moduleID string) *thingmodel.Definition {
	for i := range snap.Modules {
		if snap.Modules[i].ModuleID == moduleID {
			return &snap.Modules[i]
		}
	}
	return nil
}

func functionList(mod *thingmodel.Definition, kind string) (*[]thingmodel.Function, error) {
	switch kind {
	case "property":
		return &mod.Properties, nil
	case "telemetry":
		return &mod.Telemetry, nil
	case "service":
		return &mod.Services, nil
	case "event":
		return &mod.Events, nil
	default:
		return nil, fmt.Errorf("kind must be module, property, telemetry, service or event")
	}
}
