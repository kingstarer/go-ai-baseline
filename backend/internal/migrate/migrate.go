// Package migrate 提供内嵌 SQL 迁移执行与校验。
//
// 业务库与时序库各有一份内嵌脚本与各自的 schema_migrations：
//   - 业务库脚本在 sql/ 下（基线 V1__init.sql），由 RunBusiness / VerifyBusiness 执行与校验。
//   - 时序库脚本在 timeseries/ 下（基线 V20261222_04__timeseries_baseline.sql），
//     由 RunTimeseries / VerifyTimeseries 执行与校验；普通表不进时序库。
//
// 两个目录共用同一套版本号规则与全局唯一的版本号（见 docs/migrations.md）。
// 约定（对齐 Flyway 的行为语义，但用纯 Go 实现，不引入 JVM）：
//   - 脚本命名 `V{版本}__{英文描述}.sql`：基线用 V1、V2，之后的增量用
//     V{yyyyMMdd}_{两位序号}__{描述}.sql；版本按数字段比较（V1 < V20261221_01）。
//   - 已执行的脚本记录在 schema_migrations（version、script、sha256 checksum、applied_at）。
//   - 已应用脚本被修改（checksum 不符）、同名版本换了脚本名、嵌入脚本缺少已应用的版本，
//     一律报错，对应 Flyway 的 validateOnMigrate。
//   - 不允许乱序：出现比已应用最大版本更小的未执行脚本时报错，对应 outOfOrder=false。
//   - 不自动 baseline：库里已有表却没有 schema_migrations 时拒绝执行，避免把手工建的表当空库。
//   - 应用启动不执行迁移（cmd/migrate 独立执行），server 启动只用 VerifyBusiness / VerifyTimeseries 校验是否最新。
package migrate

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Migration 是一个已加载并计算好校验和的迁移脚本。
type Migration struct {
	Version  string // 去掉 V 前缀和 __描述 的版本号，如 "1"、"20261221_01"
	Label    string // 展示用版本号，如 "V1"
	Script   string // 文件名
	Body     string
	Checksum string // sha256 hex
}

type appliedRow struct {
	Version  string
	Script   string
	Checksum string
}

var scriptNameRe = regexp.MustCompile(`^V([0-9]+(?:_[0-9]+)*)__[a-z0-9][a-z0-9_]*\.sql$`)

//go:embed sql/*.sql
var businessEmbeddedFS embed.FS

//go:embed timeseries/*.sql
var timeseriesEmbeddedFS embed.FS

var (
	businessDir   fs.FS
	timeseriesDir fs.FS
)

func init() {
	businessDir = mustSub(businessEmbeddedFS, "sql")
	timeseriesDir = mustSub(timeseriesEmbeddedFS, "timeseries")
}

func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic("migrate: embedded dir " + dir + ": " + err.Error())
	}
	return sub
}

// RunBusiness 在业务库执行所有待应用的迁移，返回本次应用的条数。
func RunBusiness(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	return runFS(ctx, pool, businessDir)
}

// VerifyBusiness 校验业务库迁移状态与嵌入脚本一致且没有待执行迁移；server 启动时调用。
func VerifyBusiness(ctx context.Context, pool *pgxpool.Pool) error {
	return verifyFS(ctx, pool, businessDir)
}

// RunTimeseries 在时序库执行所有待应用的迁移，返回本次应用的条数。
func RunTimeseries(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	return runFS(ctx, pool, timeseriesDir)
}

// VerifyTimeseries 校验时序库迁移状态与嵌入脚本一致且没有待执行迁移；server 启动时调用。
func VerifyTimeseries(ctx context.Context, pool *pgxpool.Pool) error {
	return verifyFS(ctx, pool, timeseriesDir)
}

func runFS(ctx context.Context, pool *pgxpool.Pool, dir fs.FS) (int, error) {
	if err := ensureHistoryTable(ctx, pool); err != nil {
		return 0, err
	}
	local, err := loadFS(dir)
	if err != nil {
		return 0, err
	}
	done, err := loadApplied(ctx, pool)
	if err != nil {
		return 0, err
	}
	pending, err := plan(local, done)
	if err != nil {
		return 0, err
	}
	for _, m := range pending {
		if err := apply(ctx, pool, m); err != nil {
			return 0, err
		}
	}
	return len(pending), nil
}

func verifyFS(ctx context.Context, pool *pgxpool.Pool, dir fs.FS) error {
	exists, err := historyTableExists(ctx, pool)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("schema_migrations not found: run the migrate command first")
	}
	local, err := loadFS(dir)
	if err != nil {
		return err
	}
	done, err := loadApplied(ctx, pool)
	if err != nil {
		return err
	}
	pending, err := plan(local, done)
	if err != nil {
		return err
	}
	if len(pending) > 0 {
		labels := make([]string, 0, len(pending))
		for _, m := range pending {
			labels = append(labels, m.Label)
		}
		return fmt.Errorf("database schema is %d migration(s) behind (%s): run the migrate command first",
			len(pending), strings.Join(labels, ", "))
	}
	return nil
}

