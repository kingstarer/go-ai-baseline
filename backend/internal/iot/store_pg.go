package iot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-ai-baseline/internal/thingmodel"
)

// PostgresStore 是 BusinessStore 的 PostgreSQL 实现（业务库）。
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

const productColumns = `id, code, name, model_id, description, params, created_at`

const deviceSelect = `
SELECT d.id, d.product_id, p.name, p.model_id, d.parent_did, d.root_did,
       d.sn, d.name, d.lifecycle_state, d.created_at
FROM iot_device d
JOIN iot_product p ON p.id = d.product_id`

func mapPGError(err error, conflictMsg string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return newError(CodeConflict, "%s", conflictMsg)
	}
	return err
}

// mapPGFKViolation 把外键约束失败（23503）翻译为 conflict：目标仍被其它记录引用。
func mapPGFKViolation(err error, conflictMsg string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return newError(CodeConflict, "%s", conflictMsg)
	}
	return err
}

// ---- 产品 ----

func (s *PostgresStore) ListProducts(ctx context.Context) ([]Product, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+productColumns+` FROM iot_product ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	products := make([]Product, 0)
	for rows.Next() {
		var p Product
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.ModelID, &p.Description, &p.Params, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		if p.Params == nil {
			p.Params = map[string]any{}
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return products, nil
}

func (s *PostgresStore) CreateProduct(ctx context.Context, p Product, modelDefinition []byte) (Product, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin create product: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	paramsRaw, err := marshalParams(p.Params)
	if err != nil {
		return Product{}, err
	}
	err = tx.QueryRow(ctx,
		`INSERT INTO iot_product (code, name, model_id, description, params)
		 VALUES ($1, $2, $3, $4, $5)
		 RETURNING `+productColumns,
		p.Code, p.Name, p.ModelID, p.Description, paramsRaw,
	).Scan(&p.ID, &p.Code, &p.Name, &p.ModelID, &p.Description, &p.Params, &p.CreatedAt)
	if err != nil {
		return Product{}, mapPGError(err, "product code already exists")
	}
	if p.Params == nil {
		p.Params = map[string]any{}
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO iot_thing_model (product_id, model_id, definition) VALUES ($1, $2, $3)`,
		p.ID, p.ModelID, string(modelDefinition),
	); err != nil {
		return Product{}, mapPGError(err, "thing model already exists")
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit create product: %w", err)
	}
	return p, nil
}

func (s *PostgresStore) GetProductModel(ctx context.Context, productID int64) ([]byte, error) {
	var definition []byte
	err := s.pool.QueryRow(ctx,
		`SELECT definition FROM iot_thing_model WHERE product_id = $1`, productID,
	).Scan(&definition)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, newError(CodeModelNotFound, "thing model for product %d not found", productID)
	}
	if err != nil {
		return nil, fmt.Errorf("get product model: %w", err)
	}
	return definition, nil
}

func (s *PostgresStore) UpdateProductModel(ctx context.Context, productID int64, definition []byte) error {
	tag, err := s.pool.Exec(ctx, `
		UPDATE iot_thing_model
		SET definition = $2, updated_at = now()
		WHERE product_id = $1`, productID, string(definition))
	if err != nil {
		return fmt.Errorf("update product model: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return newError(CodeModelNotFound, "thing model for product %d not found", productID)
	}
	return nil
}

func (s *PostgresStore) GetProduct(ctx context.Context, id int64) (Product, error) {
	var p Product
	err := s.pool.QueryRow(ctx,
		`SELECT `+productColumns+` FROM iot_product WHERE id = $1`, id,
	).Scan(&p.ID, &p.Code, &p.Name, &p.ModelID, &p.Description, &p.Params, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, newError(CodeProductNotFound, "product %d not found", id)
	}
	if err != nil {
		return Product{}, fmt.Errorf("get product: %w", err)
	}
	if p.Params == nil {
		p.Params = map[string]any{}
	}
	return p, nil
}

func (s *PostgresStore) UpdateProduct(ctx context.Context, id int64, name, description string, params map[string]any) (Product, error) {
	paramsRaw, err := marshalParams(params)
	if err != nil {
		return Product{}, err
	}
	var p Product
	err = s.pool.QueryRow(ctx, `
		UPDATE iot_product
		SET name = $2, description = $3, params = $4, updated_at = now()
		WHERE id = $1
		RETURNING `+productColumns,
		id, name, description, paramsRaw,
	).Scan(&p.ID, &p.Code, &p.Name, &p.ModelID, &p.Description, &p.Params, &p.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, newError(CodeProductNotFound, "product %d not found", id)
	}
	if err != nil {
		return Product{}, fmt.Errorf("update product: %w", err)
	}
	if p.Params == nil {
		p.Params = map[string]any{}
	}
	return p, nil
}

func marshalParams(params map[string]any) ([]byte, error) {
	if params == nil {
		params = map[string]any{}
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("marshal product params: %w", err)
	}
	return raw, nil
}

func (s *PostgresStore) DeleteProduct(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM iot_product WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete product: %w", mapPGFKViolation(err, "product still has devices"))
	}
	if tag.RowsAffected() == 0 {
		return newError(CodeProductNotFound, "product %d not found", id)
	}
	return nil
}

