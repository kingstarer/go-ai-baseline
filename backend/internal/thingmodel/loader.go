package thingmodel

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

var (
	moduleIDRe    = regexp.MustCompile(`^[a-z][a-z0-9_]{0,15}$`)
	identifierRe  = regexp.MustCompile(`^[a-z][a-zA-Z0-9_]{0,49}$`)
	paramKeyRe    = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	requiredLangs = []string{"zh-CN", "en", "th"}

	validDataTypes = map[string]bool{
		"int32": true, "int64": true, "float": true, "double": true, "enum": true,
		"bool": true, "text": true, "date": true, "struct": true, "array": true,
	}
	validUnits = map[string]bool{
		"byte": true, "ms": true, "s": true, "%": true, "px": true, "dBm": true, "°C": true,
	}
	validSourceModes = map[string]bool{
		SourceModeDeviceOnly: true, SourceModeDerivable: true,
	}
	validValueSources = map[string]bool{
		ValueSourceDeviceRegistry: true, ValueSourceDeviceReport: true, ValueSourceProductParams: true,
	}
	validEventTypes = map[string]bool{"info": true, "alert": true, "error": true}

	categories = []string{"properties", "telemetry", "services", "events"}
)

type parsedFile struct {
	name string
	def  *Definition
}

// functionEntry 是登记后的功能：类别由所在 JSON 列表决定，不落在 JSON 字段上。
type functionEntry struct {
	category string
	def      *Function
}

func parseDefinition(data []byte) (*Definition, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var def Definition
	if err := dec.Decode(&def); err != nil {
		return nil, fmt.Errorf("parse json: %w", err)
	}
	return &def, nil
}

func categoryList(def *Definition, category string) []Function {
	switch category {
	case "properties":
		return def.Properties
	case "telemetry":
		return def.Telemetry
	case "services":
		return def.Services
	case "events":
		return def.Events
	default:
		return nil
	}
}

func validateI18n(what string, v I18n) error {
	for lang := range v {
		if lang != "zh-CN" && lang != "en" && lang != "th" {
			return fmt.Errorf("%s: unknown language %q", what, lang)
		}
	}
	for _, lang := range requiredLangs {
		if strings.TrimSpace(v[lang]) == "" {
			return fmt.Errorf("%s: missing %s", what, lang)
		}
	}
	return nil
}

func sortedStringKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// build 执行完整加载校验：文件级结构 → 字段/枚举字典 → 产品参数 → 模块功能 → 模型引用与动作卡片。
// checkModelPattern 为 false 时跳过 modelId 命名正则（产品自有物模型快照的 modelId 等于产品编码）。
func build(files []parsedFile, checkModelPattern bool) (*Registry, error) {
	sort.SliceStable(files, func(i, j int) bool { return files[i].name < files[j].name })
	if err := validateFileStructure(files, checkModelPattern); err != nil {
		return nil, err
	}

	modules := make(map[string]*Definition)
	models := make(map[string]*Definition)
	for _, pf := range files {
		if pf.def.ModuleID != "" {
			modules[pf.def.ModuleID] = pf.def
		} else {
			models[pf.def.ModelID] = pf.def
		}
	}

	fields, enums, err := validateDictionaries(files)
	if err != nil {
		return nil, err
	}
	productParams, err := validateProductParamDefs(files, enums)
	if err != nil {
		return nil, err
	}
	functions, functionsByModule, err := validateModuleFunctions(files, fields)
	if err != nil {
		return nil, err
	}
	functionsByModel, actionCards, err := validateModels(files, modules, functions, functionsByModule, productParams)
	if err != nil {
		return nil, err
	}

	return &Registry{
		modules:           modules,
		models:            models,
		fields:            fields,
		enums:             enums,
		functions:         functions,
		functionsByModule: functionsByModule,
		functionsByModel:  functionsByModel,
		productParams:     productParams,
		actionCards:       actionCards,
	}, nil
}

