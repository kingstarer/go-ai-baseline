package thingmodel

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

func mustLoadEmbedded(t *testing.T) *Registry {
	t.Helper()
	reg, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded() error = %v", err)
	}
	return reg
}

func TestLoadEmbedded(t *testing.T) {
	reg := mustLoadEmbedded(t)
	ids := reg.ModelIDs()
	if len(reg.modules) != 8 {
		t.Fatalf("modules = %v, want 8", sortedStringKeys(reg.modules))
	}
	wantIDs := []string{"env_sensor", "power_meter", "power_supply", "receiver_card", "screen", "sending_card"}
	if !slices.Equal(ids, wantIDs) {
		t.Fatalf("ModelIDs() = %v, want %v", ids, wantIDs)
	}

	summaries := reg.ModelSummaries()
	if len(summaries) != 6 {
		t.Fatalf("len(ModelSummaries()) = %d, want 6", len(summaries))
	}
	envSummary := summaries[0]
	if envSummary.ID != "env_sensor" || len(envSummary.Telemetry) != 11 {
		t.Fatalf("env_sensor summary = %+v, want 11 telemetry specs", envSummary)
	}
	wantTelemetry := [][2]string{
		{"device", "online"}, {"device", "firmware_version"},
		{"env_sensor", "temperature"}, {"env_sensor", "humidity"}, {"env_sensor", "illuminance"},
	}
	got := make([]string, 0, len(envSummary.Telemetry))
	for _, spec := range envSummary.Telemetry {
		got = append(got, spec.ModuleInstance+"."+spec.Identifier)
	}
	for _, want := range wantTelemetry {
		if !slices.Contains(got, want[0]+"."+want[1]) {
			t.Fatalf("env_sensor telemetry missing %v in %v", want, got)
		}
	}

	screenSummary := summaries[4]
	if screenSummary.ID != "screen" || len(screenSummary.ProductParams) != 3 || len(screenSummary.Modules) != 3 {
		t.Fatalf("screen summary = %+v", screenSummary)
	}
	// 模板摘要按 default（outputCount=1）展开 PRODUCT_COUNT 模块。
	foundDefaultOutput := false
	for _, spec := range screenSummary.Telemetry {
		if spec.ModuleInstance == "output:1" {
			foundDefaultOutput = true
		}
		if strings.HasPrefix(spec.ModuleInstance, "output:2") {
			t.Fatalf("template summary should expand outputCount default 1, got %+v", screenSummary.Telemetry)
		}
	}
	if !foundDefaultOutput {
		t.Fatalf("screen summary missing output:1 telemetry: %+v", screenSummary.Telemetry)
	}
}

func TestModuleInstancesHelpers(t *testing.T) {
	single := &Instances{Kind: InstanceSingle}
	counted := &Instances{Kind: InstanceProductCount, Min: intPtr(1), Max: intPtr(4), CountSource: strPtr("channelCount")}
	params := map[string]any{"channelCount": 2}

	if got := Expand("sensor", single, params); !slices.Equal(got, []string{"sensor"}) {
		t.Fatalf("Expand(single) = %v", got)
	}
	if got := Expand("channel", counted, params); !slices.Equal(got, []string{"channel:1", "channel:2"}) {
		t.Fatalf("Expand(counted) = %v", got)
	}
	if !Contains("channel", counted, params, "channel:2") {
		t.Fatal("Contains(channel:2) = false, want true")
	}
	if Contains("sensor", single, params, "sensor:1") {
		t.Fatal("Contains(sensor:1) on SINGLE = true, want false")
	}
	if Contains("channel", counted, params, "output:1") {
		t.Fatal("Contains(other module) = true")
	}
	if Contains("channel", counted, params, "channel:3") {
		t.Fatal("Contains(channel:3) out of count = true")
	}
	if Contains("channel", counted, params, "channel:01") {
		t.Fatal("Contains(channel:01) leading zero = true")
	}
	if ModuleOf("output:2") != "output" || ModuleOf("device") != "device" {
		t.Fatal("ModuleOf mismatch")
	}

	if got := Expand("output", counted, map[string]any{}); !slices.Equal(got, []string{"output:1"}) {
		t.Fatalf("missing param should use min: %v", got)
	}
	if got := Expand("output", counted, map[string]any{"channelCount": 5}); len(got) != 0 {
		t.Fatalf("above max should expand empty: %v", got)
	}
	if got := Expand("output", counted, map[string]any{"channelCount": 0}); len(got) != 0 {
		t.Fatalf("below min should expand empty: %v", got)
	}
	if got := Expand("output", counted, map[string]any{"channelCount": "3"}); len(got) != 3 {
		t.Fatalf("numeric string count should expand 3: %v", got)
	}
	if got := Expand("output", counted, map[string]any{"channelCount": "abc"}); len(got) != 0 {
		t.Fatalf("non-numeric string should expand empty: %v", got)
	}
	if got := Expand("output", counted, map[string]any{"channelCount": 1.5}); len(got) != 0 {
		t.Fatalf("fractional count should expand empty: %v", got)
	}
	if !supportsCount(strPtr("outputCount")) || supportsCount(strPtr("Output-Count")) || supportsCount(nil) {
		t.Fatal("supportsCount mismatch")
	}
}

