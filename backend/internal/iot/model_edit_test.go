package iot

import (
	"context"
	"encoding/json"
	"testing"

	"go-ai-baseline/internal/thingmodel"
)

func testNames(zh, en, th string) map[string]string {
	return map[string]string{"zh-CN": zh, "en": en, "th": th}
}

func findModuleDetail(detail thingmodel.ModelDetail, moduleID string) *thingmodel.ModuleDetail {
	for i := range detail.Modules {
		if detail.Modules[i].ModuleID == moduleID {
			return &detail.Modules[i]
		}
	}
	return nil
}

func findFunctionDetail(detail thingmodel.ModelDetail, moduleID, kind, identifier string) *thingmodel.Function {
	mod := findModuleDetail(detail, moduleID)
	if mod == nil {
		return nil
	}
	var list []thingmodel.Function
	switch kind {
	case "property":
		list = mod.Properties
	case "telemetry":
		list = mod.Telemetry
	case "service":
		list = mod.Services
	case "event":
		list = mod.Events
	}
	for i := range list {
		if list[i].Identifier == identifier {
			return &list[i]
		}
	}
	return nil
}

func TestThingModelEditRenameAddAndReset(t *testing.T) {
	svc, _, _ := newTestServiceWithTS(t)
	ctx := context.Background()

	product, err := svc.CreateProduct(ctx, CreateProductInput{Code: "sensor-edit", Name: "可编辑传感", TemplateID: "env_sensor"})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	detail, err := svc.ModelDetail(ctx, product.ID)
	if err != nil {
		t.Fatalf("ModelDetail: %v", err)
	}
	for _, mod := range detail.Modules {
		if mod.Origin != thingmodel.OriginStandard {
			t.Fatalf("initial module %s origin = %q", mod.ModuleID, mod.Origin)
		}
	}
	if fn := findFunctionDetail(detail, "device", "property", "serial_number"); fn == nil || fn.Origin != thingmodel.OriginStandard {
		t.Fatalf("initial standard property = %+v", fn)
	}

	// 改名：只能改显示名称，origin 保持 standard。
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "rename", Kind: "module", ModuleID: "device", Name: testNames("设备信息", "Device Info", "ข้อมูลอุปกรณ์"),
	})
	if err != nil {
		t.Fatalf("rename module: %v", err)
	}
	if mod := findModuleDetail(detail, "device"); mod == nil || mod.Origin != thingmodel.OriginStandard || mod.Name["zh-CN"] != "设备信息" {
		t.Fatalf("renamed module = %+v", mod)
	}
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "rename", Kind: "property", ModuleID: "device", Identifier: "serial_number",
		Name: testNames("设备序列号", "Serial Number", "หมายเลขซีเรียล"),
	})
	if err != nil {
		t.Fatalf("rename property: %v", err)
	}
	if fn := findFunctionDetail(detail, "device", "property", "serial_number"); fn == nil || fn.Origin != thingmodel.OriginStandard || fn.Name["zh-CN"] != "设备序列号" {
		t.Fatalf("renamed property = %+v", fn)
	}

	// 新增模块（custom）与四类功能（全部 custom）。
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "add", Kind: "module", ModuleID: "custom_sensor",
		Name:      testNames("自定义传感", "Custom Sensor", "เซ็นเซอร์กำหนดเอง"),
		Instances: &thingmodel.Instances{Kind: thingmodel.InstanceSingle},
	})
	if err != nil {
		t.Fatalf("add module: %v", err)
	}
	if mod := findModuleDetail(detail, "custom_sensor"); mod == nil || mod.Origin != thingmodel.OriginCustom {
		t.Fatalf("custom module = %+v", mod)
	}
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "add", Kind: "property", ModuleID: "custom_sensor", Identifier: "level",
		Name: testNames("等级", "Level", "ระดับ"), DataType: "int32",
		SourceMode: thingmodel.SourceModeDeviceOnly, ValueSource: thingmodel.ValueSourceDeviceReport,
	})
	if err != nil {
		t.Fatalf("add property: %v", err)
	}
	if fn := findFunctionDetail(detail, "custom_sensor", "property", "level"); fn == nil || fn.Origin != thingmodel.OriginCustom {
		t.Fatalf("custom property = %+v", fn)
	}
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "add", Kind: "telemetry", ModuleID: "custom_sensor", Identifier: "voltage",
		Name: testNames("电压", "Voltage", "แรงดันไฟฟ้า"), DataType: "double",
		SourceMode: thingmodel.SourceModeDeviceOnly,
		History:    &thingmodel.History{Mode: intPtr(thingmodel.HistoryModeOnChange)},
	})
	if err != nil {
		t.Fatalf("add telemetry: %v", err)
	}
	if fn := findFunctionDetail(detail, "custom_sensor", "telemetry", "voltage"); fn == nil || fn.Origin != thingmodel.OriginCustom {
		t.Fatalf("custom telemetry = %+v", fn)
	}
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "add", Kind: "service", ModuleID: "device", Identifier: "self_test",
		Name: testNames("自检", "Self Test", "ทดสอบตัวเอง"), CallType: "async",
	})
	if err != nil {
		t.Fatalf("add service: %v", err)
	}
	if fn := findFunctionDetail(detail, "device", "service", "self_test"); fn == nil || fn.Origin != thingmodel.OriginCustom {
		t.Fatalf("custom service = %+v", fn)
	}
	if mod := findModuleDetail(detail, "device"); mod == nil || mod.Origin != thingmodel.OriginStandard {
		t.Fatalf("standard module with custom service origin = %+v", mod)
	}
	if fn := findFunctionDetail(detail, "device", "telemetry", "online"); fn == nil || fn.Origin != thingmodel.OriginStandard {
		t.Fatalf("untouched standard telemetry origin = %+v", fn)
	}
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "add", Kind: "event", ModuleID: "env_sensor", Identifier: "overheat",
		Name: testNames("过热", "Overheat", "ร้อนเกินไป"), Type: "alert",
	})
	if err != nil {
		t.Fatalf("add event: %v", err)
	}
	if fn := findFunctionDetail(detail, "env_sensor", "event", "overheat"); fn == nil || fn.Origin != thingmodel.OriginCustom {
		t.Fatalf("custom event = %+v", fn)
	}

	// 自定义项改名后仍是 custom。
	detail, err = svc.EditThingModel(ctx, product.ID, ThingModelEditInput{
		Op: "rename", Kind: "property", ModuleID: "custom_sensor", Identifier: "level",
		Name: testNames("等级2", "Level2", "ระดับ2"),
	})
	if err != nil {
		t.Fatalf("rename custom property: %v", err)
	}
	if fn := findFunctionDetail(detail, "custom_sensor", "property", "level"); fn == nil || fn.Origin != thingmodel.OriginCustom {
		t.Fatalf("renamed custom property = %+v", fn)
	}

	// 新增遥测立即可按缓存后的新模型上报。
	dev, err := svc.CreateDevice(ctx, CreateDeviceInput{ProductID: product.ID, Name: "编辑设备", SN: "EDIT-001"})
	if err != nil {
		t.Fatalf("CreateDevice: %v", err)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{{
		ModuleInstance: "custom_sensor", Identifier: "voltage", Value: json.Number("12.5"),
	}}); err != nil {
		t.Fatalf("ReportTelemetry custom telemetry: %v", err)
	}

	// 非法编辑统一 invalid_request。
	badCases := []struct {
		name string
		in   ThingModelEditInput
	}{
		{"unknown op", ThingModelEditInput{Op: "delete", Kind: "module", ModuleID: "device"}},
		{"module rename with identifier", ThingModelEditInput{Op: "rename", Kind: "module", ModuleID: "device", Identifier: "x", Name: testNames("a", "a", "a")}},
		{"rename missing module", ThingModelEditInput{Op: "rename", Kind: "module", ModuleID: "missing", Name: testNames("a", "a", "a")}},
		{"rename missing function", ThingModelEditInput{Op: "rename", Kind: "property", ModuleID: "device", Identifier: "missing", Name: testNames("a", "a", "a")}},
		{"add duplicate module", ThingModelEditInput{Op: "add", Kind: "module", ModuleID: "device", Name: testNames("a", "a", "a"), Instances: &thingmodel.Instances{Kind: thingmodel.InstanceSingle}}},
		{"add missing languages", ThingModelEditInput{Op: "add", Kind: "module", ModuleID: "bad_name", Name: map[string]string{"zh-CN": "缺语言"}, Instances: &thingmodel.Instances{Kind: thingmodel.InstanceSingle}}},
		{"add module missing instances", ThingModelEditInput{Op: "add", Kind: "module", ModuleID: "bad_inst", Name: testNames("a", "a", "a")}},
		{"add duplicate function", ThingModelEditInput{Op: "add", Kind: "property", ModuleID: "device", Identifier: "serial_number", Name: testNames("a", "a", "a"), DataType: "text", SourceMode: thingmodel.SourceModeDeviceOnly, ValueSource: thingmodel.ValueSourceDeviceReport}},
		{"add product_count without product param", ThingModelEditInput{Op: "add", Kind: "module", ModuleID: "bad_count", Name: testNames("a", "a", "a"), Instances: &thingmodel.Instances{Kind: thingmodel.InstanceProductCount, CountSource: strPtr("outputCount"), Min: intPtr(1)}}},
		{"add event bad ref", ThingModelEditInput{Op: "add", Kind: "event", ModuleID: "env_sensor", Identifier: "bad_ref", Name: testNames("a", "a", "a"), Type: "info", Params: []thingmodel.ParamRef{{Ref: "no_such_field", Required: true}}}},
	}
	for _, tc := range badCases {
		if _, err := svc.EditThingModel(ctx, product.ID, tc.in); errorCode(err) != CodeInvalidRequest {
			t.Fatalf("%s error = %v, want invalid_request", tc.name, err)
		}
	}
	if _, err := svc.EditThingModel(ctx, 999, ThingModelEditInput{Op: "rename", Kind: "module", ModuleID: "device", Name: testNames("a", "a", "a")}); errorCode(err) != CodeProductNotFound {
		t.Fatalf("missing product error = %v, want product_not_found", err)
	}
	if _, err := svc.ResetThingModel(ctx, 999); errorCode(err) != CodeProductNotFound {
		t.Fatalf("reset missing product error = %v, want product_not_found", err)
	}

	// 恢复标准模板：自定义项消失，标准项恢复原名且全为 standard。
	detail, err = svc.ResetThingModel(ctx, product.ID)
	if err != nil {
		t.Fatalf("ResetThingModel: %v", err)
	}
	if findModuleDetail(detail, "custom_sensor") != nil {
		t.Fatalf("custom module still present after reset: %+v", detail.Modules)
	}
	if findFunctionDetail(detail, "device", "service", "self_test") != nil || findFunctionDetail(detail, "env_sensor", "event", "overheat") != nil {
		t.Fatal("custom functions still present after reset")
	}
	if fn := findFunctionDetail(detail, "env_sensor", "telemetry", "temperature"); fn == nil || fn.Origin != thingmodel.OriginStandard || fn.Name["zh-CN"] != "温度" {
		t.Fatalf("standard telemetry after reset = %+v", fn)
	}
	if mod := findModuleDetail(detail, "device"); mod == nil || mod.Origin != thingmodel.OriginStandard || mod.Name["zh-CN"] != "设备通用模块" {
		t.Fatalf("standard module after reset = %+v", mod)
	}
	if _, err := svc.ReportTelemetry(ctx, dev.ID, []TelemetryInput{{
		ModuleInstance: "custom_sensor", Identifier: "voltage", Value: json.Number("12.5"),
	}}); errorCode(err) != CodeUnknownTelemetry {
		t.Fatalf("report custom telemetry after reset error = %v, want unknown_telemetry", err)
	}
}

