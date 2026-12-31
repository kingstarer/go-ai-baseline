package thingmodel

import (
	"fmt"
	"math"
	"unicode/utf8"
)

// maxTextRunes 与遥测值列/最新值列 VARCHAR(1024) 对齐。
const maxTextRunes = 1024

// ValidateTelemetryValue 按遥测定义的类型与 specs 校验上报值：
// 整数类型拒绝小数截断，enum 必须命中枚举，浮点必须有限数，text 满足长度且不超过列宽，
// struct 必须是对象，array 满足 minSize 且按 item 逐项校验。
func (r *Registry) ValidateTelemetryValue(fn *Function, value any) error {
	if fn == nil {
		return fmt.Errorf("missing telemetry definition")
	}
	return r.validateValue(fn.DataType, fn.Specs, value)
}

// ValidateFieldValue 按全局字段定义（类型、specs、枚举）校验服务入参或事件参数值。
func (r *Registry) ValidateFieldValue(fieldKey string, value any) error {
	field, ok := r.fields[fieldKey]
	if !ok {
		return fmt.Errorf("field %q is not declared", fieldKey)
	}
	return r.validateValue(field.DataType, field.Specs, value)
}

func (r *Registry) validateValue(dataType string, specs *Specs, value any) error {
	switch dataType {
	case "bool":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("must be bool")
		}
	case "int32":
		number, ok := asLong(value)
		if !ok || number < -1<<31 || number > 1<<31-1 || !inLongSpecs(number, specs) {
			return fmt.Errorf("must be int32 within range")
		}
	case "int64", "date":
		number, ok := asLong(value)
		if !ok || !inLongSpecs(number, specs) {
			return fmt.Errorf("must be %s integer", dataType)
		}
	case "enum":
		number, ok := asLong(value)
		if !ok || specs == nil || specs.Ref == nil || !r.hasEnumOption(*specs.Ref, number) {
			return fmt.Errorf("must be a declared enum value")
		}
	case "float", "double":
		number, ok := asDouble(value)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return fmt.Errorf("must be a finite %s", dataType)
		}
		if specs != nil && ((specs.Min != nil && number < *specs.Min) || (specs.Max != nil && number > *specs.Max)) {
			return fmt.Errorf("must be within range")
		}
	case "text":
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("must be text")
		}
		length := utf8.RuneCountInString(text)
		if length > maxTextRunes {
			return fmt.Errorf("must be at most %d characters", maxTextRunes)
		}
		if specs != nil && ((specs.MinLength != nil && length < *specs.MinLength) || (specs.MaxLength != nil && length > *specs.MaxLength)) {
			return fmt.Errorf("must satisfy text length")
		}
	case "struct":
		if _, ok := value.(map[string]any); !ok {
			return fmt.Errorf("must be an object")
		}
	case "array":
		list, ok := value.([]any)
		if !ok {
			return fmt.Errorf("must be an array")
		}
		if specs != nil && specs.MinSize != nil && len(list) < *specs.MinSize {
			return fmt.Errorf("must have at least %d items", *specs.MinSize)
		}
		if specs != nil && specs.Item != nil {
			itemType := specs.Item.DataType
			if itemType == "" && specs.Item.StructRef != nil {
				itemType = "struct"
			}
			for i, item := range list {
				if err := validateItemValue(itemType, item); err != nil {
					return fmt.Errorf("item[%d] %v", i, err)
				}
			}
		}
	default:
		return fmt.Errorf("unsupported dataType %q", dataType)
	}
	return nil
}

func inLongSpecs(number int64, specs *Specs) bool {
	if specs == nil {
		return true
	}
	if specs.Min != nil && float64(number) < *specs.Min {
		return false
	}
	if specs.Max != nil && float64(number) > *specs.Max {
		return false
	}
	return true
}

// validateItemValue 校验数组元素：元素没有自己的 specs，只按 item.dataType 校验类型与自然范围。
func validateItemValue(itemType string, value any) error {
	switch itemType {
	case "bool":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("must be bool")
		}
	case "int32":
		number, ok := asLong(value)
		if !ok || number < -1<<31 || number > 1<<31-1 {
			return fmt.Errorf("must be int32")
		}
	case "int64", "date":
		if _, ok := asLong(value); !ok {
			return fmt.Errorf("must be %s integer", itemType)
		}
	case "enum":
		if _, ok := asLong(value); !ok {
			return fmt.Errorf("must be enum integer")
		}
	case "float", "double":
		number, ok := asDouble(value)
		if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
			return fmt.Errorf("must be a finite %s", itemType)
		}
	case "text":
		if _, ok := value.(string); !ok {
			return fmt.Errorf("must be text")
		}
	case "struct":
		if _, ok := value.(map[string]any); !ok {
			return fmt.Errorf("must be an object")
		}
	case "array":
		if _, ok := value.([]any); !ok {
			return fmt.Errorf("must be an array")
		}
	default:
		return fmt.Errorf("unsupported item dataType %q", itemType)
	}
	return nil
}
