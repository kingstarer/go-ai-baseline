package thingmodel

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestValidateTelemetryValue(t *testing.T) {
	reg, err := LoadEmbedded()
	if err != nil {
		t.Fatalf("LoadEmbedded: %v", err)
	}
	minZero, maxHundred := 0.0, 100.0
	minOne, maxThree := 1, 3
	minSizeOne := 1
	specs := func(s *Specs) *Specs { return s }

	cases := []struct {
		name     string
		dataType string
		specs    *Specs
		value    any
		ok       bool
	}{
		{"bool", "bool", nil, true, true},
		{"bool wrong", "bool", nil, "true", false},
		{"int32 min", "int32", specs(&Specs{Min: &minZero, Max: &maxHundred}), json.Number("0"), true},
		{"int32 max", "int32", specs(&Specs{Min: &minZero, Max: &maxHundred}), json.Number("100"), true},
		{"int32 over range", "int32", specs(&Specs{Min: &minZero, Max: &maxHundred}), json.Number("101"), false},
		{"int32 under range", "int32", specs(&Specs{Min: &minZero, Max: &maxHundred}), json.Number("-1"), false},
		{"int32 natural overflow", "int32", nil, json.Number("2147483648"), false},
		{"int32 fractional", "int32", nil, json.Number("1.5"), false},
		{"int64", "int64", nil, json.Number("-9007199254740993"), true},
		{"int64 fractional", "int64", nil, json.Number("1.5"), false},
		{"date millis", "date", nil, json.Number("1766365200000"), true},
		{"date string", "date", nil, "2026-12-22", false},
		{"enum hit", "enum", specs(&Specs{Ref: strptr("screen_state")}), json.Number("2"), true},
		{"enum miss", "enum", specs(&Specs{Ref: strptr("screen_state")}), json.Number("3"), false},
		{"enum no ref", "enum", nil, json.Number("1"), false},
		{"float", "float", specs(&Specs{Min: &minZero, Max: &maxHundred}), json.Number("23.5"), true},
		{"float over range", "double", specs(&Specs{Min: &minZero, Max: &maxHundred}), json.Number("100.1"), false},
		{"float nan", "double", nil, math.NaN(), false},
		{"float inf", "float", nil, math.Inf(1), false},
		{"text", "text", specs(&Specs{MinLength: &minOne, MaxLength: &maxThree}), "abc", true},
		{"text too short", "text", specs(&Specs{MinLength: &minOne}), "", false},
		{"text too long", "text", specs(&Specs{MaxLength: &maxThree}), "abcd", false},
		{"text column width", "text", nil, strings.Repeat("字", 1025), false},
		{"struct", "struct", nil, map[string]any{"a": 1}, true},
		{"struct wrong", "struct", nil, []any{1}, false},
		{"array", "array", specs(&Specs{MinSize: &minSizeOne, Item: &ItemSpec{DataType: "text"}}), []any{"mp4"}, true},
		{"array min size", "array", specs(&Specs{MinSize: &minSizeOne, Item: &ItemSpec{DataType: "text"}}), []any{}, false},
		{"array item wrong", "array", specs(&Specs{Item: &ItemSpec{DataType: "text"}}), []any{json.Number("1")}, false},
		{"array of array", "array", specs(&Specs{Item: &ItemSpec{DataType: "array"}}), []any{[]any{}}, true},
		{"array of array wrong", "array", specs(&Specs{Item: &ItemSpec{DataType: "array"}}), []any{"x"}, false},
		{"array of struct", "array", specs(&Specs{Item: &ItemSpec{DataType: "struct"}}), []any{map[string]any{}}, true},
		{"array of enum", "array", specs(&Specs{Item: &ItemSpec{DataType: "enum"}}), []any{json.Number("1")}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fn := &Function{Identifier: "x", DataType: tc.dataType, Specs: tc.specs}
			err := reg.ValidateTelemetryValue(fn, tc.value)
			if tc.ok && err != nil {
				t.Fatalf("ValidateTelemetryValue(%v) error = %v, want nil", tc.value, err)
			}
			if !tc.ok && err == nil {
				t.Fatalf("ValidateTelemetryValue(%v) = nil, want error", tc.value)
			}
		})
	}
}

func strptr(s string) *string { return &s }
