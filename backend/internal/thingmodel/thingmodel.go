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

// Snapshot 是产品自有物模型的存储形态：模型定义 + 它引用的模块定义。
type Snapshot struct {
	Model   Definition   `json:"model"`
	Modules []Definition `json:"modules"`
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
		modules = append(modules, *mod)
	}
	return json.Marshal(Snapshot{Model: modelCopy, Modules: modules})
}

// LoadSnapshot 解析并校验产品自有物模型快照，返回只含该模型的 Registry。
func LoadSnapshot(data []byte) (*Registry, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var snap Snapshot
	if err := dec.Decode(&snap); err != nil {
		return nil, fmt.Errorf("parse model snapshot: %w", err)
	}
	if snap.Model.ModelID == "" || snap.Model.ModuleID != "" {
		return nil, errors.New("snapshot model must define modelId only")
	}
	files := make([]parsedFile, 0, 1+len(snap.Modules))
	files = append(files, parsedFile{name: "model.json", def: &snap.Model})
	for i := range snap.Modules {
		mod := snap.Modules[i]
		if mod.ModuleID == "" || mod.ModelID != "" {
			return nil, fmt.Errorf("snapshot module[%d] must define moduleId only", i)
		}
		files = append(files, parsedFile{name: mod.ModuleID + ".json", def: &mod})
	}
	return build(files, false)
}