func validateFileStructure(files []parsedFile, checkModelPattern bool) error {
	modelIDs := make(map[string]bool)
	moduleIDs := make(map[string]bool)
	for _, pf := range files {
		def := pf.def
		if checkModelPattern {
			if def.Origin != "" {
				return fmt.Errorf("%s: standard definition cannot carry origin", pf.name)
			}
			for _, category := range categories {
				for _, fn := range categoryList(def, category) {
					if fn.Origin != "" {
						return fmt.Errorf("%s: standard function %s.%s cannot carry origin", pf.name, def.ModuleID, fn.Identifier)
					}
				}
			}
		}
		if def.SchemaVersion != 1 {
			return fmt.Errorf("%s: unsupported schemaVersion %d", pf.name, def.SchemaVersion)
		}
		if !slices.Equal(def.Languages, requiredLangs) {
			return fmt.Errorf("%s: languages must be exactly [zh-CN en th], got %v", pf.name, def.Languages)
		}
		if err := validateI18n("name", def.Name); err != nil {
			return fmt.Errorf("%s: %w", pf.name, err)
		}
		if strings.TrimSpace(def.Revision) == "" {
			return fmt.Errorf("%s: revision is required", pf.name)
		}

		hasModule := def.ModuleID != ""
		hasModel := def.ModelID != ""
		if hasModule == hasModel {
			return fmt.Errorf("%s: moduleId and modelId must be exactly one of them", pf.name)
		}
		if hasModel {
			if checkModelPattern && !moduleIDRe.MatchString(def.ModelID) {
				return fmt.Errorf("%s: invalid modelId %q", pf.name, def.ModelID)
			}
			if modelIDs[def.ModelID] {
				return fmt.Errorf("%s: duplicate modelId %q", pf.name, def.ModelID)
			}
			modelIDs[def.ModelID] = true
			if def.Instances != nil || def.Properties != nil || def.Telemetry != nil ||
				def.Services != nil || def.Events != nil || def.Fields != nil {
				return fmt.Errorf("%s: model can only reference standard functions, cannot define instances/properties/telemetry/services/events/fields", pf.name)
			}
			if len(def.ModuleRefs) == 0 && len(def.FunctionRefs) == 0 {
				return fmt.Errorf("%s: model must declare moduleRefs or functionRefs", pf.name)
			}
			continue
		}

		module := def.ModuleID
		if !moduleIDRe.MatchString(module) {
			return fmt.Errorf("%s: invalid moduleId %q", pf.name, module)
		}
		if moduleIDs[module] {
			return fmt.Errorf("%s: duplicate moduleId %q", pf.name, module)
		}
		moduleIDs[module] = true
		if def.ModuleRefs != nil || def.FunctionRefs != nil || def.ProductParams != nil || def.ActionCard != nil {
			return fmt.Errorf("%s: module=%s: standard module cannot nest refs, define productParams or actionCard", pf.name, module)
		}
		if def.Instances == nil {
			return fmt.Errorf("%s: module=%s: instances rule is required", pf.name, module)
		}
		switch def.Instances.Kind {
		case InstanceSingle:
			if def.Instances.CountSource != nil || def.Instances.Min != nil || def.Instances.Max != nil {
				return fmt.Errorf("%s: module=%s: SINGLE instance cannot configure count rule", pf.name, module)
			}
		case InstanceProductCount:
			rule := def.Instances
			valid := supportsCount(rule.CountSource) && rule.Min != nil && *rule.Min >= 1 &&
				(rule.Max == nil || *rule.Max >= *rule.Min)
			if !valid {
				return fmt.Errorf("%s: module=%s: invalid PRODUCT_COUNT instance rule", pf.name, module)
			}
		default:
			return fmt.Errorf("%s: module=%s: instances.kind must be SINGLE or PRODUCT_COUNT, got %q", pf.name, module, def.Instances.Kind)
		}
	}
	return nil
}

