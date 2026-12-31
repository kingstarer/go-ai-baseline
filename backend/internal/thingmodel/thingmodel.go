// Package thingmodel 实现物模型定义的加载、校验与查询（schemaVersion 1）。
//
// 物模型采用模块定义（moduleId）与模型定义（modelId）两层：模型通过
// moduleRefs / functionRefs 引用已登记的模块与功能，模块显式声明实例规则
// （SINGLE / PRODUCT_COUNT），功能分 properties / telemetry / services /
// events 四类，参数用 fields + enums 描述，模型可声明 productParams 与
// actionCard。定义文件随二进制内嵌，启动时校验，任一非法即阻止启动。
package thingmodel

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
)

//go:embed specs/*.json
var specFS embed.FS

// I18n 是必填三语（zh-CN / en / th）的名称/描述文本。
type I18n map[string]string

// Text 按语言取文案；语言不在三语之列或缺失时回退到 zh-CN（与平台默认语言口径一致）。
func (v I18n) Text(lang string) string {
	if text := strings.TrimSpace(v[lang]); text != "" {
		return text
	}
	return v["zh-CN"]
}

// TelemetryFormat 只保留解读同一测点历史所需的类型和单位。
type TelemetryFormat struct {
	DataType string `json:"dataType"`
	Unit     string `json:"unit,omitempty"`
}

// Snapshot 是产品自有物模型的存储形态：基线模板 ID + 模型定义 + 它引用的模块定义。
type Snapshot struct {
	// 仅用于恢复后重建已观测的遥测项，不参与当前模型展开。
	RetainedTelemetry map[string]TelemetryFormat `json:"retainedTelemetry,omitempty"`
	TemplateID        string                     `json:"templateId"`
	Model             Definition                 `json:"model"`
	Modules           []Definition               `json:"modules"`
}

// LoadEmbedded 加载内置 specs 下的物模型定义。
func LoadEmbedded() (*Registry, error) {
	return LoadFS(specFS)
}

// LoadFS 从 fsys 的 specs/ 目录加载全部 *.json；任一文件非法即返回错误。
func LoadFS(fsys fs.FS) (*Registry, error) {
	entries, err := fs.ReadDir(fsys, "specs")
	if err != nil {
		return nil, fmt.Errorf("read specs dir: %w", err)
	}
	files := make([]parsedFile, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if seen[entry.Name()] {
			return nil, fmt.Errorf("duplicate definition file %q", entry.Name())
		}
		seen[entry.Name()] = true
		body, err := fs.ReadFile(fsys, "specs/"+entry.Name())
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		def, err := parseDefinition(body)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry.Name(), err)
		}
		files = append(files, parsedFile{name: entry.Name(), def: def})
	}
	if len(files) == 0 {
		return nil, errors.New("thing model definition directory is empty")
	}
	return build(files, true)
}

// ExportModel 以 templateID 为模板复制出独立模型定义，modelID 为新模型分配的标识。
// 快照包含模型引用的全部模块定义（moduleRefs 及 functionRefs 所属模块），可独立加载校验。
func (r *Registry) ExportModel(templateID, modelID string) ([]byte, error) {
	model, ok := r.models[templateID]
	if !ok {
		return nil, fmt.Errorf("model %q not found", templateID)
	}
	if modelID == "" {
		return nil, errors.New("modelID is required")
	}
	modelCopy := *model
	modelCopy.ModelID = modelID
	modelCopy.Origin = ""

	moduleIDs := make([]string, 0, len(model.ModuleRefs))
	added := make(map[string]bool)
	for _, ref := range model.ModuleRefs {
		if !added[ref] {
			added[ref] = true
			moduleIDs = append(moduleIDs, ref)
		}
	}
	extra := make(map[string]bool)
	for _, fullName := range model.FunctionRefs {
		entry, ok := r.functions[fullName]
		if !ok {
			return nil, fmt.Errorf("function %q not found", fullName)
		}
		module := entry.def.ModuleID()
		if !added[module] {
			extra[module] = true
		}
	}
	for _, module := range sortedStringKeys(extra) {
		added[module] = true
		moduleIDs = append(moduleIDs, module)
	}
	modules := make([]Definition, 0, len(moduleIDs))
	for _, ref := range moduleIDs {
		mod, ok := r.modules[ref]
		if !ok {
			return nil, fmt.Errorf("module %q not found", ref)
		}
		modules = append(modules, standardModuleCopy(*mod))
	}
	return json.Marshal(Snapshot{TemplateID: templateID, Model: modelCopy, Modules: modules})
}

// standardModuleCopy 复制模块并把模块与四类功能标记为标准来源。
func standardModuleCopy(mod Definition) Definition {
	out := mod
	out.Origin = OriginStandard
	out.Properties = markFunctionsStandard(mod.Properties)
	out.Telemetry = markFunctionsStandard(mod.Telemetry)
	out.Services = markFunctionsStandard(mod.Services)
	out.Events = markFunctionsStandard(mod.Events)
	return out
}

func markFunctionsStandard(fns []Function) []Function {
	if len(fns) == 0 {
		return fns
	}
	out := make([]Function, len(fns))
	for i, fn := range fns {
		fn.Origin = OriginStandard
		out[i] = fn
	}
	return out
}

// ParseSnapshot 严格解析产品快照，要求声明基线模板及模块和功能来源。
func ParseSnapshot(data []byte) (Snapshot, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var snap Snapshot
	if err := dec.Decode(&snap); err != nil {
		return Snapshot{}, fmt.Errorf("parse model snapshot: %w", err)
	}
	if snap.Model.ModelID == "" || snap.Model.ModuleID != "" {
		return Snapshot{}, errors.New("snapshot model must define modelId only")
	}
	if strings.TrimSpace(snap.TemplateID) == "" {
		return Snapshot{}, errors.New("snapshot templateId is required")
	}
	if snap.Model.Origin != "" {
		return Snapshot{}, errors.New("snapshot model cannot define origin")
	}
	for i := range snap.Modules {
		mod := &snap.Modules[i]
		if mod.ModuleID == "" || mod.ModelID != "" {
			return Snapshot{}, fmt.Errorf("snapshot module[%d] must define moduleId only", i)
		}
		if mod.Origin != OriginStandard && mod.Origin != OriginCustom {
			return Snapshot{}, fmt.Errorf("snapshot module=%s: invalid origin %q", mod.ModuleID, mod.Origin)
		}
		for _, category := range categories {
			list := categoryList(mod, category)
			for j := range list {
				if list[j].Origin != OriginStandard && list[j].Origin != OriginCustom {
					return Snapshot{}, fmt.Errorf("snapshot module=%s %s=%s: invalid origin %q",
						mod.ModuleID, category, list[j].Identifier, list[j].Origin)
				}
			}
		}
	}
	return snap, nil
}

// LoadSnapshot 解析并校验产品自有物模型快照，返回只含该模型的 Registry。
func LoadSnapshot(data []byte) (*Registry, error) {
	snap, err := ParseSnapshot(data)
	if err != nil {
		return nil, err
	}
	files := make([]parsedFile, 0, 1+len(snap.Modules))
	files = append(files, parsedFile{name: "model.json", def: &snap.Model})
	for i := range snap.Modules {
		mod := snap.Modules[i]
		files = append(files, parsedFile{name: mod.ModuleID + ".json", def: &mod})
	}
	return build(files, false)
}
