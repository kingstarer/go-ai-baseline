package thingmodel

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// ValidateProductParams 按模型 productParams 校验产品参数并补必填默认值。
// 返回可直接落 iot_product.params 的 Map；未知键、类型/范围/枚举/数组不合法或缺失必填项（无默认值）均返回错误。
func (r *Registry) ValidateProductParams(modelID string, input map[string]any) (map[string]any, error) {
	if _, ok := r.models[modelID]; !ok {
		return nil, fmt.Errorf("thing model %q not found", modelID)
	}
	if input == nil {
		return nil, errors.New("product params must not be empty")
	}
	defs := r.productParams[modelID]
	validated := make(map[string]any, len(defs))
	supplied := 0
	for _, def := range defs {
		raw, has := input[def.Key]
		var value any
		if has {
			supplied++
			value = raw
		} else if def.Required {
			if len(def.Default) == 0 || string(bytes.TrimSpace(def.Default)) == "null" {
				return nil, fmt.Errorf("missing required product param: %s", def.Key)
			}
			defaultValue, err := decodeJSONValue(def.Default)
			if err != nil {
				return nil, fmt.Errorf("invalid default for product param %s: %w", def.Key, err)
			}
			value = defaultValue
		}
		if value == nil {
			continue
		}
		if err := r.validateProductParamValue(def, value); err != nil {
			return nil, err
		}
		validated[def.Key] = value
	}
	if supplied != len(input) {
		known := make(map[string]bool, len(defs))
		for _, def := range defs {
			known[def.Key] = true
		}
		unknown := make([]string, 0)
		for key := range input {
			if !known[key] {
				unknown = append(unknown, key)
			}
		}
		sort.Strings(unknown)
		return nil, fmt.Errorf("unknown product param(s): %s", strings.Join(unknown, ", "))
	}
	return validated, nil
}

func decodeJSONValue(raw []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	return value, nil
}

func (r *Registry) validateProductParamValue(def ProductParamDef, value any) error {
	invalid := func() error {
		return fmt.Errorf("invalid product param %s=%v", def.Key, value)
	}
	specs := def.Specs
	switch def.DataType {
	case "int32":
		number, ok := asLong(value)
		if !ok || number < -1<<31 || number > 1<<31-1 {
			return invalid()
		}
		if specs != nil && ((specs.Min != nil && float64(number) < *specs.Min) || (specs.Max != nil && float64(number) > *specs.Max)) {
			return invalid()
		}
	case "int64":
		number, ok := asLong(value)
		if !ok {
			return invalid()
		}
		if specs != nil && ((specs.Min != nil && float64(number) < *specs.Min) || (specs.Max != nil && float64(number) > *specs.Max)) {
			return invalid()
		}
	case "float", "double":
		number, ok := asDouble(value)
		if !ok {
			return invalid()
		}
		if specs != nil && ((specs.Min != nil && number < *specs.Min) || (specs.Max != nil && number > *specs.Max)) {
			return invalid()
		}
	case "enum":
		number, ok := asLong(value)
		if !ok || specs == nil || specs.Ref == nil || !r.hasEnumOption(*specs.Ref, number) {
			return invalid()
		}
	case "bool":
		if _, ok := value.(bool); !ok {
			return invalid()
		}
	case "text":
		text, ok := value.(string)
		if !ok {
			return invalid()
		}
		length := utf8.RuneCountInString(text)
		if specs != nil && ((specs.MinLength != nil && length < *specs.MinLength) || (specs.MaxLength != nil && length > *specs.MaxLength)) {
			return invalid()
		}
	case "array":
		list, ok := value.([]any)
		if !ok {
			return invalid()
		}
		if specs != nil && specs.MinSize != nil && len(list) < *specs.MinSize {
			return invalid()
		}
		if specs != nil && specs.Item != nil && specs.Item.DataType == "text" {
			for _, item := range list {
				if _, ok := item.(string); !ok {
					return invalid()
				}
			}
		}
	default:
		return fmt.Errorf("unsupported product param dataType %q (param %s)", def.DataType, def.Key)
	}
	return nil
}

func (r *Registry) hasEnumOption(enumKey string, value int64) bool {
	for _, option := range r.enums[enumKey] {
		if int64(option.Value) == value {
			return true
		}
	}
	return false
}

// asLong 只接受整数数值（整数类型或整数值的 JSON 数字），不把浮点/字符串强转成整数。
func asLong(value any) (int64, bool) {
	switch v := value.(type) {
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case int:
		return int64(v), true
	case int8:
		return int64(v), true
	case int16:
		return int64(v), true
	case int32:
		return int64(v), true
	case int64:
		return v, true
	case uint:
		return int64(v), true
	case uint8:
		return int64(v), true
	case uint16:
		return int64(v), true
	case uint32:
		return int64(v), true
	case uint64:
		return int64(v), true
	default:
		return 0, false
	}
}

func asDouble(value any) (float64, bool) {
	switch v := value.(type) {
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	case float32:
		return float64(v), true
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int8:
		return float64(v), true
	case int16:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case uint:
		return float64(v), true
	case uint8:
		return float64(v), true
	case uint16:
		return float64(v), true
	case uint32:
		return float64(v), true
	case uint64:
		return float64(v), true
	default:
		return 0, false
	}
}
