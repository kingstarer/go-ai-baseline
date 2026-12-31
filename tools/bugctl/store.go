package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"modernc.org/sqlite"
)

const applicationID = 0x42554743 // BUGC
const schemaVersion = 1

const ddl = `
CREATE TABLE projects (
    code TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    path TEXT NOT NULL,
    git_common_dir TEXT NOT NULL
) STRICT;
CREATE TABLE bugs (
    id TEXT PRIMARY KEY,
    project TEXT NOT NULL REFERENCES projects(code),
    number INTEGER NOT NULL CHECK (number > 0),
    status TEXT NOT NULL CHECK (status IN ('open','in_progress','resolved','closed','rejected','duplicate')),
    version INTEGER NOT NULL CHECK (version > 0),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    fields TEXT NOT NULL CHECK (json_type(fields) = 'object'),
    request_key TEXT,
    request_hash TEXT,
    CHECK ((request_key IS NULL) = (request_hash IS NULL)),
    UNIQUE (project, number),
    UNIQUE (project, request_key)
) STRICT;
CREATE INDEX bugs_project_status_time ON bugs(project, status, created_at);
CREATE TABLE bug_events (
    bug_id TEXT NOT NULL REFERENCES bugs(id),
    version INTEGER NOT NULL CHECK (version > 0),
    payload TEXT NOT NULL CHECK (json_type(payload) = 'object'),
    PRIMARY KEY (bug_id, version)
) STRICT;
CREATE TABLE bug_relations (
    source TEXT NOT NULL REFERENCES bugs(id),
    target TEXT NOT NULL REFERENCES bugs(id),
    kind TEXT NOT NULL CHECK (kind IN ('duplicate','same_origin','recurrence')),
    created_at TEXT NOT NULL,
    CHECK (source <> target),
    CHECK (kind <> 'same_origin' OR source < target),
    PRIMARY KEY (source, target, kind)
) STRICT;
CREATE UNIQUE INDEX one_duplicate_target ON bug_relations(source) WHERE kind='duplicate';
CREATE INDEX relations_target ON bug_relations(target);
`

func dbPath(explicit string) (string, error) {
	path := explicit
	if path == "" {
		path = os.Getenv("BUGCTL_DB")
	}
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return "", err
		}
		path = filepath.Join(filepath.Dir(exe), "data", "bugs.db")
	}
	return filepath.Abs(path)
}

func connect(path, mode string) (*sql.DB, error) {
	// An absolute file URI keeps spaces, Unicode, and URI metacharacters literal.
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	uriPath := filepath.ToSlash(abs)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	u := url.URL{Scheme: "file", Path: uriPath}
	params := url.Values{"mode": {mode}, "_pragma": {"busy_timeout(10000)", "foreign_keys(ON)"}}
	if mode != "ro" {
		params.Set("_txlock", "immediate")
	}
	u.RawQuery = params.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

type rowScanner interface{ Scan(...any) error }

type reader interface {
	Query(string, ...any) (*sql.Rows, error)
	QueryRow(string, ...any) *sql.Row
}

func databaseVersion(r reader) (appID, version int, err error) {
	err = r.QueryRow(`SELECT application_id, user_version FROM pragma_application_id(), pragma_user_version()`).Scan(&appID, &version)
	return
}

func verifyDatabase(r reader) error {
	id, version, err := databaseVersion(r)
	if err != nil {
		return err
	}
	if id != applicationID || version != schemaVersion {
		return fail("DB_FORMAT", "数据库不是受支持的 bugctl v%d（application_id=%d, user_version=%d）", schemaVersion, id, version)
	}
	return nil
}

func openStore(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	db, err := connect(path, "rwc")
	if err != nil {
		return nil, err
	}
	// Simultaneous first opens can race to switch journal modes. SQLite may
	// return BUSY immediately for that lock upgrade despite busy_timeout.
	deadline := time.Now().Add(10 * time.Second)
	for delay := 10 * time.Millisecond; ; delay = min(delay*2, 250*time.Millisecond) {
		err = prepareStore(db)
		if err == nil {
			return db, nil
		}
		if !isBusy(err) || time.Now().After(deadline) {
			return nil, errors.Join(err, db.Close())
		}
		time.Sleep(delay)
	}
}

func prepareStore(db *sql.DB) error {
	id, version, err := databaseVersion(db)
	if err != nil {
		return err
	}
	if id == 0 && version == 0 {
		err = transact(db, func(tx *sql.Tx) error {
			id, version, err := databaseVersion(tx)
			if err != nil {
				return err
			}
			if id != 0 || version != 0 {
				return verifyDatabase(tx)
			}
			var objects int
			if err := tx.QueryRow("SELECT count(*) FROM sqlite_schema").Scan(&objects); err != nil {
				return err
			}
			if objects != 0 {
				return fail("DB_FORMAT", "拒绝初始化包含其他应用对象的 SQLite 数据库")
			}
			if _, err := tx.Exec(ddl); err != nil {
				return err
			}
			_, err = tx.Exec(fmt.Sprintf("PRAGMA application_id=%d; PRAGMA user_version=%d", applicationID, schemaVersion))
			return err
		})
		if err != nil {
			return err
		}
	} else if id != applicationID || version != schemaVersion {
		return verifyDatabase(db)
	}
	var mode string
	if err := db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		if err := db.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
			return err
		}
		if mode != "wal" {
			return fail("DB_FORMAT", "数据库位置未能启用 WAL")
		}
	}
	return nil
}