func TestModelDetailAndInstances(t *testing.T) {
	reg := mustLoadEmbedded(t)

	detail, ok := reg.ModelDetail("env_sensor", nil)
	if !ok || detail.Revision == "" || len(detail.Modules) != 2 {
		t.Fatalf("env_sensor detail = %+v, %v", detail, ok)
	}
	modules := map[string]ModuleDetail{}
	for _, mod := range detail.Modules {
		modules[mod.ModuleID] = mod
	}
	devMod, ok := modules["device"]
	if !ok || len(devMod.Properties) != 5 || devMod.Properties[0].Identifier != "serial_number" {
		t.Fatalf("device module = %+v, want serial_number property first", devMod)
	}
	if len(devMod.Services) != 4 || devMod.Services[0].Identifier != "reboot" {
		t.Fatalf("device services = %+v, want reboot first", devMod.Services)
	}
	if len(devMod.Events) != 3 || devMod.Events[0].Identifier != "online_changed" {
		t.Fatalf("device events = %+v, want online_changed first", devMod.Events)
	}
	if !slices.Equal(devMod.ExpandedInstances, []string{"device"}) {
		t.Fatalf("device expanded = %v", devMod.ExpandedInstances)
	}
	sensorMod := modules["env_sensor"]
	if len(sensorMod.Telemetry) != 3 || sensorMod.Telemetry[0].History == nil ||
		sensorMod.Telemetry[0].History.EffectiveMode() != HistoryModeOnChange {
		t.Fatalf("env_sensor module = %+v, want temperature history mode 1", sensorMod)
	}

	interval, ok := reg.LookupProperty("env_sensor", "env_sensor", "sample_interval", nil)
	if !ok || interval.AccessMode != AccessModeReadWrite || interval.WriteMode != WriteModeDesired || interval.Unit != "s" {
		t.Fatalf("sampling interval = %+v", interval)
	}
	for _, value := range []any{json.Number("4"), json.Number("301"), json.Number("30.5")} {
		if err := reg.ValidateTelemetryValue(interval, value); err == nil {
			t.Fatalf("accepted invalid sampling interval %v", value)
		}
	}
	if err := reg.ValidateTelemetryValue(interval, json.Number("30")); err != nil {
		t.Fatal(err)
	}
	hardware, ok := reg.LookupProperty("env_sensor", "device", "hardware_version", nil)
	if !ok || hardware.AccessMode != AccessModeReadOnly || hardware.WriteMode != "" || devMod.Properties[3].AccessMode != AccessModeReadOnly {
		t.Fatalf("hardware_version = %+v", hardware)
	}

	// sending_card 用产品参数 outputCount=2 展开为 output:1、output:2。
	detail, ok = reg.ModelDetail("sending_card", map[string]any{"outputCount": 2})
	if !ok {
		t.Fatal("ModelDetail(sending_card) ok = false")
	}
	if len(detail.ProductParams) != 3 || detail.ActionCard != nil {
		t.Fatalf("sending_card detail productParams/actionCard = %+v / %+v", detail.ProductParams, detail.ActionCard)
	}
	var outputMod ModuleDetail
	for _, mod := range detail.Modules {
		if mod.ModuleID == "output" {
			outputMod = mod
		}
	}
	if outputMod.Instances == nil || outputMod.Instances.Kind != InstanceProductCount {
		t.Fatalf("output instances = %+v, want PRODUCT_COUNT", outputMod.Instances)
	}
	if !slices.Equal(outputMod.ExpandedInstances, []string{"output:1", "output:2"}) {
		t.Fatalf("output expanded = %v, want output:1 output:2", outputMod.ExpandedInstances)
	}
	if len(outputMod.Properties) != 2 || outputMod.Properties[0].ValueSource != ValueSourceProductParams || outputMod.Properties[0].ParamKey != "maxResolutionWidth" {
		t.Fatalf("output property = %+v", outputMod.Properties)
	}

	// 缺省参数按规则 min 展开 1 个；越界参数展开 0 个。
	detail, _ = reg.ModelDetail("screen", nil)
	for _, mod := range detail.Modules {
		if mod.ModuleID == "output" && !slices.Equal(mod.ExpandedInstances, []string{"output:1"}) {
			t.Fatalf("default expanded = %v, want [output:1]", mod.ExpandedInstances)
		}
	}
	detail, _ = reg.ModelDetail("screen", map[string]any{"outputCount": 0})
	for _, mod := range detail.Modules {
		if mod.ModuleID == "output" && len(mod.ExpandedInstances) != 0 {
			t.Fatalf("out-of-range expanded = %v, want empty", mod.ExpandedInstances)
		}
	}
	if _, ok := reg.ModelDetail("nope", nil); ok {
		t.Fatal("ModelDetail(nope) ok = true, want false")
	}
}