func TestThingModelResetMatchesLegacySnapshotWithoutTemplateID(t *testing.T) {
	svc, store, _ := newTestServiceWithTS(t)
	ctx := context.Background()

	product, err := svc.CreateProduct(ctx, CreateProductInput{Code: "sensor-legacy", Name: "旧快照", TemplateID: "env_sensor"})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	raw := store.models[product.ID]
	snap, err := thingmodel.ParseSnapshot(raw)
	if err != nil {
		t.Fatalf("ParseSnapshot: %v", err)
	}
	snap.TemplateID = ""
	for i := range snap.Modules {
		snap.Modules[i].Origin = ""
		for _, list := range []*[]thingmodel.Function{&snap.Modules[i].Properties, &snap.Modules[i].Telemetry, &snap.Modules[i].Services, &snap.Modules[i].Events} {
			for j := range *list {
				(*list)[j].Origin = ""
			}
		}
	}
	legacy, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	store.models[product.ID] = legacy

	detail, err := svc.ResetThingModel(ctx, product.ID)
	if err != nil {
		t.Fatalf("ResetThingModel legacy: %v", err)
	}
	if fn := findFunctionDetail(detail, "env_sensor", "telemetry", "temperature"); fn == nil || fn.Origin != thingmodel.OriginStandard {
		t.Fatalf("reset legacy detail = %+v", fn)
	}
}

func intPtr(v int) *int       { return &v }
func strPtr(v string) *string { return &v }
