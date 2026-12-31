package iot

import (
	"context"
	"time"

	"go-ai-baseline/internal/access"
)

// BusinessStore 是业务库的持久化抽象（产品、设备、最新值），PostgreSQL 实现见 PostgresStore。
// SaveSamples 在业务事务内刷新最新值，并返回事务提交后待写时序库的历史候选行。
// 租户与操作人由 context 中的 Principal 决定（见 TenantIDFromContext / actorFromContext）。
type BusinessStore interface {
	ListProducts(ctx context.Context) ([]Product, error)
	CreateProduct(ctx context.Context, p Product, modelDefinition []byte) (Product, error)
	GetProduct(ctx context.Context, id int64) (Product, error)
	UpdateProduct(ctx context.Context, id int64, name, description string, params map[string]any) (Product, error)
	GetProductModel(ctx context.Context, productID int64) ([]byte, error)
	ObservedTelemetryKeys(ctx context.Context, productID int64) (map[string]bool, error)
	UpdateProductModel(ctx context.Context, productID int64, definition []byte) error
	DeleteProduct(ctx context.Context, id int64) error

	ListDevices(ctx context.Context) ([]Device, error)
	CreateDevice(ctx context.Context, d Device) (Device, error)
	GetDevice(ctx context.Context, id int64) (Device, error)
	UpdateDevice(ctx context.Context, id int64, name string, lifecycleState int16) (Device, error)
	DeleteDevice(ctx context.Context, id int64) error

	ListLatestTelemetry(ctx context.Context, did int64) ([]TelemetryValue, error)
	SaveSamples(ctx context.Context, did int64, samples []TelemetrySample) ([]TelemetryHistoryRow, error)
}

// TimeseriesStore 是时序库的持久化抽象（遥测历史追加与查询），PostgreSQL 实现见 TimeseriesPG。
// 历史查询的时间条件由实现按 q.From/q.To 生成 SQL 字面量，以便 TimescaleDB 规划期裁块。
type TimeseriesStore interface {
	AppendHistory(ctx context.Context, rows []TelemetryHistoryRow) error
	QueryHistory(ctx context.Context, did int64, q HistoryQuery, dataType string) ([]HistoryPoint, error)
}

// RuntimeStore extends device storage with reports, desired state, and calls.
type RuntimeStore interface {
	ListReported(ctx context.Context, did int64) ([]TelemetryValue, error)
	SaveReport(ctx context.Context, target access.Target, samples []TelemetrySample, events []DeviceEvent, syncFailures []syncFailure) (int, []TelemetryHistoryRow, error)
	ListDesired(ctx context.Context, did int64) ([]DesiredValue, error)
	UpsertDesired(ctx context.Context, did int64, point access.Point, value any, expectedVersion int) (DesiredValue, error)
	QueryEvents(ctx context.Context, did int64, q EventQuery) ([]DeviceEvent, error)
	FindCall(ctx context.Context, requestNo string) (ServiceCall, error)
	CreateCall(ctx context.Context, call ServiceCall) (ServiceCall, bool, error)
	MarkCallUnavailable(ctx context.Context, did, id int64) (ServiceCall, error)
	MarkCallSent(ctx context.Context, did, id int64) (ServiceCall, error)
	RecordReceipt(ctx context.Context, call ServiceCall, receipt access.Receipt, diag access.Diagnostic, at time.Time) (ServiceCall, error)
	GetCall(ctx context.Context, did, id int64) (ServiceCall, error)
	ListServiceCalls(ctx context.Context, did int64, limit int) ([]ServiceCall, error)
}