// ---- 设备 ----

func (s *PostgresStore) ListDevices(ctx context.Context) ([]Device, error) {
	rows, err := s.pool.Query(ctx, deviceSelect+` ORDER BY d.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()

	devices := make([]Device, 0)
	for rows.Next() {
		var d Device
		if err := rows.Scan(&d.ID, &d.ProductID, &d.ProductName, &d.ModelID,
			&d.ParentID, &d.RootID, &d.SN, &d.Name, &d.LifecycleState, &d.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate devices: %w", err)
	}
	return devices, nil
}

func (s *PostgresStore) CreateDevice(ctx context.Context, d Device) (Device, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Device{}, fmt.Errorf("begin create device: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rootID := int64(0)
	if d.ParentID != nil {
		err := tx.QueryRow(ctx, `SELECT root_did FROM iot_device WHERE id = $1`, *d.ParentID).Scan(&rootID)
		if errors.Is(err, pgx.ErrNoRows) {
			return Device{}, newError(CodeDeviceNotFound, "parent device %d not found", *d.ParentID)
		}
		if err != nil {
			return Device{}, fmt.Errorf("load parent device: %w", err)
		}
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO iot_device (product_id, parent_did, root_did, sn, name, lifecycle_state)
		VALUES ($1, $2, 0, $3, $4, 1)
		RETURNING id, parent_did, root_did, lifecycle_state, created_at`,
		d.ProductID, d.ParentID, d.SN, d.Name,
	).Scan(&d.ID, &d.ParentID, &d.RootID, &d.LifecycleState, &d.CreatedAt)
	if err != nil {
		return Device{}, mapPGError(err, "device sn already exists")
	}

	// 直连设备 root_did 指向自身；子设备继承父设备的 root_did。
	if d.ParentID == nil {
		rootID = d.ID
	}
	if _, err := tx.Exec(ctx, `UPDATE iot_device SET root_did = $2 WHERE id = $1`, d.ID, rootID); err != nil {
		return Device{}, fmt.Errorf("set root_did: %w", err)
	}
	d.RootID = rootID

	if err := tx.Commit(ctx); err != nil {
		return Device{}, fmt.Errorf("commit create device: %w", err)
	}
	return d, nil
}

func (s *PostgresStore) GetDevice(ctx context.Context, id int64) (Device, error) {
	var d Device
	err := s.pool.QueryRow(ctx, deviceSelect+` WHERE d.id = $1`, id).Scan(
		&d.ID, &d.ProductID, &d.ProductName, &d.ModelID,
		&d.ParentID, &d.RootID, &d.SN, &d.Name, &d.LifecycleState, &d.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, newError(CodeDeviceNotFound, "device %d not found", id)
	}
	if err != nil {
		return Device{}, fmt.Errorf("get device: %w", err)
	}
	return d, nil
}

func (s *PostgresStore) UpdateDevice(ctx context.Context, id int64, name string, lifecycleState int16) (Device, error) {
	var d Device
	err := s.pool.QueryRow(ctx, `
		WITH updated AS (
			UPDATE iot_device
			SET name = $2, lifecycle_state = $3, updated_at = now()
			WHERE id = $1
			RETURNING id, product_id, parent_did, root_did, sn, name, lifecycle_state, created_at
		)
		SELECT u.id, u.product_id, p.name, p.model_id, u.parent_did, u.root_did,
		       u.sn, u.name, u.lifecycle_state, u.created_at
		FROM updated u
		JOIN iot_product p ON p.id = u.product_id`,
		id, name, lifecycleState,
	).Scan(&d.ID, &d.ProductID, &d.ProductName, &d.ModelID,
		&d.ParentID, &d.RootID, &d.SN, &d.Name, &d.LifecycleState, &d.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, newError(CodeDeviceNotFound, "device %d not found", id)
	}
	if err != nil {
		return Device{}, fmt.Errorf("update device: %w", err)
	}
	return d, nil
}

func (s *PostgresStore) DeleteDevice(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM iot_device WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete device: %w", mapPGFKViolation(err, "device still has child devices"))
	}
	if tag.RowsAffected() == 0 {
		return newError(CodeDeviceNotFound, "device %d not found", id)
	}
	return nil
}

// ---- 遥测 ----

// decodeTelemetryValue 按“只有一个值列非空”的约定还原遥测值。
func decodeTelemetryValue(b *bool, l *int64, d *float64, str *string, raw []byte) any {
	switch {
	case b != nil:
		return *b
	case l != nil:
		return *l
	case d != nil:
		return *d
	case str != nil:
		return *str
	case raw != nil:
		var decoded any
		if err := json.Unmarshal(raw, &decoded); err == nil {
			return decoded
		}
		return string(raw)
	default:
		return nil
	}
}