func historyTableExists(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var exists bool
	err := pool.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM information_schema.tables
		WHERE table_schema = current_schema() AND table_name = 'schema_migrations'
	)`).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check schema_migrations: %w", err)
	}
	return exists, nil
}

func ensureHistoryTable(ctx context.Context, pool *pgxpool.Pool) error {
	exists, err := historyTableExists(ctx, pool)
	if err != nil {
		return err
	}
	if !exists {
		var tables int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_type = 'BASE TABLE'`).Scan(&tables)
		if err != nil {
			return fmt.Errorf("inspect existing tables: %w", err)
		}
		if tables > 0 {
			return fmt.Errorf("database has %d existing table(s) but no schema_migrations; "+
				"refusing to baseline over an existing schema (drop/recreate the database or migrate it to the baseline first)", tables)
		}
	}
	_, err = pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    TEXT PRIMARY KEY,
		script     TEXT NOT NULL,
		checksum   TEXT NOT NULL,
		applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`)
	if err != nil {
		if exists {
			return fmt.Errorf("schema_migrations exists with an incompatible layout (pre-baseline table?): %w", err)
		}
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	return nil
}

func loadApplied(ctx context.Context, pool *pgxpool.Pool) ([]appliedRow, error) {
	rows, err := pool.Query(ctx, `SELECT version, script, checksum FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("query schema_migrations: %w", err)
	}
	defer rows.Close()
	var out []appliedRow
	for rows.Next() {
		var r appliedRow
		if err := rows.Scan(&r.Version, &r.Script, &r.Checksum); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate schema_migrations: %w", err)
	}
	return out, nil
}

func apply(ctx context.Context, pool *pgxpool.Pool, m Migration) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration %s: %w", m.Label, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, m.Body); err != nil {
		return fmt.Errorf("apply migration %s: %w", m.Label, err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO schema_migrations (version, script, checksum) VALUES ($1, $2, $3)`,
		m.Version, m.Script, m.Checksum,
	); err != nil {
		return fmt.Errorf("record migration %s: %w", m.Label, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migration %s: %w", m.Label, err)
	}
	return nil
}

// loadFS 读取目录下所有 *.sql 迁移，按版本号升序返回。
func loadFS(dir fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(dir, ".")
	if err != nil {
		return nil, fmt.Errorf("read migration dir: %w", err)
	}
	seen := make(map[string]string)
	var out []Migration
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		name := entry.Name()
		version, ok := versionFromScript(name)
		if !ok {
			return nil, fmt.Errorf("invalid migration file name %q: want V{version}__{description}.sql", name)
		}
		if prev, dup := seen[version]; dup {
			return nil, fmt.Errorf("duplicate migration version V%s in %s and %s", version, prev, name)
		}
		seen[version] = name
		body, err := fs.ReadFile(dir, name)
		if err != nil {
			return nil, fmt.Errorf("read migration %s: %w", name, err)
		}
		sum := sha256.Sum256(body)
		out = append(out, Migration{
			Version:  version,
			Label:    "V" + version,
			Script:   name,
			Body:     string(body),
			Checksum: hex.EncodeToString(sum[:]),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return compareVersions(out[i].Version, out[j].Version) < 0
	})
	return out, nil
}

func versionFromScript(name string) (string, bool) {
	m := scriptNameRe.FindStringSubmatch(name)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// compareVersions 按数字段比较版本号："1" < "2" < "20261221_01" < "20261221_02"。
func compareVersions(a, b string) int {
	as := strings.Split(a, "_")
	bs := strings.Split(b, "_")
	n := len(as)
	if len(bs) < n {
		n = len(bs)
	}
	for i := 0; i < n; i++ {
		ai, _ := strconv.ParseInt(as[i], 10, 64)
		bi, _ := strconv.ParseInt(bs[i], 10, 64)
		if ai != bi {
			if ai < bi {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(as) < len(bs):
		return -1
	case len(as) > len(bs):
		return 1
	default:
		return 0
	}
}

// plan 校验已应用记录并返回按顺序待执行的迁移。
func plan(local []Migration, done []appliedRow) ([]Migration, error) {
	localByVersion := make(map[string]Migration, len(local))
	for _, m := range local {
		localByVersion[m.Version] = m
	}
	doneByVersion := make(map[string]appliedRow, len(done))
	for _, r := range done {
		doneByVersion[r.Version] = r
	}

	// 已应用的每个版本都必须在嵌入脚本里，且脚本名与内容未变。
	for _, r := range done {
		m, ok := localByVersion[r.Version]
		if !ok {
			return nil, fmt.Errorf("applied migration V%s is missing from embedded scripts", r.Version)
		}
		if r.Script != m.Script {
			return nil, fmt.Errorf("applied migration V%s was %s, embedded script is now %s: published migrations must not be renamed",
				r.Version, r.Script, m.Script)
		}
		if r.Checksum != m.Checksum {
			return nil, fmt.Errorf("applied migration %s was modified (checksum mismatch): published migrations must not be edited",
				m.Label)
		}
	}

	var maxApplied string
	for v := range doneByVersion {
		if maxApplied == "" || compareVersions(v, maxApplied) > 0 {
			maxApplied = v
		}
	}

	var pending []Migration
	for _, m := range local {
		if _, ok := doneByVersion[m.Version]; ok {
			continue
		}
		if maxApplied != "" && compareVersions(m.Version, maxApplied) < 0 {
			return nil, fmt.Errorf("pending migration %s is older than already applied V%s: out-of-order migrations are not allowed, renumber it",
				m.Label, maxApplied)
		}
		pending = append(pending, m)
	}
	return pending, nil
}
