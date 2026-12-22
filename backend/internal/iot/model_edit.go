package iot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"

	"go-ai-baseline/internal/thingmodel"
)

// ThingModelEditInput 是一次产品物模型编辑操作：只允许改显示名称或新增模块/功能。
// 标识符是寻址键，不提供修改入口；新增节点由服务端标记为 custom。
type ThingModelEditInput struct {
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
	if snap.TemplateID == "" {
		// 旧快照没有 templateId：能匹配内置模板时先补齐，避免编辑后无法恢复标准模板。
		if matched, matchErr := findStandardTemplate(s.models, product.ModelID, snap); matchErr == nil {
			snap.TemplateID = matched
		}
	}
	if err := applyThingModelEdit(&snap, in); err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "invalid thing model edit: %v", err)
	}
	updated, err := json.Marshal(snap)
	if err != nil {
		return thingmodel.ModelDetail{}, fmt.Errorf("marshal thing model snapshot: %w", err)
	}
	reg, err := thingmodel.LoadSnapshot(updated)
	if err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "invalid thing model edit: %v", err)
	}
	if err := s.store.UpdateProductModel(ctx, product.ID, updated); err != nil {
		return thingmodel.ModelDetail{}, err
	}
	s.modelCache.Store(product.ID, reg)
	return detailFromRegistry(reg, product)
}

// ResetThingModel 把产品物模型恢复为创建时的标准模板（快照模板 ID 缺失时按内容匹配内置模板）。
func (s *Service) ResetThingModel(ctx context.Context, productID int64) (thingmodel.ModelDetail, error) {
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
	if templateID != "" {
		if !s.models.HasModel(templateID) {
			return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "unknown baseline template %q", templateID)
		}
	} else {
		matched, err := findStandardTemplate(s.models, product.ModelID, snap)
		if err != nil {
			return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "%v", err)
		}
		templateID = matched
	}
	updated, err := s.models.ExportModel(templateID, product.ModelID)
	if err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "reset thing model: %v", err)
	}
	reg, err := thingmodel.LoadSnapshot(updated)
	if err != nil {
		return thingmodel.ModelDetail{}, newError(CodeInvalidRequest, "reset thing model: %v", err)
	}
	if err := s.store.UpdateProductModel(ctx, product.ID, updated); err != nil {
		return thingmodel.ModelDetail{}, err
	}
	s.modelCache.Store(product.ID, reg)
	return detailFromRegistry(reg, product)
}

func detailFromRegistry(reg *thingmodel.Registry, product Product) (thingmodel.ModelDetail, error) {
	detail, ok := reg.ModelDetail(product.ModelID, product.Params)
	if !ok {
		return thingmodel.ModelDetail{}, fmt.Errorf("thing model %q missing in product %d snapshot", product.ModelID, product.ID)
	}
	return detail, nil
}

func findStandardTemplate(models *thingmodel.Registry, modelID string, current thingmodel.Snapshot) (string, error) {
	current.TemplateID = ""
	for _, templateID := range models.ModelIDs() {
		raw, err := models.ExportModel(templateID, modelID)
		if err != nil {
			continue
		}
		candidate, err := thingmodel.ParseSnapshot(raw)
		if err != nil {
			continue
		}
		candidate.TemplateID = ""
		if reflect.DeepEqual(candidate, current) {
			return templateID, nil
		}
	}
	return "", errors.New("cannot determine standard template for product thing model")
}

func applyThingModelEdit(snap *thingmodel.Snapshot, in ThingModelEditInput) error {
	in.Op = strings.TrimSpace(in.Op)
	in.Kind = strings.TrimSpace(in.Kind)
	in.ModuleID = strings.TrimSpace(in.ModuleID)
	in.Identifier = strings.TrimSpace(in.Identifier)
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