func validateDictionaries(files []parsedFile) (map[string]*Field, map[string][]EnumValue, error) {
	fields := make(map[string]*Field)
	enums := make(map[string][]EnumValue)
	for _, pf := range files {
		def := pf.def
		for _, key := range sortedStringKeys(def.Fields) {
			field := def.Fields[key]
			if _, dup := fields[key]; dup {
				return nil, nil, fmt.Errorf("%s: field %q already defined in another file", pf.name, key)
			}
			if err := validateI18n("fields."+key+".name", field.Name); err != nil {
				return nil, nil, fmt.Errorf("%s: %w", pf.name, err)
			}
			if !validDataTypes[field.DataType] {
				return nil, nil, fmt.Errorf("%s: fields.%s: invalid dataType %q", pf.name, key, field.DataType)
			}
			if field.Unit != "" && !validUnits[field.Unit] {
				return nil, nil, fmt.Errorf("%s: fields.%s: invalid unit %q", pf.name, key, field.Unit)
			}
			if field.Specs != nil && field.Specs.Ref != nil {
				if _, ok := def.Enums[*field.Specs.Ref]; !ok {
					return nil, nil, fmt.Errorf("%s: fields.%s: specs.ref enum %q not found", pf.name, key, *field.Specs.Ref)
				}
			}
			copied := field
			fields[key] = &copied
		}
		for _, key := range sortedStringKeys(def.Enums) {
			options := def.Enums[key]
			if _, dup := enums[key]; dup {
				return nil, nil, fmt.Errorf("%s: enum %q already defined in another file", pf.name, key)
			}
			values := make(map[int]bool)
			codes := make(map[string]bool)
			for _, option := range options {
				if strings.TrimSpace(option.Code) == "" {
					return nil, nil, fmt.Errorf("%s: enums.%s: code is empty", pf.name, key)
				}
				if err := validateI18n("enums."+key+"."+option.Code+".name", option.Name); err != nil {
					return nil, nil, fmt.Errorf("%s: %w", pf.name, err)
				}
				if values[option.Value] {
					return nil, nil, fmt.Errorf("%s: enums.%s: duplicate value %d", pf.name, key, option.Value)
				}
				if codes[option.Code] {
					return nil, nil, fmt.Errorf("%s: enums.%s: duplicate code %q", pf.name, key, option.Code)
				}
				values[option.Value] = true
				codes[option.Code] = true
			}
			enums[key] = slices.Clone(options)
		}
	}
	return fields, enums, nil
}

func validateProductParamDefs(files []parsedFile, enums map[string][]EnumValue) (map[string][]ProductParamDef, error) {
	out := make(map[string][]ProductParamDef)
	for _, pf := range files {
		if pf.def.ModelID == "" {
			continue
		}
		params := make([]ProductParamDef, 0, len(pf.def.ProductParams))
		seen := make(map[string]bool)
		for _, param := range pf.def.ProductParams {
			if !paramKeyRe.MatchString(param.Key) {
				return nil, fmt.Errorf("%s: productParams: invalid key %q", pf.name, param.Key)
			}
			if seen[param.Key] {
				return nil, fmt.Errorf("%s: productParams: duplicate key %q", pf.name, param.Key)
			}
			seen[param.Key] = true
			if err := validateI18n("productParams."+param.Key+".name", param.Name); err != nil {
				return nil, fmt.Errorf("%s: %w", pf.name, err)
			}
			if !validDataTypes[param.DataType] {
				return nil, fmt.Errorf("%s: productParams.%s: invalid dataType %q", pf.name, param.Key, param.DataType)
			}
			if param.Unit != "" && !validUnits[param.Unit] {
				return nil, fmt.Errorf("%s: productParams.%s: invalid unit %q", pf.name, param.Key, param.Unit)
			}
			if param.Specs != nil && param.Specs.Ref != nil {
				if _, ok := enums[*param.Specs.Ref]; !ok {
					return nil, fmt.Errorf("%s: productParams.%s: specs.ref enum %q not found", pf.name, param.Key, *param.Specs.Ref)
				}
			}
			params = append(params, param)
		}
		out[pf.def.ModelID] = params
	}
	return out, nil
}