func TestLookupTelemetryInstances(t *testing.T) {
	reg := mustLoadEmbedded(t)
	params := map[string]any{"outputCount": 2}

	if fn, ok := reg.LookupTelemetry("sending_card", "output:2", "brightness", params); !ok || fn.DataType != "float" {
		t.Fatalf("LookupTelemetry(output:2.brightness) = %+v, %v", fn, ok)
	}
	if _, ok := reg.LookupTelemetry("sending_card", "output:1", "screen_state", params); !ok {
		t.Fatal("LookupTelemetry(output:1.screen_state) = false, want true")
	}
	for _, instance := range []string{"output", "output:3", "output:0", "output:01", "output:x", "device:1"} {
		if _, ok := reg.LookupTelemetry("sending_card", instance, "screen_state", params); ok {
			t.Fatalf("LookupTelemetry(%s.screen_state) = true, want false", instance)
		}
	}
	if _, ok := reg.LookupTelemetry("sending_card", "device", "online", params); !ok {
		t.Fatal("LookupTelemetry(device.online) = false, want true")
	}
	if _, ok := reg.LookupTelemetry("sending_card", "output:1", "unknown", params); ok {
		t.Fatal("LookupTelemetry(unknown identifier) = true")
	}
	if _, ok := reg.LookupTelemetry("env_sensor", "env_sensor", "temperature", nil); !ok {
		t.Fatal("LookupTelemetry(env_sensor.temperature) = false")
	}
	if _, ok := reg.LookupTelemetry("nope", "device", "online", nil); ok {
		t.Fatal("LookupTelemetry(unknown model) = true")
	}
	if _, ok := reg.LookupTelemetry("sending_card", "output:1", "brightness", map[string]any{"outputCount": 0}); ok {
		t.Fatal("LookupTelemetry with count 0 should be false")
	}
	if _, ok := reg.LookupTelemetry("sending_card", "output:1", "brightness", map[string]any{"outputCount": "abc"}); ok {
		t.Fatal("LookupTelemetry with non-numeric count should be false")
	}
}

func TestExportAndLoadSnapshot(t *testing.T) {
	reg := mustLoadEmbedded(t)
	params := map[string]any{"outputCount": 2}
	data, err := reg.ExportModel("sending_card", "my-product")
	if err != nil {
		t.Fatalf("ExportModel() error = %v", err)
	}
	own, err := LoadSnapshot(data)
	if err != nil {
		t.Fatalf("LoadSnapshot() error = %v", err)
	}
	if !own.HasModel("my-product") || own.HasModel("sending_card") {
		t.Fatalf("snapshot models = %v, want only my-product", own.ModelIDs())
	}
	fn, ok := own.LookupTelemetry("my-product", "output:2", "brightness", params)
	if !ok || fn.DataType != "float" {
		t.Fatalf("snapshot LookupTelemetry = %+v, %v", fn, ok)
	}
	detail, ok := own.ModelDetail("my-product", params)
	if !ok || detail.ID != "my-product" || len(detail.Modules) != 3 {
		t.Fatalf("snapshot ModelDetail = %+v, %v", detail, ok)
	}
	for _, mod := range detail.Modules {
		if mod.ModuleID == "output" && !slices.Equal(mod.ExpandedInstances, []string{"output:1", "output:2"}) {
			t.Fatalf("snapshot output expanded = %v", mod.ExpandedInstances)
		}
	}

	if _, err := reg.ExportModel("nope", "x"); err == nil {
		t.Fatal("ExportModel(unknown) error = nil")
	}
	if _, err := LoadSnapshot([]byte(`{"model":{"schemaVersion":1}}`)); err == nil {
		t.Fatal("LoadSnapshot(bad) error = nil")
	}
	var snap map[string]any
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	snap["model"].(map[string]any)["moduleRefs"] = []any{"missing"}
	mutated, _ := json.Marshal(snap)
	if _, err := LoadSnapshot(mutated); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("LoadSnapshot(mutated) error = %v, want module not found", err)
	}
}