func transact(db *sql.DB, action func(*sql.Tx) error) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback() // No-op after commit. Preserve the first error on failure.
	if err := action(tx); err != nil {
		return err
	}
	return tx.Commit()
}

const bugColumns = "id, project, number, status, version, created_at, updated_at, fields, request_key, request_hash"

func scanBug(row rowScanner) (b bug, err error) {
	var data string
	var key, hash sql.NullString
	if err = row.Scan(&b.ID, &b.Project, &b.Number, &b.Status, &b.Version, &b.CreatedAt, &b.UpdatedAt, &data, &key, &hash); err != nil {
		return b, err
	}
	b.RequestKey, b.RequestHash = key.String, hash.String
	err = json.Unmarshal([]byte(data), &b.Fields)
	return b, err
}

func getBug(r reader, id string) (bug, error) {
	b, err := scanBug(r.QueryRow("SELECT "+bugColumns+" FROM bugs WHERE id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return b, fail("NOT_FOUND", "找不到缺陷 %s", id)
	}
	return b, err
}

func insertBug(tx *sql.Tx, b bug) error {
	fields, err := json.Marshal(b.Fields)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO bugs (`+bugColumns+`) VALUES (?,?,?,?,?,?,?, ?,NULLIF(?,''),NULLIF(?,''))`,
		b.ID, b.Project, b.Number, b.Status, b.Version, b.CreatedAt, b.UpdatedAt, string(fields), b.RequestKey, b.RequestHash)
	return err
}

func insertEvent(tx *sql.Tx, e event) error {
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO bug_events (bug_id, version, payload) VALUES (?,?,?)", e.BugID, e.Version, string(data))
	return err
}

func insertRelation(tx *sql.Tx, r relation) error {
	_, err := tx.Exec("INSERT INTO bug_relations (source, target, kind, created_at) VALUES (?,?,?,?)", r.Source, r.Target, r.Kind, r.CreatedAt)
	return err
}

func createHash(e event) (string, error) {
	// Only inputs controlled by the caller contribute to the retry identity.
	data, err := json.Marshal(event{Actor: e.Actor, Note: e.Note, Changes: e.Changes})
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:]), nil
}

func createBug(db *sql.DB, code, key string, e event) (bug, bool, error) {
	var b bug
	var replayed bool
	var hash string
	if key != "" {
		var err error
		hash, err = createHash(e)
		if err != nil {
			return b, false, err
		}
	}
	err := transact(db, func(tx *sql.Tx) error {
		if key != "" {
			existing, err := scanBug(tx.QueryRow("SELECT "+bugColumns+" FROM bugs WHERE project=? AND request_key=?", code, key))
			if err == nil {
				if hash != existing.RequestHash {
					return fail("IDEMPOTENCY_CONFLICT", "请求键已用于不同的创建内容（%s）", existing.ID)
				}
				b, replayed = existing, true
				return nil
			}
			if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		var number int64
		if err := tx.QueryRow("SELECT COALESCE(MAX(number),0)+1 FROM bugs WHERE project=?", code).Scan(&number); err != nil {
			return err
		}
		now := utcNow()
		b = bug{ID: formatID(code, number), Project: code, Number: number, Status: "open", Version: 1,
			CreatedAt: now, UpdatedAt: now, Fields: make(map[string]string), RequestKey: key, RequestHash: hash}
		applyPatch(b.Fields, e.Changes)
		if err := insertBug(tx, b); err != nil {
			return err
		}
		e.BugID, e.Version, e.Action, e.ToStatus, e.At = b.ID, b.Version, "create", b.Status, now
		return insertEvent(tx, e)
	})
	return b, replayed, err
}

func newRelation(source, target, kind, at string) relation {
	if kind == "same_origin" && source > target {
		source, target = target, source
	}
	return relation{source, target, kind, at}
}

func changeBug(db *sql.DB, e event, expected int64) (bug, bool, error) {
	var b bug
	var replayed bool
	err := transact(db, func(tx *sql.Tx) error {
		var err error
		b, err = getBug(tx, e.BugID)
		if err != nil {
			return err
		}
		if expected != b.Version {
			return fail("VERSION_CONFLICT", "%s 当前版本为 %d，请读取最新详情后重新决定", b.ID, b.Version)
		}
		if e.Action == "duplicate" || e.Action == "reject" {
			var hasDuplicates bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM bug_relations WHERE target=? AND kind='duplicate')", b.ID).Scan(&hasDuplicates); err != nil {
				return err
			}
			if hasDuplicates {
				return fail("INVALID_TRANSITION", "%s 已被其他缺陷作为重复目标", b.ID)
			}
		}
		var association relation
		if e.Target != "" {
			target, err := getBug(tx, e.Target)
			if err != nil {
				return err
			}
			if e.Action == "duplicate" && (target.Status == "duplicate" || target.Status == "rejected") {
				return fail("INVALID_TRANSITION", "重复目标须为有效缺陷（%s 状态为 %s）", target.ID, target.Status)
			}
			association = newRelation(b.ID, e.Target, e.Relation, "")
			var exists bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM bug_relations WHERE source=? AND target=? AND kind=?)", association.Source, association.Target, association.Kind).Scan(&exists); err != nil {
				return err
			}
			if exists {
				replayed = true
				return nil
			}
		}
		status, ok := nextStatus(e.Action, b.Status)
		if !ok {
			return fail("INVALID_TRANSITION", "%s 处于 %s 状态，不能执行 %s", b.ID, b.Status, e.Action)
		}
		e.At = utcNow()
		if association.Kind != "" {
			association.CreatedAt = e.At
			if err := insertRelation(tx, association); err != nil {
				return err
			}
		}
		e.FromStatus, e.ToStatus, e.Version = b.Status, status, b.Version+1
		applyPatch(b.Fields, e.Changes)
		data, err := json.Marshal(b.Fields)
		if err != nil {
			return err
		}
		result, err := tx.Exec("UPDATE bugs SET status=?, version=?, updated_at=?, fields=? WHERE id=? AND version=?",
			status, e.Version, e.At, string(data), b.ID, expected)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return fail("VERSION_CONFLICT", "%s 版本已经变化", b.ID)
		}
		b.Status, b.Version, b.UpdatedAt = status, e.Version, e.At
		return insertEvent(tx, e)
	})
	return b, replayed, err
}

func isBusy(err error) bool {
	var dbErr *sqlite.Error
	return errors.As(err, &dbErr) && (dbErr.Code()&255 == 5 || dbErr.Code()&255 == 6)
}

func displayError(err error) (*appError, int) {
	var app *appError
	if errors.As(err, &app) {
		switch app.Code {
		case "USAGE", "INVALID_INPUT", "INVALID_SNAPSHOT":
			return app, 2
		case "NOT_FOUND", "PROJECT_REQUIRED", "AMBIGUOUS_PROJECT", "PROJECT_MISMATCH":
			return app, 3
		case "VERSION_CONFLICT", "IDEMPOTENCY_CONFLICT", "INVALID_TRANSITION", "ALREADY_EXISTS", "DB_BUSY":
			return app, 4
		}
		return app, 1
	}
	if isBusy(err) {
		return &appError{"DB_BUSY", "数据库暂时忙，请按原请求安全重试"}, 4
	}
	var dbErr *sqlite.Error
	if errors.As(err, &dbErr) {
		switch dbErr.Code() & 255 {
		case 11, 26: // SQLITE_CORRUPT, SQLITE_NOTADB
			return &appError{"DB_FORMAT", err.Error()}, 1
		}
		return &appError{"DB_ERROR", err.Error()}, 1
	}
	return &appError{"IO_ERROR", err.Error()}, 1
}