func validateModuleFunctions(files []parsedFile, fields map[string]*Field) (map[string]*functionEntry, map[string][]string, error) {
	functions := make(map[string]*functionEntry)
	functionsByModule := make(map[string][]string)
	for _, pf := range files {
		if pf.def.ModuleID == "" {
			continue
		}
		contributed := make([]string, 0)
		for _, category := range categories {
			list := categoryList(pf.def, category)
			for i, fn := range list {
				normalized, err := validateFunction(pf.name, pf.def, category, &fn, fields)
				if err != nil {
					return nil, nil, err
				}
				list[i].AccessMode = normalized.AccessMode
				fullName := normalized.FullName()
				if _, dup := functions[fullName]; dup {
					return nil, nil, fmt.Errorf("%s: module=%s identifier=%s: duplicate function full name %q (identifier must be unique within a module)",
						pf.name, normalized.ModuleID(), normalized.Identifier, fullName)
				}
				functions[fullName] = &functionEntry{category: category, def: normalized}
				contributed = append(contributed, fullName)
			}
		}
		functionsByModule[pf.def.ModuleID] = contributed
	}
	return functions, functionsByModule, nil
}

func validateFunction(fileName string, file *Definition, category string, fn *Function, fields map[string]*Field) (*Function, error) {
	module := file.ModuleID
	if fn.Module != nil {
		if *fn.Module != module {
			return nil, fmt.Errorf("%s: module=%s identifier=%s: cannot define function for another module %q",
				fileName, *fn.Module, fn.Identifier, *fn.Module)
		}
		module = *fn.Module
	}
	fail := func(format string, args ...any) (*Function, error) {
		return nil, fmt.Errorf("%s: module=%s identifier=%s: %s",
			fileName, module, fn.Identifier, fmt.Sprintf(format, args...))
	}

	if !identifierRe.MatchString(fn.Identifier) {
		return fail("invalid identifier %q", fn.Identifier)
	}
	if err := validateI18n("name", fn.Name); err != nil {
		return fail("%v", err)
	}
	if fn.Description != nil {
		if err := validateI18n("description", fn.Description); err != nil {
			return fail("description must be complete in three languages: %v", err)
		}
	}
	if fn.Unit != "" && !validUnits[fn.Unit] {
		return fail("invalid unit %q", fn.Unit)
	}
	if fn.Mandatory != nil && category == "services" {
		return fail("service cannot declare mandatory")
	}

	if category == "properties" || category == "telemetry" {
		if !validDataTypes[fn.DataType] {
			return fail("dataType %q is missing or invalid", fn.DataType)
		}
		if fn.Type != "" || fn.Params != nil || fn.CallType != "" || fn.Input != nil || fn.Output != nil {
			return fail("%s cannot carry service or event fields", category)
		}
		if fn.SourceMode == "" || !validSourceModes[fn.SourceMode] {
			return fail("%s sourceMode is missing or invalid: %q", category, fn.SourceMode)
		}
	} else {
		if fn.DataType != "" || fn.Unit != "" || fn.Specs != nil {
			return fail("%s cannot carry dataType, unit or specs", category)
		}
		if fn.SourceMode != "" {
			return fail("only properties/telemetry can carry sourceMode")
		}
	}

	accessMode := fn.AccessMode
	if category == "properties" {
		if accessMode == "" {
			accessMode = AccessModeReadOnly
		}
		switch accessMode {
		case AccessModeReadOnly:
			if fn.WriteMode != "" {
				return fail("readOnly property cannot carry writeMode")
			}
		case AccessModeReadWrite:
			if fn.ValueSource != ValueSourceDeviceReport || fn.WriteMode != WriteModeDesired {
				return fail("readWrite property requires device_report and writeMode=desired")
			}
		default:
			return fail("invalid accessMode %q", accessMode)
		}
		if fn.ValueSource == "" {
			return fail("property missing valueSource")
		}
		if !validValueSources[fn.ValueSource] {
			return fail("property has invalid valueSource %q", fn.ValueSource)
		}
		if fn.History != nil {
			return fail("property cannot carry history")
		}
		if fn.ValueSource == ValueSourceProductParams {
			if fn.ParamKey == "" {
				return fail("property with valueSource=product_params must carry paramKey")
			}
		} else if fn.ParamKey != "" {
			return fail("property without valueSource=product_params cannot carry paramKey")
		}
	} else if fn.ValueSource != "" || fn.ParamKey != "" {
		return fail("only properties can carry valueSource/paramKey")
	} else if fn.AccessMode != "" || fn.WriteMode != "" {
		return fail("only properties can carry accessMode/writeMode")
	}

	if category == "telemetry" {
		if err := validateHistory(fn.History); err != nil {
			return fail("%v", err)
		}
		if fn.Specs != nil && fn.Specs.Ref != nil {
			if _, ok := file.Enums[*fn.Specs.Ref]; !ok {
				return fail("specs.ref enum %q not found", *fn.Specs.Ref)
			}
		}
	} else if fn.History != nil {
		return fail("only telemetry can carry history")
	}

	if category == "services" {
		switch fn.CallType {
		case "sync", "async":
		default:
			return fail("service callType must be sync or async")
		}
		if fn.Type != "" || fn.Params != nil {
			return fail("service cannot carry event fields")
		}
		if err := validateRefs("input", fn.Input, file, fields); err != nil {
			return fail("%v", err)
		}
		if err := validateRefs("output", fn.Output, file, fields); err != nil {
			return fail("%v", err)
		}
	}
	if category == "events" {
		if !validEventTypes[fn.Type] {
			return fail("invalid event type %q", fn.Type)
		}
		if fn.CallType != "" || fn.Input != nil || fn.Output != nil {
			return fail("event cannot carry service fields")
		}
		if err := validateRefs("params", fn.Params, file, fields); err != nil {
			return fail("%v", err)
		}
	}

	normalized := *fn
	normalized.Module = &module
	normalized.AccessMode = accessMode
	return &normalized, nil
}

