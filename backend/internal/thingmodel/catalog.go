package thingmodel

import "sort"

// Registry 是加载并校验后的只读物模型集合：模块、模型、功能、字段、枚举、产品参数与动作卡片。
type Registry struct {
	modules           map[string]*Definition
	models            map[string]*Definition
	fields            map[string]*Field
	enums             map[string][]EnumValue
	functions         map[string]*functionEntry
	functionsByModule map[string][]string
	functionsByModel  map[string][]string
	productParams     map[string][]ProductParamDef
	actionCards       map[string][]ActionDef
}

// TelemetrySpec 是模型对外暴露的一个遥测项（模块实例 + 标识符）。
type TelemetrySpec struct {
	ModuleInstance string `json:"moduleInstance"`
	Identifier     string `json:"identifier"`
	Name           I18n   `json:"name"`
	DataType       string `json:"dataType"`
	Unit           string `json:"unit,omitempty"`
	HistoryMode    int    `json:"historyMode"`
}

// ModelSummary 是创建产品时模板列表展示的模型摘要。
type ModelSummary struct {
	ID            string            `json:"id"`
	Name          I18n              `json:"name"`
	Revision      string            `json:"revision"`
	Modules       []string          `json:"modules"`
	ProductParams []ProductParamDef `json:"productParams"`
	Telemetry     []TelemetrySpec   `json:"telemetry"`
}

// ModuleDetail 是模型详情里展开的一个模块（含四类功能、字段、枚举与展开后的实例）。
type ModuleDetail struct {
	ModuleID          string                 `json:"moduleId"`
	Name              I18n                   `json:"name"`
	Description       string                 `json:"description,omitempty"`
	Instances         *Instances             `json:"instances,omitempty"`
	ExpandedInstances []string               `json:"expandedInstances"`
	Properties        []Function             `json:"properties,omitempty"`
	Telemetry         []Function             `json:"telemetry,omitempty"`
	Services          []Function             `json:"services,omitempty"`
	Events            []Function             `json:"events,omitempty"`
	Fields            map[string]Field       `json:"fields,omitempty"`
	Enums             map[string][]EnumValue `json:"enums,omitempty"`
	Origin            string                 `json:"origin"`
}

// ModelDetail 是单个模型的完整展开，供物模型查看与设备详情页使用。
type ModelDetail struct {
	ID            string            `json:"id"`
	Name          I18n              `json:"name"`
	Description   string            `json:"description,omitempty"`
	Revision      string            `json:"revision"`
	FunctionRefs  []string          `json:"functionRefs,omitempty"`
	ProductParams []ProductParamDef `json:"productParams"`
	ActionCard    *ActionCard       `json:"actionCard,omitempty"`
	Modules       []ModuleDetail    `json:"modules"`
}

// HasModel 判断模型是否存在。
func (r *Registry) HasModel(id string) bool {
	_, ok := r.models[id]
	return ok
}

// Function 按全名「模块.标识符」查询功能定义，同时返回类别（properties/telemetry/services/events）。
func (r *Registry) Function(fullName string) (*Function, string, bool) {
	entry, ok := r.functions[fullName]
	if !ok {
		return nil, "", false
	}
	return entry.def, entry.category, true
}

// FunctionsByCategory 返回某类别的全部功能（按全名排序）。
func (r *Registry) FunctionsByCategory(category string) []*Function {
	names := sortedStringKeys(r.functions)
	out := make([]*Function, 0)
	for _, name := range names {
		if entry := r.functions[name]; entry.category == category {
			out = append(out, entry.def)
		}
	}
	return out
}

// FunctionsOfModel 返回模型下的全部功能全名（moduleRefs 的模块功能在前，functionRefs 单项在后）。
func (r *Registry) FunctionsOfModel(modelID string) []string {
	return append([]string(nil), r.functionsByModel[modelID]...)
}

// Field 查询全局字段定义。
func (r *Registry) Field(key string) (*Field, bool) {
	field, ok := r.fields[key]
	return field, ok
}

// Module 查询模块定义。
func (r *Registry) Module(name string) (*Definition, bool) {
	mod, ok := r.modules[name]
	return mod, ok
}

// ProductParams 返回模型声明的产品参数定义。
func (r *Registry) ProductParams(modelID string) []ProductParamDef {
	return append([]ProductParamDef{}, r.productParams[modelID]...)
}

// ActionCards 返回模型声明的动作卡片（已按 priority 升序），没有则为空。
func (r *Registry) ActionCards(modelID string) []ActionDef {
	return append([]ActionDef(nil), r.actionCards[modelID]...)
}

// EnumOptions 返回枚举取值表。
func (r *Registry) EnumOptions(enumKey string) []EnumValue {
	return append([]EnumValue(nil), r.enums[enumKey]...)
}

// EnumOption 按枚举数值查询选项。
func (r *Registry) EnumOption(enumKey string, value int64) (EnumValue, bool) {
	for _, option := range r.enums[enumKey] {
		if int64(option.Value) == value {
			return option, true
		}
	}
	return EnumValue{}, false
}

// EnumOptionByCode 按枚举编码查询选项。
func (r *Registry) EnumOptionByCode(enumKey, code string) (EnumValue, bool) {
	for _, option := range r.enums[enumKey] {
		if option.Code == code {
			return option, true
		}
	}
	return EnumValue{}, false
}

