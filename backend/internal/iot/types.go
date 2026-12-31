package iot

import (
	"encoding/json"
	"time"

	"go-ai-baseline/internal/access"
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
	TenantID    int64          `json:"tenantId,omitempty"`
	Code        string         `json:"code"`
	AdapterCode string         `json:"adapterCode"`
	Name        string         `json:"name"`
	ModelID     string         `json:"modelId"`
	Description string         `json:"description"`
	Params      map[string]any `json:"params"`
	Creator     string         `json:"creator,omitempty"`
	Updater     string         `json:"updater,omitempty"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// Device 对应 iot_device：单父树，root_did 指向实际通讯根设备。
type Device struct {
	ID             int64     `json:"id"`
	TenantID       int64     `json:"tenantId,omitempty"`
	ProductID      int64     `json:"productId"`
	ProductName    string    `json:"productName,omitempty"`
	ModelID        string    `json:"modelId,omitempty"`
	ParentID       *int64    `json:"parentId"`
	RootID         int64     `json:"rootId"`
	SN             string    `json:"sn"`
	Name           string    `json:"name"`
	LifecycleState int16     `json:"lifecycleState"`
	AdapterCode    string    `json:"adapterCode"`
	Online         *bool     `json:"online"`
	Creator        string    `json:"creator,omitempty"`
	Updater        string    `json:"updater,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

// TelemetryValue 是最新值表里的一行（值已解回具体类型），带来源与上报主体。
type TelemetryValue struct {
	Category       string    `json:"category"`
	ModuleInstance string    `json:"moduleInstance"`
	Identifier     string    `json:"identifier"`
	Value          any       `json:"value"`
	ObservedAt     time.Time `json:"observedAt"`
	ReceivedAt     time.Time `json:"receivedAt"`
	Source         int16     `json:"source"`
	Reporter       int16     `json:"reporter"`
}

// HistoryPoint 是历史查询返回的一个点：raw 带 value，聚合带 avg/min/max；t 为毫秒时间戳。
type HistoryPoint struct {
	Source     int16      `json:"source,omitempty"`
	Reporter   int16      `json:"reporter,omitempty"`
	ReceivedAt *time.Time `json:"receivedAt,omitempty"`
	T          int64      `json:"t"`
	Value      any        `json:"value,omitempty"`
	Avg        *float64   `json:"avg,omitempty"`
	Min        *float64   `json:"min,omitempty"`
	Max        *float64   `json:"max,omitempty"`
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

// TypedValue 是五值列分派后的落库形态（bool/long/double/str/json 只有一个非空）。
type TypedValue struct {
	Bool   *bool
	Long   *int64
	Double *float64
	Str    *string
	JSON   json.RawMessage
}

// TelemetrySample 是待落库的遥测样本；按 dataType 只填一个值列。
type TelemetrySample struct {
	Category       string
	ReceivedAt     time.Time
	AppliedVersion *int
	OnlineEvent    *DeviceEvent
	ModuleInstance string
	Identifier     string
	Bool           *bool
	Long           *int64
	Double         *float64
	Str            *string
	JSON           json.RawMessage
	ObservedAt     time.Time
	History        HistoryPolicy
	Source         int16
	Reporter       int16
}

// TelemetryHistoryRow 是业务事务提交后待写入时序库的一条历史记录。
type TelemetryHistoryRow struct {
	TenantID       int64
	Did            int64
	ModuleInstance string
	Identifier     string
	Bool           *bool
	Long           *int64
	Double         *float64
	Str            *string
	JSON           json.RawMessage
	ObservedAt     time.Time
	ReceivedAt     time.Time
	Source         int16
	Reporter       int16
	History        HistoryPolicy
}

// DesiredValue 是 iot_device_desired 的一行（值已解回具体类型）。
type DesiredValue struct {
	ID             int64      `json:"id,omitempty"`
	Did            int64      `json:"did"`
	ModuleInstance string     `json:"moduleInstance"`
	Identifier     string     `json:"identifier"`
	Value          any        `json:"value"`
	DesiredVersion int        `json:"desiredVersion"`
	SyncState      int16      `json:"syncState"`
	SyncedAt       *time.Time `json:"syncedAt,omitempty"`
	SyncReason     string     `json:"syncReason"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// ServiceCall 是服务调用记录（iot_service_call）。
type ServiceCall struct {
	AdapterCode    string             `json:"adapterCode"`
	CorrelationID  string             `json:"correlationId,omitempty"`
	TimedOutAt     *time.Time         `json:"timedOutAt,omitempty"`
	SentAt         *time.Time         `json:"sentAt,omitempty"`
	Diagnostic     *access.Diagnostic `json:"diagnostic,omitempty"`
	RefreshAllowed bool               `json:"refreshAllowed"`
	outputModel    []byte
	ID             int64          `json:"id"`
	TenantID       int64          `json:"tenantId,omitempty"`
	RequestNo      string         `json:"requestNo"`
	Did            int64          `json:"did"`
	RootDid        int64          `json:"rootDid"`
	ModuleInstance string         `json:"moduleInstance"`
	Identifier     string         `json:"identifier"`
	CallType       string         `json:"callType"`
	Input          map[string]any `json:"input"`
	Status         string         `json:"status"`
	Result         map[string]any `json:"result,omitempty"`
	ErrorCode      string         `json:"errorCode,omitempty"`
	ErrorMessage   string         `json:"errorMessage,omitempty"`
	TimeoutMs      int            `json:"timeoutMs"`
	StartedAt      time.Time      `json:"startedAt"`
	FinishedAt     *time.Time     `json:"finishedAt,omitempty"`
	Creator        string         `json:"creator,omitempty"`
	Updater        string         `json:"updater,omitempty"`
	UpdatedAt      time.Time      `json:"updatedAt"`
	CreatedAt      time.Time      `json:"createdAt"`
}

// AttributeValue 是设备属性/遥测面板的一项：按 valueSource 或最新值取值。
type AttributeValue struct {
	AccessMode             string            `json:"accessMode,omitempty"`
	ReceivedAt             *time.Time        `json:"receivedAt,omitempty"`
	ModuleInstance         string            `json:"moduleInstance"`
	Module                 string            `json:"module"`
	Identifier             string            `json:"identifier"`
	Category               string            `json:"category"`
	DataType               string            `json:"dataType"`
	Unit                   string            `json:"unit,omitempty"`
	Name                   map[string]string `json:"name"`
	Value                  any               `json:"value"`
	ObservedAt             *time.Time        `json:"observedAt,omitempty"`
	Source                 int16             `json:"source"`
	Reporter               int16             `json:"reporter"`
	ValueSource            string            `json:"valueSource,omitempty"`
	HistoryMode            *int              `json:"historyMode,omitempty"`
	HistoryIntervalSeconds *int              `json:"historyIntervalSeconds,omitempty"`
}

// DeviceEvent 是 iot_device_event 的一行（业务库）。
type DeviceEvent struct {
	Key            string         `json:"-"`
	Source         int16          `json:"source"`
	Reporter       int16          `json:"reporter"`
	ReceivedAt     time.Time      `json:"receivedAt"`
	ID             int64          `json:"id"`
	TenantID       int64          `json:"tenantId,omitempty"`
	Did            int64          `json:"did"`
	ModuleInstance string         `json:"moduleInstance"`
	Identifier     string         `json:"identifier"`
	EventType      string         `json:"eventType"`
	Params         map[string]any `json:"params"`
	ObservedAt     time.Time      `json:"observedAt"`
	CreateTime     time.Time      `json:"createTime"`
}

// EventQuery 是事件查询条件；模块实例与标识符可选。
type EventQuery struct {
	From           time.Time
	To             time.Time
	ModuleInstance string
	Identifier     string
}
