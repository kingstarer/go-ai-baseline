package thingmodel

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// SchemaVersion 是定义文件版本号：JSON 里只接受数字 1 或字符串 "1"。
type SchemaVersion int

func (v *SchemaVersion) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "1" || s == `"1"` {
		*v = 1
		return nil
	}
	return fmt.Errorf(`schemaVersion only accepts number 1 or string "1", got %s`, s)
}

func (v SchemaVersion) MarshalJSON() ([]byte, error) {
	return []byte(strconv.Itoa(int(v))), nil
}

// 实例规则种类。
const (
	InstanceSingle       = "SINGLE"
	InstanceProductCount = "PRODUCT_COUNT"
)

// Instances 是模块的实例规则：SINGLE 单实例；PRODUCT_COUNT 按产品参数计数。
type Instances struct {
	Kind        string  `json:"kind"`
	Min         *int    `json:"min,omitempty"`
	Max         *int    `json:"max,omitempty"`
	CountSource *string `json:"countSource,omitempty"`
}

// 遥测历史策略取值。
const (
	HistoryModeNone     = 0 // 不存历史
	HistoryModeOnChange = 1 // 值变化时记录
	HistoryModeInterval = 2 // 按 intervalSeconds 周期记录
)

// History 是遥测的历史策略；mode 必须显式给出（0/1/2），mode=2 必须带周期 60–86400 秒。
type History struct {
	Mode            *int `json:"mode"`
	IntervalSeconds *int `json:"intervalSeconds,omitempty"`
}

// EffectiveMode 返回生效的历史模式；history 缺省或 mode 缺省按 0（不记录）处理。
func (h *History) EffectiveMode() int {
	if h == nil || h.Mode == nil {
		return HistoryModeNone
	}
	return *h.Mode
}

// ParamRef 是服务入参/出参、事件参数对 fields 的引用。
type ParamRef struct {
	Ref      string `json:"ref"`
	Required bool   `json:"required"`
}

// ItemSpec 描述数组元素的数据类型与结构体引用。
type ItemSpec struct {
	DataType  string  `json:"dataType,omitempty"`
	StructRef *string `json:"structRef,omitempty"`
}

// Specs 是取值范围/规格；按数据类型取用：数值用 min/max/step，文本用 minLength/maxLength，
// 数组用 minSize/item，枚举用 ref，结构体用 structRef。
type Specs struct {
	Min       *float64  `json:"min,omitempty"`
	Max       *float64  `json:"max,omitempty"`
	Step      *float64  `json:"step,omitempty"`
	MinLength *int      `json:"minLength,omitempty"`
	MaxLength *int      `json:"maxLength,omitempty"`
	MinSize   *int      `json:"minSize,omitempty"`
	Ref       *string   `json:"ref,omitempty"`
	Item      *ItemSpec `json:"item,omitempty"`
	StructRef *string   `json:"structRef,omitempty"`
}

// 属性取值来源。
const (
	ValueSourceDeviceRegistry = "device_registry"
	ValueSourceDeviceReport   = "device_report"
	ValueSourceProductParams  = "product_params"
)

// 属性访问方式和写入方式。
const (
	AccessModeReadOnly  = "readOnly"
	AccessModeReadWrite = "readWrite"
	WriteModeDesired    = "desired"
)

// 状态来源。
const (
	SourceModeDeviceOnly = "device_only"
	SourceModeDerivable  = "derivable"
)

// 节点来源：标准模板/标准模块为 standard；产品新增的模块或功能为 custom。
const (
	OriginStandard = "standard"
	OriginCustom   = "custom"
)

