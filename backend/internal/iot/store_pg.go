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

	"go-ai-baseline/internal/access"
	"go-ai-baseline/internal/thingmodel"
)

// PostgresStore 是 BusinessStore / RuntimeStore / AuthStore 的 PostgreSQL 实现（业务库）。
type PostgresStore struct {
	pool *pgxpool.Pool
}

func hasTenant(ctx context.Context) bool {
	p, ok := PrincipalFromContext(ctx)
	return ok && p.TenantID > 0
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

const productColumns = `id, tenant_id, code, name, model_id, adapter_code, description, params, creator, updater, created_at`

const deviceSelect = `
SELECT d.id, d.tenant_id, d.product_id, p.name, p.model_id, d.parent_did, d.root_did,
       d.sn, d.name, d.lifecycle_state, p.adapter_code, d.creator, d.updater, d.created_at, online.bool_val
FROM iot_device d
JOIN iot_product p ON p.id = d.product_id AND p.tenant_id = d.tenant_id
LEFT JOIN iot_telemetry_latest online ON online.tenant_id=d.tenant_id AND online.did=d.id
  AND online.category='telemetry' AND online.module_instance='device' AND online.identifier='online'`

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

func scanProduct(row interface{ Scan(...any) error }) (Product, error) {
	var p Product
	var params []byte
	err := row.Scan(&p.ID, &p.TenantID, &p.Code, &p.Name, &p.ModelID, &p.AdapterCode, &p.Description,
		&params, &p.Creator, &p.Updater, &p.CreatedAt)
	if err != nil {
		return Product{}, err
	}
	if err := decodeJSONNumbers(params, &p.Params); err != nil {
		return Product{}, fmt.Errorf("decode product parameters: %w", err)
	}
	if p.Params == nil {
		p.Params = map[string]any{}
	}
	return p, nil
}

func scanDevice(row interface{ Scan(...any) error }) (Device, error) {
	var d Device
	err := row.Scan(&d.ID, &d.TenantID, &d.ProductID, &d.ProductName, &d.ModelID,
		&d.ParentID, &d.RootID, &d.SN, &d.Name, &d.LifecycleState, &d.AdapterCode,
		&d.Creator, &d.Updater, &d.CreatedAt, &d.Online)
	return d, err
}

// ---- 产品 ----

func (s *PostgresStore) ListProducts(ctx context.Context) ([]Product, error) {
	if !hasTenant(ctx) {
		return nil, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	rows, err := s.pool.Query(ctx, `SELECT `+productColumns+` FROM iot_product WHERE tenant_id = $1 ORDER BY id DESC`, tenant)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	products := make([]Product, 0)
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return products, nil
}

func (s *PostgresStore) CreateProduct(ctx context.Context, p Product, modelDefinition []byte) (Product, error) {
	if !hasTenant(ctx) {
		return Product{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin create product: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tenant, actor := TenantIDFromContext(ctx), actorFromContext(ctx)
	paramsRaw, err := marshalParams(p.Params)
	if err != nil {
		return Product{}, err
	}
	row := tx.QueryRow(ctx,
		`INSERT INTO iot_product (tenant_id, code, name, model_id, adapter_code, description, params, creator, updater)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
		 RETURNING `+productColumns,
		tenant, p.Code, p.Name, p.ModelID, p.AdapterCode, p.Description, paramsRaw, actor,
	)
	p, err = scanProduct(row)
	if err != nil {
		return Product{}, mapPGError(err, "product code already exists")
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO iot_thing_model (product_id, tenant_id, model_id, definition, creator, updater)
		 VALUES ($1, $2, $3, $4, $5, $5)`,
		p.ID, tenant, p.ModelID, string(modelDefinition), actor,
	); err != nil {
		return Product{}, mapPGError(err, "thing model already exists")
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit create product: %w", err)
	}
	return p, nil
}

func (s *PostgresStore) GetProductModel(ctx context.Context, productID int64) ([]byte, error) {
	if !hasTenant(ctx) {
		return nil, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	var definition []byte
	err := s.pool.QueryRow(ctx, `
		SELECT t.definition
		FROM iot_thing_model t
		JOIN iot_product p ON p.id = t.product_id AND p.tenant_id = t.tenant_id
		WHERE t.product_id = $1 AND t.tenant_id = $2`, productID, tenant,
	).Scan(&definition)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, newError(CodeModelNotFound, "thing model for product %d not found", productID)
	}
	if err != nil {
		return nil, fmt.Errorf("get product model: %w", err)
	}
	return definition, nil
}

// ObservedTelemetryKeys includes inactive instances after a product parameter change.
func (s *PostgresStore) ObservedTelemetryKeys(ctx context.Context, productID int64) (map[string]bool, error) {
	if !hasTenant(ctx) {
		return nil, newError(CodeUnauthorized, "tenant identity is required")
	}
	rows, err := s.pool.Query(ctx, `
        SELECT DISTINCT split_part(l.module_instance, ':', 1), l.identifier
        FROM iot_device d
        JOIN iot_telemetry_latest l ON l.tenant_id=d.tenant_id AND l.did=d.id
        WHERE d.tenant_id=$1 AND d.product_id=$2 AND l.category='telemetry'`, TenantIDFromContext(ctx), productID)
	if err != nil {
		return nil, fmt.Errorf("query observed telemetry keys: %w", err)
	}
	defer rows.Close()
	keys := make(map[string]bool)
	for rows.Next() {
		var module, identifier string
		if err := rows.Scan(&module, &identifier); err != nil {
			return nil, fmt.Errorf("scan observed telemetry key: %w", err)
		}
		keys[module+"."+identifier] = true
	}
	return keys, rows.Err()
}

func (s *PostgresStore) UpdateProductModel(ctx context.Context, productID int64, definition []byte) error {
	if !hasTenant(ctx) {
		return newError(CodeUnauthorized, "tenant identity is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin update product model: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tenant, actor := TenantIDFromContext(ctx), actorFromContext(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE iot_thing_model t
		SET definition = $3, updater = $4, updated_at = now()
		FROM iot_product p
		WHERE t.product_id = $1 AND t.tenant_id = $2 AND p.id = t.product_id AND p.tenant_id = t.tenant_id`,
		productID, tenant, string(definition), actor)
	if err != nil {
		return fmt.Errorf("update product model: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return newError(CodeModelNotFound, "thing model for product %d not found", productID)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit update product model: %w", err)
	}
	return nil
}

func (s *PostgresStore) GetProduct(ctx context.Context, id int64) (Product, error) {
	if !hasTenant(ctx) {
		return Product{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	p, err := scanProduct(s.pool.QueryRow(ctx,
		`SELECT `+productColumns+` FROM iot_product WHERE id = $1 AND tenant_id = $2`, id, tenant))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, newError(CodeProductNotFound, "product %d not found", id)
	}
	if err != nil {
		return Product{}, fmt.Errorf("get product: %w", err)
	}
	return p, nil
}

func (s *PostgresStore) UpdateProduct(ctx context.Context, id int64, name, description string, params map[string]any) (Product, error) {
	if !hasTenant(ctx) {
		return Product{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	paramsRaw, err := marshalParams(params)
	if err != nil {
		return Product{}, err
	}
	tenant, actor := TenantIDFromContext(ctx), actorFromContext(ctx)
	p, err := scanProduct(s.pool.QueryRow(ctx, `
		UPDATE iot_product
		SET name = $3, description = $4, params = $5, updater = $6, updated_at = now()
		WHERE id = $1 AND tenant_id = $2
		RETURNING `+productColumns,
		id, tenant, name, description, paramsRaw, actor))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, newError(CodeProductNotFound, "product %d not found", id)
	}
	if err != nil {
		return Product{}, fmt.Errorf("update product: %w", err)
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
	if !hasTenant(ctx) {
		return newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	tag, err := s.pool.Exec(ctx, `DELETE FROM iot_product WHERE id = $1 AND tenant_id = $2`, id, tenant)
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
	if !hasTenant(ctx) {
		return nil, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	rows, err := s.pool.Query(ctx, deviceSelect+` WHERE d.tenant_id = $1 ORDER BY d.id DESC`, tenant)
	if err != nil {
		return nil, fmt.Errorf("list devices: %w", err)
	}
	defer rows.Close()

	devices := make([]Device, 0)
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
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
	if !hasTenant(ctx) {
		return Device{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Device{}, fmt.Errorf("begin create device: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tenant, actor := TenantIDFromContext(ctx), actorFromContext(ctx)
	p, err := scanProduct(tx.QueryRow(ctx, `SELECT `+productColumns+` FROM iot_product WHERE id=$1 AND tenant_id=$2 FOR KEY SHARE`, d.ProductID, tenant))
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, newError(CodeProductNotFound, "product %d not found", d.ProductID)
	}
	if err != nil {
		return Device{}, fmt.Errorf("load product for device: %w", err)
	}
	d.ProductName, d.ModelID, d.AdapterCode = p.Name, p.ModelID, p.AdapterCode
	rootID := int64(0)
	if d.ParentID != nil {
		var adapter string
		err := tx.QueryRow(ctx, `SELECT d.root_did, p.adapter_code FROM iot_device d
   JOIN iot_product p ON p.id=d.product_id AND p.tenant_id=d.tenant_id
   WHERE d.id=$1 AND d.tenant_id=$2 FOR KEY SHARE OF d`, *d.ParentID, tenant).Scan(&rootID, &adapter)
		if errors.Is(err, pgx.ErrNoRows) {
			return Device{}, newError(CodeDeviceNotFound, "parent device %d not found", *d.ParentID)
		}
		if err != nil {
			return Device{}, fmt.Errorf("load parent device: %w", err)
		}
		if adapter != p.AdapterCode {
			return Device{}, newError(CodeConflict, "parent uses a different adapter")
		}
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO iot_device (tenant_id, product_id, parent_did, root_did, sn, name, lifecycle_state, creator, updater)
		VALUES ($1, $2, $3, 0, $4, $5, 1, $6, $6)
		RETURNING id, tenant_id, parent_did, root_did, lifecycle_state, creator, updater, created_at`,
		tenant, d.ProductID, d.ParentID, d.SN, d.Name, actor,
	).Scan(&d.ID, &d.TenantID, &d.ParentID, &d.RootID, &d.LifecycleState, &d.Creator, &d.Updater, &d.CreatedAt)
	if err != nil {
		return Device{}, mapPGError(err, "device sn already exists")
	}

	// 直连设备 root_did 指向自身；子设备继承父设备的 root_did。
	if d.ParentID == nil {
		rootID = d.ID
	}
	if _, err := tx.Exec(ctx, `UPDATE iot_device SET root_did = $3 WHERE id = $1 AND tenant_id = $2`, d.ID, tenant, rootID); err != nil {
		return Device{}, fmt.Errorf("set root_did: %w", err)
	}
	d.RootID = rootID

	if err := tx.Commit(ctx); err != nil {
		return Device{}, fmt.Errorf("commit create device: %w", err)
	}
	return d, nil
}

func (s *PostgresStore) GetDevice(ctx context.Context, id int64) (Device, error) {
	if !hasTenant(ctx) {
		return Device{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	d, err := scanDevice(s.pool.QueryRow(ctx, deviceSelect+` WHERE d.id = $1 AND d.tenant_id = $2`, id, tenant))
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, newError(CodeDeviceNotFound, "device %d not found", id)
	}
	if err != nil {
		return Device{}, fmt.Errorf("get device: %w", err)
	}
	return d, nil
}

func (s *PostgresStore) UpdateDevice(ctx context.Context, id int64, name string, lifecycleState int16) (Device, error) {
	if !hasTenant(ctx) {
		return Device{}, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant, actor := TenantIDFromContext(ctx), actorFromContext(ctx)
	d, err := scanDevice(s.pool.QueryRow(ctx, `
		WITH updated AS (
			UPDATE iot_device
			SET name = $3, lifecycle_state = $4, updater = $5, updated_at = now()
			WHERE id = $1 AND tenant_id = $2
			RETURNING id, tenant_id, product_id, parent_did, root_did, sn, name, lifecycle_state, creator, updater, created_at
		)
		SELECT u.id, u.tenant_id, u.product_id, p.name, p.model_id, u.parent_did, u.root_did,
		       u.sn, u.name, u.lifecycle_state, p.adapter_code, u.creator, u.updater, u.created_at, online.bool_val
		FROM updated u
		JOIN iot_product p ON p.id = u.product_id AND p.tenant_id = u.tenant_id
 LEFT JOIN iot_telemetry_latest online ON online.tenant_id=u.tenant_id AND online.did=u.id
    AND online.category='telemetry' AND online.module_instance='device' AND online.identifier='online'`,
		id, tenant, name, lifecycleState, actor))
	if errors.Is(err, pgx.ErrNoRows) {
		return Device{}, newError(CodeDeviceNotFound, "device %d not found", id)
	}
	if err != nil {
		return Device{}, fmt.Errorf("update device: %w", err)
	}
	return d, nil
}

func (s *PostgresStore) DeleteDevice(ctx context.Context, id int64) error {
	if !hasTenant(ctx) {
		return newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	tag, err := s.pool.Exec(ctx, `DELETE FROM iot_device WHERE id = $1 AND tenant_id = $2`, id, tenant)
	if err != nil {
		return fmt.Errorf("delete device: %w", mapPGFKViolation(err, "device still has child devices"))
	}
	if tag.RowsAffected() == 0 {
		return newError(CodeDeviceNotFound, "device %d not found", id)
	}
	return nil
}

// ---- 遥测最新值 ----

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
		if err := decodeJSONNumbers(raw, &decoded); err == nil {
			return decoded
		}
		// Preserve the encoded JSON if a value cannot be decoded.
		return json.RawMessage(raw)
	default:
		return nil
	}
}

func scanLatest(row interface{ Scan(...any) error }) (TelemetryValue, error) {
	var (
		v   TelemetryValue
		b   *bool
		l   *int64
		d   *float64
		str *string
		raw []byte
	)
	if err := row.Scan(&v.Category, &v.ModuleInstance, &v.Identifier, &b, &l, &d, &str, &raw,
		&v.ObservedAt, &v.ReceivedAt, &v.Source, &v.Reporter); err != nil {
		return TelemetryValue{}, err
	}
	v.Value = decodeTelemetryValue(b, l, d, str, raw)
	return v, nil
}

func (s *PostgresStore) ListLatestTelemetry(ctx context.Context, did int64) ([]TelemetryValue, error) {
	return s.listReported(ctx, did, access.Telemetry)
}

func (s *PostgresStore) ListReported(ctx context.Context, did int64) ([]TelemetryValue, error) {
	return s.listReported(ctx, did, "")
}

func (s *PostgresStore) listReported(ctx context.Context, did int64, category string) ([]TelemetryValue, error) {
	if !hasTenant(ctx) {
		return nil, newError(CodeUnauthorized, "tenant identity is required")
	}
	tenant := TenantIDFromContext(ctx)
	rows, err := s.pool.Query(ctx, `
		SELECT category, module_instance, identifier, bool_val, long_val, double_val, str_val,
		       json_val, observed_at, received_at, source, reporter
		FROM iot_telemetry_latest
		WHERE did = $1 AND tenant_id = $2 AND ($3 = '' OR category=$3)
		ORDER BY category, module_instance, identifier`, did, tenant, category)
	if err != nil {
		return nil, fmt.Errorf("list latest telemetry: %w", err)
	}
	defer rows.Close()

	out := make([]TelemetryValue, 0)
	for rows.Next() {
		v, err := scanLatest(rows)
		if err != nil {
			return nil, fmt.Errorf("scan telemetry: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate telemetry: %w", err)
	}
	return out, nil
}

func shouldWriteHistory(sample TelemetrySample, prev TelemetryValue, hasPrev bool) bool {
	switch sample.History.Mode {
	case thingmodel.HistoryModeOnChange:
		if len(sample.JSON) > 0 {
			return !hasPrev || !sameJSON(prev.Value, sample.JSON)
		}
		return !hasPrev || !reflect.DeepEqual(prev.Value, sampleValue(sample))
	case thingmodel.HistoryModeInterval:
		return true
	default: // HistoryModeNone 或未声明
		return false
	}
}

func sampleValue(s TelemetrySample) any {
	return decodeTelemetryValue(s.Bool, s.Long, s.Double, s.Str, s.JSON)
}
