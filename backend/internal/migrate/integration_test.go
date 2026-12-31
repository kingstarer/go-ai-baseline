package migrate

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// 集成测试需要真实 PostgreSQL，设 TEST_DATABASE_URL 才执行（CI 的 postgres service 会设置）。
// 会清空 public schema，只允许指向专用测试库。
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	return pool
}

// 时序库集成测试需要 TimescaleDB，设 TEST_TIMESERIES_URL 才执行；同样会清空 public schema。
func testTimeseriesPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_TIMESERIES_URL")
	if url == "" {
		t.Skip("TEST_TIMESERIES_URL not set; skipping timeseries integration test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect timeseries: %v", err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA IF EXISTS public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatalf("reset timeseries schema: %v", err)
	}
	return pool
}

func TestIntegrationRunAndVerify(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	if err := VerifyBusiness(ctx, pool); err == nil || !strings.Contains(err.Error(), "schema_migrations not found") {
		t.Fatalf("VerifyBusiness before migrate = %v, want schema_migrations not found", err)
	}

	applied, err := RunBusiness(ctx, pool)
	if err != nil {
		t.Fatalf("RunBusiness: %v", err)
	}
	if applied != 4 {
		t.Fatalf("applied = %d, want 4", applied)
	}

	applied, err = RunBusiness(ctx, pool)
	if err != nil || applied != 0 {
		t.Fatalf("second RunBusiness = %d, %v; want 0, nil", applied, err)
	}
	if err := VerifyBusiness(ctx, pool); err != nil {
		t.Fatalf("VerifyBusiness after migrate: %v", err)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name IN ('iot_product', 'iot_thing_model', 'iot_device', 'iot_telemetry_latest','iot_device_desired','iot_service_call','iot_device_event')`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 7 {
		t.Fatalf("business tables = %d, want 7", count)
	}
	var historyTable int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema = 'public' AND table_name = 'iot_telemetry_history'`).Scan(&historyTable); err != nil {
		t.Fatal(err)
	}
	if historyTable != 0 {
		t.Fatalf("iot_telemetry_history still in business database: %d", historyTable)
	}
	var paramsCol int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'iot_product' AND column_name = 'params'
		AND data_type = 'jsonb'`).Scan(&paramsCol); err != nil {
		t.Fatal(err)
	}
	if paramsCol != 1 {
		t.Fatalf("iot_product.params jsonb column = %d, want 1", paramsCol)
	}
	var strValWidth int
	if err := pool.QueryRow(ctx, `SELECT character_maximum_length FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'iot_telemetry_latest' AND column_name = 'str_val'`).Scan(&strValWidth); err != nil {
		t.Fatal(err)
	}
	if strValWidth != 1024 {
		t.Fatalf("iot_telemetry_latest.str_val length = %d, want 1024", strValWidth)
	}

	if _, err := pool.Exec(ctx, `UPDATE schema_migrations SET checksum = repeat('0', 64)`); err != nil {
		t.Fatal(err)
	}
	if err := VerifyBusiness(ctx, pool); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("VerifyBusiness after tamper = %v, want checksum mismatch", err)
	}
}

func TestIntegrationRefusesBaselineOverExistingTables(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `CREATE TABLE hand_made (id int)`); err != nil {
		t.Fatal(err)
	}
	if _, err := RunBusiness(ctx, pool); err == nil || !strings.Contains(err.Error(), "refusing to baseline") {
		t.Fatalf("RunBusiness on non-empty schema = %v, want refusing to baseline", err)
	}
}

func TestIntegrationTimeseriesRunAndVerify(t *testing.T) {
	pool := testTimeseriesPool(t)
	ctx := context.Background()

	if err := VerifyTimeseries(ctx, pool); err == nil || !strings.Contains(err.Error(), "schema_migrations not found") {
		t.Fatalf("VerifyTimeseries before migrate = %v, want schema_migrations not found", err)
	}
	applied, err := RunTimeseries(ctx, pool)
	if err != nil {
		t.Fatalf("RunTimeseries: %v", err)
	}
	if applied != 2 {
		t.Fatalf("timeseries applied = %d, want 2", applied)
	}
	applied, err = RunTimeseries(ctx, pool)
	if err != nil || applied != 0 {
		t.Fatalf("second RunTimeseries = %d, %v; want 0, nil", applied, err)
	}
	if err := VerifyTimeseries(ctx, pool); err != nil {
		t.Fatalf("VerifyTimeseries after migrate: %v", err)
	}

	var extVersion string
	if err := pool.QueryRow(ctx, `SELECT extversion FROM pg_extension WHERE extname = 'timescaledb'`).Scan(&extVersion); err != nil {
		t.Fatalf("query timescaledb extension: %v", err)
	}
	if extVersion == "" {
		t.Fatal("timescaledb extension version is empty")
	}
	var hypertables int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM timescaledb_information.hypertables
		WHERE hypertable_name = 'iot_telemetry_history'`).Scan(&hypertables); err != nil {
		t.Fatal(err)
	}
	if hypertables != 1 {
		t.Fatalf("hypertables = %d, want 1", hypertables)
	}
	var dimColumn string
	if err := pool.QueryRow(ctx, `SELECT column_name FROM timescaledb_information.dimensions
		WHERE hypertable_name = 'iot_telemetry_history'`).Scan(&dimColumn); err != nil {
		t.Fatal(err)
	}
	if dimColumn != "observed_at" {
		t.Fatalf("hypertable time column = %q, want observed_at", dimColumn)
	}
	var policyJobs int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM timescaledb_information.jobs
		WHERE proc_name IN ('policy_compression', 'policy_retention')`).Scan(&policyJobs); err != nil {
		t.Fatal(err)
	}
	if policyJobs != 2 {
		t.Fatalf("compression/retention policy jobs = %d, want 2", policyJobs)
	}
	var trendIndex int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes
		WHERE schemaname = 'public' AND tablename = 'iot_telemetry_history' AND indexname = 'idx_iot_telemetry_history_trend'`).Scan(&trendIndex); err != nil {
		t.Fatal(err)
	}
	if trendIndex != 1 {
		t.Fatalf("trend index count = %d, want 1", trendIndex)
	}

	if _, err := pool.Exec(ctx, `UPDATE schema_migrations SET checksum = repeat('0', 64)`); err != nil {
		t.Fatal(err)
	}
	if err := VerifyTimeseries(ctx, pool); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("VerifyTimeseries after tamper = %v, want checksum mismatch", err)
	}
}