// Function 描述 properties / telemetry / services / events 中的一项功能。
// 四类共用同一结构，各类别只允许出现自己的字段（加载器校验串用）。
type Function struct {
	Module      *string    `json:"module,omitempty"`
	SourceMode  string     `json:"sourceMode,omitempty"`
	Identifier  string     `json:"identifier"`
	Name        I18n       `json:"name"`
	Description I18n       `json:"description,omitempty"`
	Mandatory   *bool      `json:"mandatory,omitempty"`
	DataType    string     `json:"dataType,omitempty"`
	Unit        string     `json:"unit,omitempty"`
	Specs       *Specs     `json:"specs,omitempty"`
	History     *History   `json:"history,omitempty"`
	ValueSource string     `json:"valueSource,omitempty"`
	AccessMode  string     `json:"accessMode,omitempty"`
	WriteMode   string     `json:"writeMode,omitempty"`
	ParamKey    string     `json:"paramKey,omitempty"`
	CallType    string     `json:"callType,omitempty"`
	Type        string     `json:"type,omitempty"`
	Params      []ParamRef `json:"params,omitempty"`
	Input       []ParamRef `json:"input,omitempty"`
	Output      []ParamRef `json:"output,omitempty"`
	Origin      string     `json:"origin,omitempty"`
}

// ModuleID 返回所属模块名；加载校验后 Module 均已归一化为显式值。
func (f Function) ModuleID() string {
	if f.Module == nil {
		return ""
	}
	return *f.Module
}

// FullName 返回功能全名「模块.标识符」，如 output.brightness。
func (f Function) FullName() string {
	return f.ModuleID() + "." + f.Identifier
}

// Field 是服务参数、事件参数共用的字段定义。
type Field struct {
	Name        I18n   `json:"name"`
	DataType    string `json:"dataType"`
	Unit        string `json:"unit,omitempty"`
	Specs       *Specs `json:"specs,omitempty"`
	Description string `json:"description,omitempty"`
}

// EnumValue 是枚举的一个取值：数值（落库形态）、编码（接口与适配器用）、三语标签。
type EnumValue struct {
	Value int    `json:"value"`
	Code  string `json:"code"`
	Name  I18n   `json:"name"`
}

// ProductParamDef 是模型的产品参数定义（如 outputCount），值落在 iot_product.params。
type ProductParamDef struct {
	Key         string          `json:"key"`
	Name        I18n            `json:"name"`
	DataType    string          `json:"dataType"`
	Unit        string          `json:"unit,omitempty"`
	Required    bool            `json:"required"`
	Default     json.RawMessage `json:"default,omitempty"`
	Specs       *Specs          `json:"specs,omitempty"`
	Description string          `json:"description,omitempty"`
}

// ActionCard 是模型声明的动作卡片：只引用本模型已装配的服务。
type ActionCard struct {
	Actions []ActionDef `json:"actions"`
}

// ActionDef 是动作卡片中的一项操作。
type ActionDef struct {
	Key            string         `json:"key"`
	Name           I18n           `json:"name"`
	Service        string         `json:"service"`
	Priority       *int           `json:"priority"`
	WaitForSuccess *bool          `json:"waitForSuccess"`
	ExclusiveGroup *string        `json:"exclusiveGroup,omitempty"`
	Preset         map[string]any `json:"preset,omitempty"`
}

// Definition 是模块定义或模型定义（二者互斥）。
type Definition struct {
	SchemaVersion SchemaVersion          `json:"schemaVersion"`
	ModuleID      string                 `json:"moduleId,omitempty"`
	ModelID       string                 `json:"modelId,omitempty"`
	Revision      string                 `json:"revision"`
	Languages     []string               `json:"languages"`
	Name          I18n                   `json:"name"`
	Description   string                 `json:"description,omitempty"`
	Instances     *Instances             `json:"instances,omitempty"`
	ModuleRefs    []string               `json:"moduleRefs,omitempty"`
	FunctionRefs  []string               `json:"functionRefs,omitempty"`
	ProductParams []ProductParamDef      `json:"productParams,omitempty"`
	ActionCard    *ActionCard            `json:"actionCard,omitempty"`
	Properties    []Function             `json:"properties,omitempty"`
	Telemetry     []Function             `json:"telemetry,omitempty"`
	Services      []Function             `json:"services,omitempty"`
	Events        []Function             `json:"events,omitempty"`
	Fields        map[string]Field       `json:"fields,omitempty"`
	Enums         map[string][]EnumValue `json:"enums,omitempty"`
	Origin        string                 `json:"origin,omitempty"`
}
