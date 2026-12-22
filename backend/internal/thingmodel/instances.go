package thingmodel

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	countSourceRe = regexp.MustCompile(`^[a-z][a-zA-Z0-9]*$`)
	digitsOnlyRe  = regexp.MustCompile(`^-?[0-9]{1,10}$`)
)

func supportsCount(key *string) bool {
	return key != nil && countSourceRe.MatchString(*key)
}

// ModuleOf 返回实例地址的模块段：module 或 module:N 的「:」之前部分。
func ModuleOf(instance string) string {
	if i := strings.IndexByte(instance, ':'); i >= 0 {
		return instance[:i]
	}
	return instance
}

// Expand 按实例规则展开模块实例名：SINGLE → [module]；PRODUCT_COUNT → [module:1 .. module:N]。
// 产品参数缺省时按规则 min；非整数或越界（小于 min / 大于 max）视为 0（不展开）。
func Expand(module string, rule *Instances, params map[string]any) []string {
	if rule == nil {
		return nil
	}
	switch rule.Kind {
	case InstanceSingle:
		return []string{module}
	case InstanceProductCount:
		n := instanceCount(rule, params)
		if n <= 0 {
			return []string{}
		}
		out := make([]string, 0, n)
		for i := 1; i <= n; i++ {
			out = append(out, module+":"+strconv.Itoa(i))
		}
		return out
	default:
		return nil
	}
}

// Contains 判断实例地址是否属于该模块规则下的合法实例。
func Contains(module string, rule *Instances, params map[string]any, instance string) bool {
	if rule == nil || ModuleOf(instance) != module {
		return false
	}
	switch rule.Kind {
	case InstanceSingle:
		return instance == module
	case InstanceProductCount:
		if len(instance) <= len(module)+1 {
			return false
		}
		suffix := instance[len(module)+1:]
		index, ok := parseInstanceIndex(suffix)
		if !ok {
			return false
		}
		n := instanceCount(rule, params)
		return index >= 1 && index <= n && strconv.Itoa(index) == suffix
	default:
		return false
	}
}

// InstanceCount 返回规则与产品参数下的生效实例数（供展示与校验）。
func InstanceCount(rule *Instances, params map[string]any) int {
	return instanceCount(rule, params)
}

// instanceCount 产品参数缺省时按规则 min；非整数或越界按 0 处理。
func instanceCount(rule *Instances, params map[string]any) int {
	if rule == nil || rule.CountSource == nil {
		return 0
	}
	var configured any
	present := false
	if params != nil {
		configured, present = params[*rule.CountSource]
	}
	if !present || configured == nil {
		if rule.Min == nil {
			return 0
		}
		return *rule.Min
	}
	value, ok := toInt(configured)
	if !ok {
		return 0
	}
	if rule.Min != nil && value < *rule.Min {
		return 0
	}
	if rule.Max != nil && value > *rule.Max {
		return 0
	}
	return value
}

func parseInstanceIndex(suffix string) (int, bool) {
	if !digitsOnlyRe.MatchString(suffix) {
		return 0, false
	}
	parsed, err := strconv.ParseInt(suffix, 10, 64)
	if err != nil || parsed < math.MinInt32 || parsed > math.MaxInt32 {
		return 0, false
	}
	return int(parsed), true
}

// toInt 把产品参数值转成整数：整数类型、整数值的 JSON 数字或数字字符串；否则返回 false。
func toInt(value any) (int, bool) {
	switch v := value.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return int32Range(i)
		}
		f, err := v.Float64()
		if err != nil {
			return 0, false
		}
		return floatToInt(f)
	case float64:
		return floatToInt(v)
	case float32:
		return floatToInt(float64(v))
	case int:
		return int32Range(int64(v))
	case int8:
		return int32Range(int64(v))
	case int16:
		return int32Range(int64(v))
	case int32:
		return int32Range(int64(v))
	case int64:
		return int32Range(v)
	case uint:
		return int32Range(int64(v))
	case uint8:
		return int32Range(int64(v))
	case uint16:
		return int32Range(int64(v))
	case uint32:
		return int32Range(int64(v))
	case uint64:
		if v > math.MaxInt32 {
			return 0, false
		}
		return int(v), true
	case string:
		trimmed := strings.TrimSpace(v)
		if !digitsOnlyRe.MatchString(trimmed) {
			return 0, false
		}
		parsed, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil {
			return 0, false
		}
		return int32Range(parsed)
	default:
		return 0, false
	}
}

func floatToInt(f float64) (int, bool) {
	if f != math.Trunc(f) || f < math.MinInt32 || f > math.MaxInt32 {
		return 0, false
	}
	return int(f), true
}

func int32Range(v int64) (int, bool) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, false
	}
	return int(v), true
}
