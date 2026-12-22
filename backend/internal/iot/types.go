package iot

import (
	"encoding/json"
	"time"
)

// 设备生命周期状态取值（iot_device.lifecycle_state）。
const (
	LifecycleEnabled  int16 = 1
	LifecycleDisabled int16 = 2
)

// 历史查询边界与允许的降采样粒度。
const (
	MaxHistorySpan    = 31 * 24 * time.Hour
	RawHistoryMaxSpan = 24 * time.Hour
	MaxHistoryPoints  = 1000

	HistoryIntervalAuto = ""
	HistoryIntervalRaw  = "raw"
	HistoryInterval5m   = "5m"
	HistoryInterval1h   = "1h"
	HistoryInterval1d   = "1d"
)

// Product 对应 iot_product：一个产品绑定一个物模型，params 是模型 productParams 校验后的产品参数值。
type Product struct {
	ID          int64          `json:"id"`
	Code        string         `json:"code"`
	Name        string         `json:"name"`
	ModelID     string         `json:"modelId"`
	Description string         `json:"description"`
	Params      map[string]any `json:"params"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// Device 对应 iot_device：单父树，root_did 指向实际通讯根设备。
type Device struct {
	ID             int64     `json:"id"`
	ProductID      int64     `json:"productId"`
	ProductName    string    `json:"productName,omitempty"`
	ModelID        string    `json:"modelId,omitempty"`
	ParentID       *int64    `json:"parentId"`
	RootID         int64     `json:"rootId"`
	SN             string    `json:"sn"`
	Name           string    `json:"name"`
	LifecycleState int16     `json:"lifecycleState"`
	CreatedAt      time.Time `json:"createdAt"`
}

// TelemetryValue 是最新值表里的一行（值已解回具体类型）。
type TelemetryValue struct {
	ModuleInstance string    `json:"moduleInstance"`
	Identifier     string    `json:"identifier"`
	Value          any       `json:"value"`
	ObservedAt     time.Time `json:"observedAt"`
	ReceivedAt     time.Time `json:"receivedAt"`
}

// HistoryPoint 是历史查询返回的一个点：raw 带 value，聚合带 avg/min/max；t 为毫秒时间戳。
type HistoryPoint struct {
	T     int64    `json:"t"`
	Value any      `json:"value,omitempty"`
	Avg   *float64 `json:"avg,omitempty"`
	Min   *float64 `json:"min,omitempty"`
	Max   *float64 `json:"max,omitempty"`
}

// HistoryResult 是历史查询响应；interval 为实际生效的粒度（raw/5m/1h/1d）。
type HistoryResult struct {
	ModuleInstance string         `json:"moduleInstance"`
	Identifier     string         `json:"identifier"`
	DataType       string         `json:"dataType"`
	Unit           string         `json:"unit,omitempty"`
	Interval       string         `json:"interval"`
	Points         []HistoryPoint `json:"points"`
}

// HistoryQuery 是历史遥测查询条件：时间范围必填，Interval 为空时由服务层自动选择粒度。
type HistoryQuery struct {
	ModuleInstance string
	Identifier     string
	From           time.Time
	To             time.Time
	Interval       string
}

// HistoryPolicy 描述遥测项的历史写入策略，取值来自物模型 telemetry.history。
type HistoryPolicy struct {
	Mode     int           // 0 不写历史；1 值变化才写；2 按 Interval 节流
	Interval time.Duration // 仅 Mode=2 使用
}

// TelemetrySample 是待落库的遥测样本；按 dataType 只填一个值列。
type TelemetrySample struct {
	ModuleInstance string
	Identifier     string
	Bool           *bool
	Long           *int64
	Double         *float64
	Str            *string
	JSON           json.RawMessage
	ObservedAt     time.Time
	History        HistoryPolicy
}

// TelemetryHistoryRow 是业务事务提交后待写入时序库的一条历史记录。
type TelemetryHistoryRow struct {
	Did            int64
	ModuleInstance string
	Identifier     string
	Bool           *bool
	Long           *int64
	Double         *float64
	Str            *string
	JSON           json.RawMessage
	ObservedAt     time.Time
	History        HistoryPolicy
}