func TestIntegrationTwoDatabaseMigrationRecovery(t *testing.T) {
	business := testPool(t)
	timeseries := testTimeseriesPool(t)
	ctx := context.Background()
	if _, err := timeseries.Exec(ctx, "CREATE TABLE test_migration_blocker (id bigint)"); err != nil {
		t.Fatal(err)
	}
	if count, err := RunBusiness(ctx, business); err != nil || count != 4 {
		t.Fatalf("first business migration = %d, %v", count, err)
	}
	if _, err := RunTimeseries(ctx, timeseries); err == nil || !strings.Contains(err.Error(), "refusing to baseline") {
		t.Fatalf("blocked timeseries migration = %v", err)
	}
	if err := VerifyBusiness(ctx, business); err != nil {
		t.Fatalf("business state after timeseries failure: %v", err)
	}
	if err := VerifyTimeseries(ctx, timeseries); err == nil {
		t.Fatal("timeseries startup verification passed after failed migration")
	}
	if _, err := timeseries.Exec(ctx, "DROP TABLE test_migration_blocker"); err != nil {
		t.Fatal(err)
	}
	if count, err := RunBusiness(ctx, business); err != nil || count != 0 {
		t.Fatalf("retried business migration = %d, %v", count, err)
	}
	if count, err := RunTimeseries(ctx, timeseries); err != nil || count != 2 {
		t.Fatalf("retried timeseries migration = %d, %v", count, err)
	}
	if err := VerifyTimeseries(ctx, timeseries); err != nil {
		t.Fatalf("timeseries state after retry: %v", err)
	}
}
