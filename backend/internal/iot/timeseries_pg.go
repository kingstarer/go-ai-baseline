package iot

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TimeseriesPG 是 TimeseriesStore 的 PostgreSQL/TimescaleDB 实现（时序库）。
type TimeseriesPG struct {
	pool *pgxpool.Pool
}

func NewTimeseriesPG(pool *pgxpool.Pool) *TimeseriesPG {
	return &TimeseriesPG{pool: pool}
}

// AppendHistory 批量追加遥测历史到超表。
func (s *TimeseriesPG) AppendHistory(ctx context.Context, rows []TelemetryHistoryRow) error {
	if len(rows) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, r := range rows {
		var jsonArg any
		if len(r.JSON) > 0 {
			jsonArg = string(r.JSON)
		}
		batch.Queue(`
			INSERT INTO iot_telemetry_history
				(did, module_instance, identifier, bool_val, long_val, double_val, str_val, json_val, observed_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			r.Did, r.ModuleInstance, r.Identifier,
			r.Bool, r.Long, r.Double, r.Str, jsonArg, r.ObservedAt.UTC())
	}
	results := s.pool.SendBatch(ctx, batch)
	defer results.Close()
	for range rows {
		if _, err := results.Exec(); err != nil {
			return fmt.Errorf("append telemetry history: %w", err)
		}
	}
	return nil
}

// QueryHistory 按设备、遥测项与时间范围查询历史；时间条件写成 SQL 字面量供 TimescaleDB 规划期裁块。
func (s *TimeseriesPG) QueryHistory(ctx context.Context, did int64, q HistoryQuery, dataType string) ([]HistoryPoint, error) {
	fromLit := sqlTimestampLiteral(q.From)
	toLit := sqlTimestampLiteral(q.To)
	if q.Interval == HistoryIntervalRaw {
		return s.queryRaw(ctx, did, q, fromLit, toLit)
	}
	return s.queryAggregate(ctx, did, q, dataType, fromLit, toLit)
}

func (s *TimeseriesPG) queryRaw(ctx context.Context, did int64, q HistoryQuery, fromLit, toLit string) ([]HistoryPoint, error) {
	query := fmt.Sprintf(`
		SELECT bool_val, long_val, double_val, str_val, json_val, observed_at
		FROM iot_telemetry_history
		WHERE did = $1 AND module_instance = $2 AND identifier = $3
		  AND observed_at BETWEEN %s AND %s
		ORDER BY observed_at ASC, id ASC
		LIMIT %d`, fromLit, toLit, MaxHistoryPoints+1)
	rows, err := s.pool.Query(ctx, query, did, q.ModuleInstance, q.Identifier)
	if err != nil {
		return nil, fmt.Errorf("query telemetry history: %w", err)
	}
	defer rows.Close()

	points := make([]HistoryPoint, 0)
	for rows.Next() {
		var (
			b   *bool
			l   *int64
			d   *float64
			str *string
			raw []byte
			at  time.Time
		)
		if err := rows.Scan(&b, &l, &d, &str, &raw, &at); err != nil {
			return nil, fmt.Errorf("scan telemetry history: %w", err)
		}
		points = append(points, HistoryPoint{
			T:     at.UTC().UnixMilli(),
			Value: decodeTelemetryValue(b, l, d, str, raw),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate telemetry history: %w", err)
	}
	if len(points) > MaxHistoryPoints {
		return nil, newError(CodeInvalidRequest, "history points exceed %d; use a coarser interval", MaxHistoryPoints)
	}
	return points, nil
}

func (s *TimeseriesPG) queryAggregate(ctx context.Context, did int64, q HistoryQuery, dataType, fromLit, toLit string) ([]HistoryPoint, error) {
	bucket, ok := historyBucketSQL(q.Interval)
	if !ok {
		return nil, newError(CodeInvalidRequest, "unsupported interval %q", q.Interval)
	}
	valueExpr, ok := aggregateValueExpr(dataType)
	if !ok {
		return nil, newError(CodeInvalidRequest, "dataType %s does not support aggregation", dataType)
	}
	query := fmt.Sprintf(`
		SELECT time_bucket(%s, observed_at, TIMESTAMP '%s') AS bucket,
		       avg(%s), min(%s), max(%s)
		FROM iot_telemetry_history
		WHERE did = $1 AND module_instance = $2 AND identifier = $3
		  AND observed_at BETWEEN %s AND %s
		GROUP BY bucket
		ORDER BY bucket ASC`, bucket, utcBucketOrigin, valueExpr, valueExpr, valueExpr, fromLit, toLit)
	rows, err := s.pool.Query(ctx, query, did, q.ModuleInstance, q.Identifier)
	if err != nil {
		return nil, fmt.Errorf("query telemetry history aggregate: %w", err)
	}
	defer rows.Close()

	points := make([]HistoryPoint, 0)
	for rows.Next() {
		var (
			at          time.Time
			avg, mn, mx *float64
		)
		if err := rows.Scan(&at, &avg, &mn, &mx); err != nil {
			return nil, fmt.Errorf("scan telemetry history aggregate: %w", err)
		}
		points = append(points, HistoryPoint{
			T:   at.UTC().UnixMilli(),
			Avg: avg,
			Min: mn,
			Max: mx,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate telemetry history aggregate: %w", err)
	}
	return points, nil
}

// sqlTimestampLiteral 把已解析时间格式化为无时区时间字面量（统一 UTC 墙钟，微秒精度）。
func sqlTimestampLiteral(t time.Time) string {
	return "TIMESTAMP '" + t.UTC().Format("2006-01-02 15:04:05.000000") + "'"
}

// utcBucketOrigin 让按天/小时的聚合桶对齐 UTC 整点。
const utcBucketOrigin = "2000-01-01 00:00:00.000000"

func historyBucketSQL(interval string) (string, bool) {
	switch interval {
	case HistoryInterval5m:
		return "INTERVAL '5 minutes'", true
	case HistoryInterval1h:
		return "INTERVAL '1 hour'", true
	case HistoryInterval1d:
		return "INTERVAL '1 day'", true
	default:
		return "", false
	}
}

func aggregateValueExpr(dataType string) (string, bool) {
	switch dataType {
	case "int32", "int64":
		return "long_val::double precision", true
	case "float", "double":
		return "double_val", true
	default:
		return "", false
	}
}
