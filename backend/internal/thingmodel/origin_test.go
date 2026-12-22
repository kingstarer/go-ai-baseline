package thingmodel

import (
	"encoding/json"
	"testing"
)

func TestSnapshotTemplateIDAndOrigins(t *testing.T) {
	reg, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	raw, err := reg.ExportModel("env_sensor", "sensor-demo")
	if err != nil {
		t.Fatalf("ExportModel: %v", err)
	}
	snap, err := ParseSnapshot(raw)
	if err != nil {
		t.Fatalf("ParseSnapshot: %v", err)
	}
	if snap.TemplateID != "env_sensor" {
		t.Fatalf("templateId = %q, want env_sensor", snap.TemplateID)
	}
	for _, mod := range snap.Modules {
		if mod.Origin != OriginStandard {
			t.Fatalf("module %s origin = %q, want standard", mod.ModuleID, mod.Origin)
		}
		for _, fn := range allFunctions(&mod) {
			if fn.Origin != OriginStandard {
				t.Fatalf("function %s.%s origin = %q, want standard", mod.ModuleID, fn.Identifier, fn.Origin)
			}
		}
	}

	// 旧快照缺少 templateId/origin 时按标准项处理。
	legacy := snap
	legacy.TemplateID = ""
	for i := range legacy.Modules {
		legacy.Modules[i].Origin = ""
		clearFunctionOrigins(&legacy.Modules[i])
	}
	legacyRaw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	legacyParsed, err := ParseSnapshot(legacyRaw)
	if err != nil {
		t.Fatalf("ParseSnapshot legacy: %v", err)
	}
	if legacyParsed.TemplateID != "" || legacyParsed.Modules[0].Origin != OriginStandard {
		t.Fatalf("legacy parsed = %+v", legacyParsed)
	}
	for _, fn := range allFunctions(&legacyParsed.Modules[0]) {
		if fn.Origin != OriginStandard {
			t.Fatalf("legacy function origin = %q, want standard", fn.Origin)
		}
	}

	// 自定义节点保持 custom，并在 ModelDetail 返回。
	custom := snap
	custom.Modules = append(custom.Modules, Definition{
		SchemaVersion: 1,
		ModuleID:      "custom_mod",
		Revision:      "custom",
		Languages:     []string{"zh-CN", "en", "th"},
		Name:          I18n{"zh-CN": "自定义", "en": "Custom", "th": "กำหนดเอง"},
		Instances:     &Instances{Kind: InstanceSingle},
		Origin:        OriginCustom,
		Properties: []Function{{
			Identifier: "level", Name: I18n{"zh-CN": "等级", "en": "Level", "th": "ระดับ"},
			DataType: "int32", SourceMode: SourceModeDeviceOnly, ValueSource: ValueSourceDeviceReport, Origin: OriginCustom,
		}},
	})
	custom.Model.ModuleRefs = append(custom.Model.ModuleRefs, "custom_mod")
	customRaw, err := json.Marshal(custom)
	if err != nil {
		t.Fatal(err)
	}
	customReg, err := LoadSnapshot(customRaw)
	if err != nil {
		t.Fatalf("LoadSnapshot custom: %v", err)
	}
	detail, ok := customReg.ModelDetail("sensor-demo", map[string]any{})
	if !ok {
		t.Fatal("ModelDetail not found")
	}
	found := false
	for _, mod := range detail.Modules {
		if mod.ModuleID != "custom_mod" {
			continue
		}
		found = true
		if mod.Origin != OriginCustom || len(mod.Properties) != 1 || mod.Properties[0].Origin != OriginCustom {
			t.Fatalf("custom module detail = %+v", mod)
		}
	}
	if !found {
		t.Fatal("custom module missing in detail")
	}

	// 非法 origin 被拒绝。
	bad := snap
	bad.Modules[0].Origin = "weird"
	badRaw, _ := json.Marshal(bad)
	if _, err := ParseSnapshot(badRaw); err == nil {
		t.Fatal("ParseSnapshot accepted invalid origin")
	}
	badModel := snap
	badModel.Model.Origin = OriginStandard
	badModelRaw, _ := json.Marshal(badModel)
	if _, err := ParseSnapshot(badModelRaw); err == nil {
		t.Fatal("ParseSnapshot accepted model origin")
	}
}

func allFunctions(mod *Definition) []Function {
	out := make([]Function, 0, len(mod.Properties)+len(mod.Telemetry)+len(mod.Services)+len(mod.Events))
	out = append(out, mod.Properties...)
	out = append(out, mod.Telemetry...)
	out = append(out, mod.Services...)
	out = append(out, mod.Events...)
	return out
}

func clearFunctionOrigins(mod *Definition) {
	for _, list := range []*[]Function{&mod.Properties, &mod.Telemetry, &mod.Services, &mod.Events} {
		for i := range *list {
			(*list)[i].Origin = ""
		}
	}
}