// ModelIDs 返回全部模型编号（升序）。
func (r *Registry) ModelIDs() []string {
	ids := make([]string, 0, len(r.models))
	for id := range r.models {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// ModelSummaries 按 id 排序返回全部模型摘要（含模板默认参数下展开的遥测项）。
func (r *Registry) ModelSummaries() []ModelSummary {
	ids := r.ModelIDs()
	out := make([]ModelSummary, 0, len(ids))
	for _, id := range ids {
		model := r.models[id]
		params := r.productParams[id]
		defaults := defaultParams(params)
		summary := ModelSummary{
			ID:            model.ModelID,
			Name:          model.Name,
			Revision:      model.Revision,
			Modules:       append([]string{}, model.ModuleRefs...),
			ProductParams: append([]ProductParamDef{}, params...),
			Telemetry:     make([]TelemetrySpec, 0),
		}
		for _, fullName := range r.functionsByModel[id] {
			entry := r.functions[fullName]
			if entry.category != "telemetry" {
				continue
			}
			module, ok := r.modules[entry.def.ModuleID()]
			if !ok {
				continue
			}
			for _, instance := range Expand(module.ModuleID, module.Instances, defaults) {
				summary.Telemetry = append(summary.Telemetry, TelemetrySpec{
					ModuleInstance: instance,
					Identifier:     entry.def.Identifier,
					Name:           entry.def.Name,
					DataType:       entry.def.DataType,
					Unit:           entry.def.Unit,
					HistoryMode:    entry.def.History.EffectiveMode(),
				})
			}
		}
		out = append(out, summary)
	}
	return out
}

// LookupTelemetry 在模型下按 模块实例 + 标识符 找遥测定义；PRODUCT_COUNT 实例按产品参数校验。
func (r *Registry) LookupTelemetry(modelID, moduleInstance, identifier string, params map[string]any) (*Function, bool) {
	return r.lookupFunction(modelID, "telemetry", moduleInstance, identifier, params)
}

// LookupProperty / LookupService / LookupEvent 按模型、类别、模块实例与标识符查询功能定义。
func (r *Registry) LookupProperty(modelID, moduleInstance, identifier string, params map[string]any) (*Function, bool) {
	return r.lookupFunction(modelID, "properties", moduleInstance, identifier, params)
}

func (r *Registry) LookupService(modelID, moduleInstance, identifier string, params map[string]any) (*Function, bool) {
	return r.lookupFunction(modelID, "services", moduleInstance, identifier, params)
}

func (r *Registry) LookupEvent(modelID, moduleInstance, identifier string, params map[string]any) (*Function, bool) {
	return r.lookupFunction(modelID, "events", moduleInstance, identifier, params)
}

func (r *Registry) lookupFunction(modelID, category, moduleInstance, identifier string, params map[string]any) (*Function, bool) {
	if _, ok := r.models[modelID]; !ok {
		return nil, false
	}
	for _, fullName := range r.functionsByModel[modelID] {
		entry := r.functions[fullName]
		if entry.category != category || entry.def.Identifier != identifier {
			continue
		}
		module, ok := r.modules[entry.def.ModuleID()]
		if !ok {
			continue
		}
		if Contains(module.ModuleID, module.Instances, params, moduleInstance) {
			return entry.def, true
		}
	}
	return nil, false
}

// ModelDetail 返回模型完整定义，并按产品参数展开各模块的实例列表。
func (r *Registry) ModelDetail(modelID string, params map[string]any) (ModelDetail, bool) {
	model, ok := r.models[modelID]
	if !ok {
		return ModelDetail{}, false
	}
	detail := ModelDetail{
		ID:            model.ModelID,
		Name:          model.Name,
		Description:   model.Description,
		Revision:      model.Revision,
		FunctionRefs:  append([]string(nil), model.FunctionRefs...),
		ProductParams: append([]ProductParamDef{}, r.productParams[modelID]...),
		Modules:       make([]ModuleDetail, 0, len(model.ModuleRefs)),
	}
	if actions := r.actionCards[modelID]; len(actions) > 0 {
		detail.ActionCard = &ActionCard{Actions: append([]ActionDef(nil), actions...)}
	}
	for _, ref := range model.ModuleRefs {
		mod, ok := r.modules[ref]
		if !ok {
			continue
		}
		detail.Modules = append(detail.Modules, ModuleDetail{
			ModuleID:          mod.ModuleID,
			Name:              mod.Name,
			Description:       mod.Description,
			Instances:         mod.Instances,
			ExpandedInstances: Expand(mod.ModuleID, mod.Instances, params),
			Properties:        append([]Function(nil), mod.Properties...),
			Telemetry:         append([]Function(nil), mod.Telemetry...),
			Services:          append([]Function(nil), mod.Services...),
			Events:            append([]Function(nil), mod.Events...),
			Fields:            mod.Fields,
			Enums:             mod.Enums,
			Origin:            mod.Origin,
		})
	}
	return detail, true
}

// defaultParams 取模型产品参数定义的 default 值，模板摘要按它展开实例。
func defaultParams(defs []ProductParamDef) map[string]any {
	params := make(map[string]any, len(defs))
	for _, def := range defs {
		if len(def.Default) == 0 {
			continue
		}
		value, err := decodeJSONValue(def.Default)
		if err != nil || value == nil {
			continue
		}
		params[def.Key] = value
	}
	return params
}