func (s *PostgresStore) ListLatestTelemetry(ctx context.Context, did int64) ([]TelemetryValue, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT module_instance, identifier, bool_val, long_val, double_val, str_val,
		       json_val, observed_at, received_at
		FROM iot_telemetry_latest
		WHERE did = $1
		ORDER BY module_instance, identifier`, did)
	if err != nil {
		return nil, fmt.Errorf("list latest telemetry: %w", err)
	}
	defer rows.Close()

	out := make([]TelemetryValue, 0)
	for rows.Next() {
		var (
			v   TelemetryValue
			b   *bool
			l   *int64
			d   *float64
			str *string
			raw []byte
		)
		if err := rows.Scan(&v.ModuleInstance, &v.Identifier, &b, &l, &d, &str, &raw,
			&v.ObservedAt, &v.ReceivedAt); err != nil {
			return nil, fmt.Errorf("scan telemetry: %w", err)
		}
		v.Value = decodeTelemetryValue(b, l, d, str, raw)
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate telemetry: %w", err)
	}
	return out, nil
}

// SaveSamples 在业务事务内刷新最新值并返回历史候选行：
// mode=1 在本事务内锁住旧最新值比较（变化才返回），mode=2 全部返回、由服务层按节流缓存过滤；
// 历史实际写入在事务提交后异步执行，不在这里落库。
func (s *PostgresStore) SaveSamples(ctx context.Context, did int64, samples []TelemetrySample) ([]TelemetryHistoryRow, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin save telemetry: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows := make([]TelemetryHistoryRow, 0, len(samples))
	for _, sample := range samples {
		prev, hasPrev, err := latestForUpdate(ctx, tx, did, sample)
		if err != nil {
			return nil, fmt.Errorf("load telemetry latest: %w", err)
		}

		var jsonArg any
		if len(sample.JSON) > 0 {
			jsonArg = string(sample.JSON)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO iot_telemetry_latest
				(did, module_instance, identifier, bool_val, long_val, double_val, str_val, json_val, observed_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (did, module_instance, identifier) DO UPDATE SET
				bool_val = EXCLUDED.bool_val,
				long_val = EXCLUDED.long_val,
				double_val = EXCLUDED.double_val,
				str_val = EXCLUDED.str_val,
				json_val = EXCLUDED.json_val,
				observed_at = EXCLUDED.observed_at,
				received_at = now()`,
			did, sample.ModuleInstance, sample.Identifier,
			sample.Bool, sample.Long, sample.Double, sample.Str, jsonArg, sample.ObservedAt)
		if err != nil {
			return nil, fmt.Errorf("upsert telemetry latest: %w", err)
		}

		if !shouldWriteHistory(sample, prev, hasPrev) {
			continue
		}
		rows = append(rows, TelemetryHistoryRow{
			Did:            did,
			ModuleInstance: sample.ModuleInstance,
			Identifier:     sample.Identifier,
			Bool:           sample.Bool,
			Long:           sample.Long,
			Double:         sample.Double,
			Str:            sample.Str,
			JSON:           sample.JSON,
			ObservedAt:     sample.ObservedAt.UTC(),
			History:        sample.History,
		})
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit save telemetry: %w", err)
	}
	return rows, nil
}

// latestForUpdate 锁住同一遥测键的现有最新值行（用于串行化同键并发上报与变化判断）。
func latestForUpdate(ctx context.Context, tx pgx.Tx, did int64, sample TelemetrySample) (TelemetryValue, bool, error) {
	var (
		prev TelemetryValue
		b    *bool
		l    *int64
		d    *float64
		str  *string
		raw  []byte
	)
	err := tx.QueryRow(ctx, `
		SELECT bool_val, long_val, double_val, str_val, json_val
		FROM iot_telemetry_latest
		WHERE did = $1 AND module_instance = $2 AND identifier = $3
		FOR UPDATE`, did, sample.ModuleInstance, sample.Identifier,
	).Scan(&b, &l, &d, &str, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return TelemetryValue{}, false, nil
	}
	if err != nil {
		return TelemetryValue{}, false, err
	}
	prev.Value = decodeTelemetryValue(b, l, d, str, raw)
	return prev, true, nil
}

func shouldWriteHistory(sample TelemetrySample, prev TelemetryValue, hasPrev bool) bool {
	switch sample.History.Mode {
	case thingmodel.HistoryModeOnChange:
		return !hasPrev || !reflect.DeepEqual(prev.Value, sampleValue(sample))
	case thingmodel.HistoryModeInterval:
		return true
	default: // HistoryModeNone 或未声明
		return false
	}
}

func sampleValue(sample TelemetrySample) any {
	switch {
	case sample.Bool != nil:
		return *sample.Bool
	case sample.Long != nil:
		return *sample.Long
	case sample.Double != nil:
		return *sample.Double
	case sample.Str != nil:
		return *sample.Str
	case len(sample.JSON) > 0:
		var decoded any
		if err := json.Unmarshal(sample.JSON, &decoded); err == nil {
			return decoded
		}
		return string(sample.JSON)
	default:
		return nil
	}
}