func TestValidateProductParams(t *testing.T) {
	reg := mustLoadEmbedded(t)

	validated, err := reg.ValidateProductParams("screen", map[string]any{})
	if err != nil {
		t.Fatalf("ValidateProductParams(empty) error = %v", err)
	}
	count, ok := toInt(validated["outputCount"])
	if !ok || count != 1 {
		t.Fatalf("outputCount default = %v, want 1", validated["outputCount"])
	}

	validated, err = reg.ValidateProductParams("screen", map[string]any{"outputCount": nil, "maxResolutionWidth": nil})
	if count, ok := toInt(validated["outputCount"]); err != nil || !ok || count != 1 || len(validated) != 1 {
		t.Fatalf("null params should use missing-value rules, result = %v, %v", validated, err)
	}

	validated, err = reg.ValidateProductParams("screen", map[string]any{
		"outputCount":        json.Number("1"),
		"maxResolutionWidth": json.Number("1920"),
	})
	if err != nil {
		t.Fatalf("ValidateProductParams(valid) error = %v", err)
	}
	if count, ok := toInt(validated["outputCount"]); !ok || count != 1 {
		t.Fatalf("outputCount = %v, want 1", validated["outputCount"])
	}

	cases := []struct {
		name  string
		input map[string]any
		want  string
	}{
		{"unknown key", map[string]any{"nope": 1}, "unknown product param"},
		{"count below min", map[string]any{"outputCount": json.Number("0")}, "invalid product param outputCount"},
		{"count above max", map[string]any{"outputCount": json.Number("5")}, "invalid product param outputCount"},
		{"count float", map[string]any{"outputCount": json.Number("1.5")}, "invalid product param outputCount"},
		{"count string", map[string]any{"outputCount": "2"}, "invalid product param outputCount"},
		{"width not int", map[string]any{"maxResolutionWidth": "1920"}, "invalid product param maxResolutionWidth"},
		{"width below min", map[string]any{"maxResolutionWidth": json.Number("0")}, "invalid product param maxResolutionWidth"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := reg.ValidateProductParams("screen", tc.input)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want contains %q", err, tc.want)
			}
		})
	}
	if _, err := reg.ValidateProductParams("nope", map[string]any{}); err == nil {
		t.Fatal("unknown model should fail")
	}
	if _, err := reg.ValidateProductParams("screen", nil); err == nil {
		t.Fatal("nil params should fail")
	}

	fsys := fstest.MapFS{
		"specs/module-m.json": &fstest.MapFile{Data: []byte(`{
			"schemaVersion":1,"moduleId":"m","instances":{"kind":"PRODUCT_COUNT","min":1,"countSource":"c"},
			"revision":"r","languages":["zh-CN","en","th"],"name":{"zh-CN":"模块","en":"M","th":"ม"}}`)},
		"specs/model-m.json": &fstest.MapFile{Data: []byte(`{
			"schemaVersion":1,"modelId":"mm","revision":"r","languages":["zh-CN","en","th"],
			"name":{"zh-CN":"模型","en":"M","th":"ม"},"moduleRefs":["m"],
			"productParams":[
				{"key":"c","name":{"zh-CN":"数量","en":"Count","th":"จำนวน"},"dataType":"int32","required":true,"specs":{"min":1}},
				{"key":"mode","name":{"zh-CN":"模式","en":"Mode","th":"โหมด"},"dataType":"enum","specs":{"ref":"mode_enum"}},
				{"key":"label","name":{"zh-CN":"标签","en":"Label","th":"ป้าย"},"dataType":"text","specs":{"maxLength":3}}
			],
			"enums":{"mode_enum":[{"value":1,"code":"a","name":{"zh-CN":"甲","en":"A","th":"ก"}}]}}`)},
	}
	small, err := LoadFS(fsys)
	if err != nil {
		t.Fatalf("LoadFS(small) error = %v", err)
	}
	for _, input := range []map[string]any{{}, {"c": nil}} {
		if _, err := small.ValidateProductParams("mm", input); err == nil || !strings.Contains(err.Error(), "missing required product param: c") {
			t.Fatalf("missing required input %v, error = %v", input, err)
		}
	}
	if _, err := small.ValidateProductParams("mm", map[string]any{"c": json.Number("1"), "mode": json.Number("2")}); err == nil ||
		!strings.Contains(err.Error(), "invalid product param mode") {
		t.Fatalf("enum out of range error = %v", err)
	}
	if _, err := small.ValidateProductParams("mm", map[string]any{"c": json.Number("1"), "mode": json.Number("1"), "label": "abcd"}); err == nil ||
		!strings.Contains(err.Error(), "invalid product param label") {
		t.Fatalf("text too long error = %v", err)
	}
	if got, err := small.ValidateProductParams("mm", map[string]any{"c": json.Number("3"), "mode": json.Number("1"), "label": "abc"}); err != nil || len(got) != 3 {
		t.Fatalf("valid small params = %v, %v", got, err)
	}
}

// loadWithMutation 基于内置 specs 复制一份 MapFS，用 mutate 修改文件 JSON 对象后重新加载。
func loadWithMutation(t *testing.T, mutate func(files map[string]map[string]any)) (*Registry, error) {
	t.Helper()
	entries, err := fs.ReadDir(specFS, "specs")
	if err != nil {
		t.Fatalf("read embedded specs: %v", err)
	}
	objects := make(map[string]map[string]any, len(entries))
	for _, entry := range entries {
		raw, err := fs.ReadFile(specFS, "specs/"+entry.Name())
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Fatalf("unmarshal %s: %v", entry.Name(), err)
		}
		objects[entry.Name()] = obj
	}
	mutate(objects)
	fsys := fstest.MapFS{}
	for name, obj := range objects {
		raw, err := json.Marshal(obj)
		if err != nil {
			t.Fatalf("marshal %s: %v", name, err)
		}
		fsys["specs/"+name] = &fstest.MapFile{Data: raw}
	}
	return LoadFS(fsys)
}