func validateRefs(listName string, refs []ParamRef, file *Definition, fields map[string]*Field) error {
	for _, ref := range refs {
		if _, local := file.Fields[ref.Ref]; local {
			continue
		}
		if _, ok := fields[ref.Ref]; !ok {
			return fmt.Errorf("%s ref %q not found in fields", listName, ref.Ref)
		}
	}
	return nil
}

func validateHistory(history *History) error {
	if history == nil {
		return nil
	}
	if history.Mode == nil || (*history.Mode != HistoryModeNone && *history.Mode != HistoryModeOnChange && *history.Mode != HistoryModeInterval) {
		return fmt.Errorf("history.mode must be 0, 1 or 2")
	}
	if *history.Mode == HistoryModeInterval {
		if history.IntervalSeconds == nil || *history.IntervalSeconds < 60 || *history.IntervalSeconds > 86400 {
			return fmt.Errorf("history.mode=2 requires intervalSeconds in 60..86400")
		}
	} else if history.IntervalSeconds != nil {
		return fmt.Errorf("history.mode=0/1 cannot carry intervalSeconds")
	}
	return nil
}

func validateModels(files []parsedFile, modules map[string]*Definition, functions map[string]*functionEntry,
	functionsByModule map[string][]string, productParams map[string][]ProductParamDef) (map[string][]string, map[string][]ActionDef, error) {
	functionsByModel := make(map[string][]string)
	actionCards := make(map[string][]ActionDef)
	for _, pf := range files {
		if pf.def.ModelID == "" {
			continue
		}
		def := pf.def
		own := make(map[string]bool)
		ownOrder := make([]string, 0)
		usedModules := make(map[string]bool)
		for _, module := range def.ModuleRefs {
			if _, ok := modules[module]; !ok {
				return nil, nil, fmt.Errorf("%s: model=%s: moduleRef %q not found", pf.name, def.ModelID, module)
			}
			if usedModules[module] {
				return nil, nil, fmt.Errorf("%s: model=%s: duplicate moduleRef %q", pf.name, def.ModelID, module)
			}
			usedModules[module] = true
			for _, fullName := range functionsByModule[module] {
				own[fullName] = true
				ownOrder = append(ownOrder, fullName)
			}
		}
		for _, fullName := range def.FunctionRefs {
			entry, ok := functions[fullName]
			if !ok {
				return nil, nil, fmt.Errorf("%s: model=%s: functionRef %q not found", pf.name, def.ModelID, fullName)
			}
			if own[fullName] {
				return nil, nil, fmt.Errorf("%s: model=%s: duplicate functionRef %q", pf.name, def.ModelID, fullName)
			}
			own[fullName] = true
			ownOrder = append(ownOrder, fullName)
			usedModules[entry.def.ModuleID()] = true
		}

		params := productParams[def.ModelID]
		moduleNames := sortedStringKeys(usedModules)
		for _, moduleName := range moduleNames {
			rule := modules[moduleName].Instances
			if rule == nil || rule.Kind != InstanceProductCount {
				continue
			}
			found := false
			for _, param := range params {
				if rule.CountSource != nil && param.Key == *rule.CountSource && param.DataType == "int32" {
					found = true
					break
				}
			}
			if !found {
				source := ""
				if rule.CountSource != nil {
					source = *rule.CountSource
				}
				return nil, nil, fmt.Errorf("%s: model=%s module=%s: PRODUCT_COUNT countSource %q is not declared as int32 productParam",
					pf.name, def.ModelID, moduleName, source)
			}
		}
		for _, fullName := range ownOrder {
			entry := functions[fullName]
			if entry.def.ValueSource != ValueSourceProductParams {
				continue
			}
			found := false
			for _, param := range params {
				if param.Key == entry.def.ParamKey {
					found = true
					break
				}
			}
			if !found {
				return nil, nil, fmt.Errorf("%s: model=%s module=%s identifier=%s: valueSource=product_params paramKey %q not declared in productParams",
					pf.name, def.ModelID, entry.def.ModuleID(), entry.def.Identifier, entry.def.ParamKey)
			}
		}

		actions, err := validateActionCard(pf.name, def.ModelID, def.ActionCard, own, functions)
		if err != nil {
			return nil, nil, err
		}
		functionsByModel[def.ModelID] = ownOrder
		if len(actions) > 0 {
			actionCards[def.ModelID] = actions
		}
	}
	return functionsByModel, actionCards, nil
}