func TestLoadRejectsBadDefinitions(t *testing.T) {
	cases := []struct {
		name   string
		want   string
		mutate func(files map[string]map[string]any)
	}{
		{"model defines telemetry", "model can only reference", func(f map[string]map[string]any) {
			f["model-env_sensor.json"]["telemetry"] = []any{map[string]any{"identifier": "x"}}
		}},
		{"model defines fields", "model can only reference", func(f map[string]map[string]any) {
			f["model-env_sensor.json"]["fields"] = map[string]any{}
		}},
		{"model defines instances", "model can only reference", func(f map[string]map[string]any) {
			f["model-env_sensor.json"]["instances"] = map[string]any{"kind": "SINGLE"}
		}},
		{"module declares actionCard", "actionCard", func(f map[string]map[string]any) {
			f["device.json"]["actionCard"] = map[string]any{"actions": []any{}}
		}},
		{"module declares productParams", "productParams", func(f map[string]map[string]any) {
			f["device.json"]["productParams"] = []any{}
		}},
		{"module declares moduleRefs", "standard module cannot", func(f map[string]map[string]any) {
			f["device.json"]["moduleRefs"] = []any{}
		}},
		{"action unknown service", "action references service not in model", func(f map[string]map[string]any) {
			f["model-sending_card.json"]["actionCard"].(map[string]any)["actions"].([]any)[0].(map[string]any)["service"] = "output.nope"
		}},
		{"action service not service category", "can only reference services", func(f map[string]map[string]any) {
			f["model-sending_card.json"]["actionCard"].(map[string]any)["actions"].([]any)[0].(map[string]any)["service"] = "output.brightness"
		}},
		{"actionCard empty", "at least one action", func(f map[string]map[string]any) {
			f["model-sending_card.json"]["actionCard"] = map[string]any{"actions": []any{}}
		}},
		{"action missing waitForSuccess", "waitForSuccess", func(f map[string]map[string]any) {
			delete(f["model-sending_card.json"]["actionCard"].(map[string]any)["actions"].([]any)[0].(map[string]any), "waitForSuccess")
		}},
		{"action duplicate priority", "duplicate action priority", func(f map[string]map[string]any) {
			actions := f["model-sending_card.json"]["actionCard"].(map[string]any)["actions"].([]any)
			actions[1].(map[string]any)["priority"] = actions[0].(map[string]any)["priority"]
		}},
		{"action unknown editor", "unknown field", func(f map[string]map[string]any) {
			f["model-sending_card.json"]["actionCard"].(map[string]any)["actions"].([]any)[0].(map[string]any)["editor"] = "datePicker"
		}},
		{"action preset not in input", "preset parameter", func(f map[string]map[string]any) {
			f["model-sending_card.json"]["actionCard"].(map[string]any)["actions"].([]any)[0].(map[string]any)["preset"] = map[string]any{"nope": 1}
		}},
		{"missing dataType", "dataType", func(f map[string]map[string]any) {
			delete(f["device.json"]["telemetry"].([]any)[0].(map[string]any), "dataType")
		}},
		{"duplicate identifier across categories", "duplicate function full name", func(f map[string]map[string]any) {
			f["device.json"]["services"].([]any)[0].(map[string]any)["identifier"] = "online"
		}},
		{"invalid unit", "invalid unit", func(f map[string]map[string]any) {
			f["module-env_sensor.json"]["telemetry"].([]any)[0].(map[string]any)["unit"] = "KB"
		}},
		{"missing thai", "missing th", func(f map[string]map[string]any) {
			delete(f["device.json"]["properties"].([]any)[0].(map[string]any)["name"].(map[string]any), "th")
		}},
		{"description missing language", "description", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["description"] = map[string]any{"zh-CN": "说明", "en": "desc"}
		}},
		{"event param ref not found", "ref", func(f map[string]map[string]any) {
			f["device.json"]["events"].([]any)[0].(map[string]any)["params"].([]any)[1].(map[string]any)["ref"] = "nonexistent"
		}},
		{"service input ref not found", "ref", func(f map[string]map[string]any) {
			f["device.json"]["services"].([]any)[0].(map[string]any)["input"].([]any)[0].(map[string]any)["ref"] = "nonexistent"
		}},
		{"history mode2 interval too small", "intervalSeconds", func(f map[string]map[string]any) {
			f["module-env_sensor.json"]["telemetry"].([]any)[0].(map[string]any)["history"] = map[string]any{"mode": 2, "intervalSeconds": 30}
		}},
		{"history mode2 interval too large", "intervalSeconds", func(f map[string]map[string]any) {
			f["module-env_sensor.json"]["telemetry"].([]any)[0].(map[string]any)["history"] = map[string]any{"mode": 2, "intervalSeconds": 90000}
		}},
		{"history mode1 with interval", "cannot carry intervalSeconds", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["history"] = map[string]any{"mode": 1, "intervalSeconds": 60}
		}},
		{"history invalid mode", "history.mode", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["history"] = map[string]any{"mode": 3}
		}},
		{"history missing mode", "history.mode", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["history"] = map[string]any{}
		}},
		{"property missing valueSource", "valueSource", func(f map[string]map[string]any) {
			delete(f["device.json"]["properties"].([]any)[0].(map[string]any), "valueSource")
		}},
		{"property invalid valueSource", "valueSource", func(f map[string]map[string]any) {
			f["device.json"]["properties"].([]any)[0].(map[string]any)["valueSource"] = "unknown"
		}},
		{"property unknown accessMode", "invalid accessMode", func(f map[string]map[string]any) {
			f["device.json"]["properties"].([]any)[0].(map[string]any)["accessMode"] = "writeOnly"
		}},
		{"readOnly property with writeMode", "cannot carry writeMode", func(f map[string]map[string]any) {
			f["device.json"]["properties"].([]any)[0].(map[string]any)["writeMode"] = "desired"
		}},
		{"readWrite property with registry value", "requires device_report", func(f map[string]map[string]any) {
			property := f["device.json"]["properties"].([]any)[0].(map[string]any)
			property["accessMode"], property["writeMode"] = "readWrite", "desired"
		}},
		{"readWrite property without writeMode", "writeMode=desired", func(f map[string]map[string]any) {
			delete(f["module-env_sensor.json"]["properties"].([]any)[0].(map[string]any), "writeMode")
		}},
		{"property with service input", "cannot carry service or event fields", func(f map[string]map[string]any) {
			f["device.json"]["properties"].([]any)[0].(map[string]any)["input"] = []any{map[string]any{"ref": "brightness", "required": true}}
		}},
		{"telemetry with accessMode", "only properties", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["accessMode"] = "readOnly"
		}},
		{"property with history", "property cannot carry history", func(f map[string]map[string]any) {
			f["device.json"]["properties"].([]any)[0].(map[string]any)["history"] = map[string]any{"mode": 1}
		}},
		{"property product_params missing paramKey", "paramKey", func(f map[string]map[string]any) {
			delete(f["output.json"]["properties"].([]any)[0].(map[string]any), "paramKey")
		}},
		{"property wrong valueSource with paramKey", "paramKey", func(f map[string]map[string]any) {
			f["output.json"]["properties"].([]any)[0].(map[string]any)["valueSource"] = "device_registry"
		}},
		{"telemetry with valueSource", "valueSource", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["valueSource"] = "device_registry"
		}},
		{"telemetry missing sourceMode", "sourceMode", func(f map[string]map[string]any) {
			delete(f["device.json"]["telemetry"].([]any)[0].(map[string]any), "sourceMode")
		}},
		{"telemetry invalid sourceMode", "sourceMode", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["sourceMode"] = "cloud"
		}},
		{"telemetry with callType", "cannot carry service or event fields", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["callType"] = "async"
		}},
		{"telemetry specs ref missing enum", "specs.ref", func(f map[string]map[string]any) {
			f["module-env_sensor.json"]["telemetry"].([]any)[0].(map[string]any)["dataType"] = "enum"
			f["module-env_sensor.json"]["telemetry"].([]any)[0].(map[string]any)["specs"] = map[string]any{"ref": "nope"}
		}},
		{"service mandatory", "mandatory", func(f map[string]map[string]any) {
			f["device.json"]["services"].([]any)[0].(map[string]any)["mandatory"] = true
		}},
		{"service with dataType", "cannot carry dataType", func(f map[string]map[string]any) {
			f["device.json"]["services"].([]any)[0].(map[string]any)["dataType"] = "bool"
		}},
		{"service with specs", "cannot carry dataType", func(f map[string]map[string]any) {
			f["device.json"]["services"].([]any)[0].(map[string]any)["specs"] = map[string]any{"min": 0}
		}},
		{"service missing callType", "callType", func(f map[string]map[string]any) {
			delete(f["device.json"]["services"].([]any)[0].(map[string]any), "callType")
		}},
		{"service with type", "event fields", func(f map[string]map[string]any) {
			f["device.json"]["services"].([]any)[0].(map[string]any)["type"] = "info"
		}},
		{"event invalid type", "event type", func(f map[string]map[string]any) {
			f["device.json"]["events"].([]any)[0].(map[string]any)["type"] = "warn"
		}},
		{"event with callType", "service fields", func(f map[string]map[string]any) {
			f["device.json"]["events"].([]any)[0].(map[string]any)["callType"] = "async"
		}},
		{"function module other module", "another module", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["module"] = "screen"
		}},
		{"invalid identifier", "identifier", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["identifier"] = "Online"
		}},
		{"unknown json field", "parse json", func(f map[string]map[string]any) {
			f["device.json"]["telemetry"].([]any)[0].(map[string]any)["unknownKey"] = true
		}},
		{"duplicate fields across files", "already defined", func(f map[string]map[string]any) {
			f["module-env_sensor.json"]["fields"] = map[string]any{"online": map[string]any{
				"name": map[string]any{"zh-CN": "重复", "en": "Dup", "th": "ซ้ำ"}, "dataType": "bool",
			}}
		}},
		{"duplicate enum across files", "already defined", func(f map[string]map[string]any) {
			f["module-env_sensor.json"]["enums"] = map[string]any{"online_reason": []any{}}
		}},
		{"enum missing th", "missing th", func(f map[string]map[string]any) {
			delete(f["device.json"]["enums"].(map[string]any)["online_reason"].([]any)[0].(map[string]any)["name"].(map[string]any), "th")
		}},
		{"enum duplicate value", "duplicate value", func(f map[string]map[string]any) {
			opts := f["device.json"]["enums"].(map[string]any)["online_reason"].([]any)
			opts[1].(map[string]any)["value"] = opts[0].(map[string]any)["value"]
		}},
		{"enum duplicate code", "duplicate code", func(f map[string]map[string]any) {
			opts := f["device.json"]["enums"].(map[string]any)["online_reason"].([]any)
			opts[1].(map[string]any)["code"] = opts[0].(map[string]any)["code"]
		}},
		{"field enum ref missing", "specs.ref", func(f map[string]map[string]any) {
			f["device.json"]["fields"].(map[string]any)["reason"].(map[string]any)["specs"] = map[string]any{"ref": "nope"}
		}},
		{"model without refs", "moduleRefs or functionRefs", func(f map[string]map[string]any) {
			delete(f["model-env_sensor.json"], "moduleRefs")
		}},
		{"model unknown moduleRef", "not found", func(f map[string]map[string]any) {
			f["model-env_sensor.json"]["moduleRefs"] = append(f["model-env_sensor.json"]["moduleRefs"].([]any), "nonexistent")
		}},
		{"model duplicate moduleRef", "duplicate moduleRef", func(f map[string]map[string]any) {
			f["model-env_sensor.json"]["moduleRefs"] = []any{"device", "device"}
		}},
		{"model unknown functionRef", "functionRef", func(f map[string]map[string]any) {
			f["model-env_sensor.json"]["functionRefs"] = []any{"device.nope"}
		}},
		{"model duplicate functionRef", "duplicate functionRef", func(f map[string]map[string]any) {
			f["model-env_sensor.json"]["functionRefs"] = []any{"device.online", "device.online"}
		}},
		{"productCount param missing", "countSource", func(f map[string]map[string]any) {
			f["model-screen.json"]["productParams"] = f["model-screen.json"]["productParams"].([]any)[1:]
		}},
		{"productCount param wrong type", "countSource", func(f map[string]map[string]any) {
			f["model-screen.json"]["productParams"].([]any)[0].(map[string]any)["dataType"] = "text"
		}},
		{"paramKey not declared", "paramKey", func(f map[string]map[string]any) {
			f["model-screen.json"]["productParams"] = f["model-screen.json"]["productParams"].([]any)[:1]
		}},
		{"SINGLE with countSource", "SINGLE instance cannot configure", func(f map[string]map[string]any) {
			f["device.json"]["instances"] = map[string]any{"kind": "SINGLE", "countSource": "x"}
		}},
		{"PRODUCT_COUNT missing min", "invalid PRODUCT_COUNT", func(f map[string]map[string]any) {
			delete(f["output.json"]["instances"].(map[string]any), "min")
		}},
		{"PRODUCT_COUNT max below min", "invalid PRODUCT_COUNT", func(f map[string]map[string]any) {
			f["output.json"]["instances"].(map[string]any)["max"] = 0
		}},
		{"PRODUCT_COUNT invalid countSource", "invalid PRODUCT_COUNT", func(f map[string]map[string]any) {
			f["output.json"]["instances"].(map[string]any)["countSource"] = "Output-Count"
		}},
		{"module invalid kind", "instances.kind", func(f map[string]map[string]any) {
			f["output.json"]["instances"] = map[string]any{"kind": "MANY"}
		}},
		{"product param invalid key", "productParams", func(f map[string]map[string]any) {
			f["model-screen.json"]["productParams"].([]any)[0].(map[string]any)["key"] = "OutputCount"
		}},
		{"product param invalid dataType", "dataType", func(f map[string]map[string]any) {
			f["model-screen.json"]["productParams"].([]any)[1].(map[string]any)["dataType"] = "blob"
		}},
		{"product param invalid unit", "unit", func(f map[string]map[string]any) {
			f["model-screen.json"]["productParams"].([]any)[0].(map[string]any)["unit"] = "km"
		}},
		{"product param enum ref missing", "specs.ref", func(f map[string]map[string]any) {
			param := f["model-screen.json"]["productParams"].([]any)[1].(map[string]any)
			param["dataType"] = "enum"
			param["specs"] = map[string]any{"ref": "nope"}
		}},
		{"wrong languages", "languages", func(f map[string]map[string]any) {
			f["device.json"]["languages"] = []any{"zh-CN", "en"}
		}},
		{"missing revision", "revision", func(f map[string]map[string]any) {
			delete(f["device.json"], "revision")
		}},
		{"both moduleId and modelId", "exactly one", func(f map[string]map[string]any) {
			f["device.json"]["modelId"] = "x"
		}},
		{"invalid modelId", "invalid modelId", func(f map[string]map[string]any) {
			f["model-env_sensor.json"]["modelId"] = "Env-Sensor"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadWithMutation(t, func(files map[string]map[string]any) {
				// Exercise action-card validation on a fixture while the shipped
				// examples only declare device-level capabilities.
				name := map[string]any{"zh-CN": "亮度", "en": "Brightness", "th": "ความสว่าง"}
				files["model-sending_card.json"]["actionCard"] = map[string]any{"actions": []any{
					map[string]any{"key": "setBrightness", "name": name, "service": "output.set_brightness", "priority": 10, "waitForSuccess": true},
					map[string]any{"key": "screenOn", "name": name, "service": "output.set_screen_state", "priority": 20, "waitForSuccess": true},
				}}
				tc.mutate(files)
			})
			if err == nil {
				t.Fatalf("LoadFS() error = nil, want error containing %q", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want contains %q", err.Error(), tc.want)
			}
		})
	}
}