func validateActionCard(fileName, modelID string, card *ActionCard, own map[string]bool, functions map[string]*functionEntry) ([]ActionDef, error) {
	if card == nil {
		return nil, nil
	}
	if len(card.Actions) == 0 {
		return nil, fmt.Errorf("%s: model=%s: actionCard must declare at least one action", fileName, modelID)
	}
	keys := make(map[string]bool)
	priorities := make(map[int]bool)
	actions := make([]ActionDef, 0, len(card.Actions))
	fail := func(key, format string, args ...any) ([]ActionDef, error) {
		return nil, fmt.Errorf("%s: model=%s action=%s: %s", fileName, modelID, key, fmt.Sprintf(format, args...))
	}
	for i := range card.Actions {
		action := card.Actions[i]
		if !identifierRe.MatchString(action.Key) {
			return fail(action.Key, "action key naming is invalid")
		}
		if keys[action.Key] {
			return fail(action.Key, "duplicate action key")
		}
		keys[action.Key] = true
		if err := validateI18n("name", action.Name); err != nil {
			return fail(action.Key, "action name: %v", err)
		}
		if action.Service == "" || !own[action.Service] {
			return fail(action.Key, "action references service not in model: %q", action.Service)
		}
		entry, ok := functions[action.Service]
		if !ok || entry.category != "services" {
			return fail(action.Key, "action can only reference services: %q", action.Service)
		}
		if action.Priority == nil || *action.Priority <= 0 {
			return fail(action.Key, "action priority must be a positive integer")
		}
		if priorities[*action.Priority] {
			return fail(action.Key, "duplicate action priority %d", *action.Priority)
		}
		priorities[*action.Priority] = true
		if action.WaitForSuccess == nil {
			return fail(action.Key, "action missing waitForSuccess")
		}
		if action.ExclusiveGroup != nil && !identifierRe.MatchString(*action.ExclusiveGroup) {
			return fail(action.Key, "exclusiveGroup naming is invalid")
		}
		inputs := make(map[string]bool)
		for _, ref := range entry.def.Input {
			inputs[ref.Ref] = true
		}
		for _, key := range sortedStringKeys(action.Preset) {
			if !inputs[key] {
				return fail(action.Key, "preset parameter %q is not in service input", key)
			}
		}
		actions = append(actions, action)
	}
	sort.SliceStable(actions, func(i, j int) bool { return *actions[i].Priority < *actions[j].Priority })
	return actions, nil
}