func TestLoadAcceptsValidVariants(t *testing.T) {
	reg, err := loadWithMutation(t, func(f map[string]map[string]any) {
		// 显式 module 与缺省一致是合法的。
		f["device.json"]["telemetry"].([]any)[0].(map[string]any)["module"] = "device"
	})
	if err != nil {
		t.Fatalf("explicit same module error = %v", err)
	}
	if !reg.HasModel("env_sensor") {
		t.Fatal("env_sensor missing")
	}

	// functionRefs 单项引用其它模块的功能（不整模块引入）也是合法的。
	fsys := fstest.MapFS{
		"specs/module-a.json": &fstest.MapFile{Data: []byte(`{
			"schemaVersion":1,"moduleId":"a","instances":{"kind":"SINGLE"},"revision":"r",
			"languages":["zh-CN","en","th"],"name":{"zh-CN":"甲","en":"A","th":"ก"},
			"telemetry":[{"sourceMode":"device_only","identifier":"t","name":{"zh-CN":"值","en":"T","th":"ต"},"dataType":"bool"}]}`)},
		"specs/model-m.json": &fstest.MapFile{Data: []byte(`{
			"schemaVersion":1,"modelId":"m","revision":"r","languages":["zh-CN","en","th"],
			"name":{"zh-CN":"模型","en":"M","th":"ม"},"functionRefs":["a.t"]}`)},
	}
	onlyRef, err := LoadFS(fsys)
	if err != nil {
		t.Fatalf("functionRefs-only model load error = %v", err)
	}
	if _, ok := onlyRef.LookupTelemetry("m", "a", "t", nil); !ok {
		t.Fatal("functionRefs-only telemetry not addressable")
	}
	exported, err := onlyRef.ExportModel("m", "prod")
	if err != nil {
		t.Fatalf("ExportModel(functionRefs) error = %v", err)
	}
	if _, err := LoadSnapshot(exported); err != nil {
		t.Fatalf("functionRefs-only snapshot load error = %v", err)
	}

	// schemaVersion 字符串 "1" 接受；数字 2、"2"、1.0、true、缺失拒绝。
	base := `{"schemaVersion":%s"moduleId":"m","instances":{"kind":"SINGLE"},"revision":"r",` +
		`"languages":["zh-CN","en","th"],"name":{"zh-CN":"模块","en":"M","th":"ท"}}`
	fsys = fstest.MapFS{"specs/module-m.json": &fstest.MapFile{Data: []byte(strings.Replace(base, "%s", `"1",`, 1))}}
	if _, err := LoadFS(fsys); err != nil {
		t.Fatalf(`schemaVersion "1" should load: %v`, err)
	}
	for _, raw := range []string{`2,`, `"2",`, `1.0,`, `"v1",`, `true,`, ``} {
		fsys := fstest.MapFS{"specs/module-m.json": &fstest.MapFile{Data: []byte(strings.Replace(base, "%s", raw, 1))}}
		if raw == `` {
			fsys = fstest.MapFS{"specs/module-m.json": &fstest.MapFile{Data: []byte(`{"moduleId":"m","instances":{"kind":"SINGLE"},"revision":"r",` +
				`"languages":["zh-CN","en","th"],"name":{"zh-CN":"模块","en":"M","th":"ท"}}`)}}
		}
		_, err := LoadFS(fsys)
		if err == nil {
			t.Fatalf("schemaVersion %q should fail", raw)
		}
		if raw == `` && !strings.Contains(err.Error(), "schemaVersion") {
			t.Fatalf("missing schemaVersion error = %v", err)
		}
	}
}

func TestEmptyDirRejected(t *testing.T) {
	_, err := LoadFS(fstest.MapFS{})
	if err == nil {
		t.Fatal("LoadFS(empty dir) error = nil")
	}
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) && !strings.Contains(err.Error(), "specs") {
		t.Fatalf("empty dir error = %v", err)
	}
}

func intPtr(v int) *int { return &v }
func strPtr(v string) *string {
	return &v
}
