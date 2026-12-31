package main

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const snapshotFormat = "bugctl.snapshot"

type snapshot struct {
	Format    string     `json:"format"`
	Version   int        `json:"version"`
	Projects  []project  `json:"projects"`
	Bugs      []bug      `json:"bugs"`
	Events    []event    `json:"events"`
	Relations []relation `json:"relations"`
}

func exportSnapshot(db *sql.DB) (snapshot, error) {
	s := snapshot{Format: snapshotFormat, Version: 1}
	tx, err := readTransaction(db)
	if err != nil {
		return s, err
	}
	defer tx.Rollback() // Read-only snapshot, no changes to roll back.
	if s.Projects, err = projects(tx); err != nil {
		return s, err
	}
	if s.Bugs, err = collect(tx, "SELECT "+bugColumns+" FROM bugs ORDER BY project, number", scanBug); err != nil {
		return s, err
	}
	if s.Events, err = collect(tx, "SELECT payload FROM bug_events ORDER BY bug_id, version", scanEvent); err != nil {
		return s, err
	}
	s.Relations, err = collect(tx, "SELECT source, target, kind, created_at FROM bug_relations ORDER BY source, target, kind", scanRelation)
	return s, err
}

func validTimestamp(value string) bool {
	_, err := time.Parse(timeLayout, value)
	return err == nil
}

func (s snapshot) validate() error {
	if s.Format != snapshotFormat || s.Version != 1 || s.Projects == nil || s.Bugs == nil || s.Events == nil || s.Relations == nil {
		return fail("INVALID_SNAPSHOT", "需要完整的 %s v1 导出文件", snapshotFormat)
	}
	codes := make(map[string]bool)
	for _, p := range s.Projects {
		if !projectCode.MatchString(p.Code) || strings.TrimSpace(p.Name) == "" || codes[p.Code] ||
			(p.Path != "" && !filepath.IsAbs(p.Path)) || (p.GitCommonDir != "" && (p.Path == "" || !filepath.IsAbs(p.GitCommonDir))) {
			return fail("INVALID_SNAPSHOT", "项目记录无效或重复（%s）", p.Code)
		}
		codes[p.Code] = true
	}
	bugs := make(map[string]bug)
	for _, b := range s.Bugs {
		_, duplicate := bugs[b.ID]
		if b.Number < 1 || b.Version < 1 || b.ID != formatID(b.Project, b.Number) || !codes[b.Project] || duplicate {
			return fail("INVALID_SNAPSHOT", "缺陷编号、项目或版本无效（%s）", b.ID)
		}
		if b.RequestKey != "" || b.RequestHash != "" {
			digest, err := hex.DecodeString(b.RequestHash)
			if strings.TrimSpace(b.RequestKey) == "" || len(b.RequestKey) > 256 || err != nil || len(digest) != 32 {
				return fail("INVALID_SNAPSHOT", "创建请求键或摘要无效（%s）", b.ID)
			}
		}
		bugs[b.ID] = b
	}
	replayed := make(map[string]bug)
	links := make(map[relation]bool)
	for _, e := range s.Events {
		b, ok := bugs[e.BugID]
		prior := replayed[e.BugID]
		if !ok || e.Version != prior.Version+1 || prior.Status != e.FromStatus || !validTimestamp(e.At) {
			return fail("INVALID_SNAPSHOT", "缺陷事件或版本不连续（%s v%d）", e.BugID, e.Version)
		}
		if err := validatePatch(e.Changes); err != nil {
			return fail("INVALID_SNAPSHOT", "缺陷事件字段无效（%s v%d）：%v", e.BugID, e.Version, err)
		}
		status, allowed := nextStatus(e.Action, prior.Status)
		if e.Version == 1 {
			status, allowed = "open", e.Action == "create" && e.Changes["title"] != nil
			prior.Fields, prior.CreatedAt = make(map[string]string), e.At
			if b.RequestKey != "" {
				hash, err := createHash(e)
				if err != nil {
					return err
				}
				if b.RequestHash != hash {
					return fail("INVALID_SNAPSHOT", "创建事件与请求摘要不匹配（%s）", e.BugID)
				}
			}
		}
		if !allowed || status != e.ToStatus {
			return fail("INVALID_SNAPSHOT", "缺陷事件状态流转无效（%s v%d）", e.BugID, e.Version)
		}
		if e.Action == "link" || e.Action == "duplicate" {
			_, targetExists := bugs[e.Target]
			validKind := e.Relation == "duplicate" && e.Action == "duplicate" || e.Action == "link" && (e.Relation == "same_origin" || e.Relation == "recurrence")
			r := newRelation(e.BugID, e.Target, e.Relation, e.At)
			if !targetExists || e.Target == e.BugID || !validKind || links[r] {
				return fail("INVALID_SNAPSHOT", "缺陷事件关联无效（%s v%d）", e.BugID, e.Version)
			}
			links[r] = true
		} else if e.Relation != "" || e.Target != "" {
			return fail("INVALID_SNAPSHOT", "此事件不能携带关联（%s v%d）", e.BugID, e.Version)
		}
		applyPatch(prior.Fields, e.Changes)
		prior.Version, prior.Status, prior.UpdatedAt = e.Version, status, e.At
		replayed[e.BugID] = prior
	}
	for id, b := range bugs {
		prior := replayed[id]
		if b.Version != prior.Version || b.Status != prior.Status || b.CreatedAt != prior.CreatedAt || b.UpdatedAt != prior.UpdatedAt || !maps.Equal(b.Fields, prior.Fields) {
			return fail("INVALID_SNAPSHOT", "缺陷记录与事件历史不一致（%s）", id)
		}
	}
	for _, r := range s.Relations {
		if !links[r] || (r.Kind == "duplicate" && slices.Contains([]string{"rejected", "duplicate"}, bugs[r.Target].Status)) {
			return fail("INVALID_SNAPSHOT", "关联与事件历史不一致（%s → %s）", r.Source, r.Target)
		}
		delete(links, r)
	}
	if len(links) != 0 {
		return fail("INVALID_SNAPSHOT", "关联表缺少事件中记录的关联")
	}
	return nil
}

func importSnapshot(db *sql.DB, s snapshot) error {
	if err := s.validate(); err != nil {
		return err
	}
	return transact(db, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM projects)").Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fail("ALREADY_EXISTS", "目标库已有项目，导入需要新库或无项目的空库")
		}
		for _, p := range s.Projects {
			if _, err := tx.Exec("INSERT INTO projects ("+projectColumns+") VALUES (?,?,?,?)", p.Code, p.Name, p.Path, p.GitCommonDir); err != nil {
				return err
			}
		}
		for _, b := range s.Bugs {
			if err := insertBug(tx, b); err != nil {
				return err
			}
		}
		for _, e := range s.Events {
			if err := insertEvent(tx, e); err != nil {
				return err
			}
		}
		for _, r := range s.Relations {
			if err := insertRelation(tx, r); err != nil {
				return err
			}
		}
		return nil
	})
}

func newFile(path string, sqliteFile bool, write func(string) error) (destination string, err error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	paths := []string{abs}
	if sqliteFile {
		paths = append(paths, abs+"-wal", abs+"-shm", abs+"-journal")
	}
	for _, candidate := range paths {
		if _, err := os.Lstat(candidate); err == nil {
			return "", fail("ALREADY_EXISTS", "目标文件已存在：%s", candidate)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	dir, err := os.MkdirTemp(filepath.Dir(abs), ".bugctl-")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	staged := filepath.Join(dir, "snapshot")
	if err := write(staged); err != nil {
		return "", err
	}
	// Publish the completed file in one step, with atomic no-overwrite semantics.
	if err := os.Link(staged, abs); errors.Is(err, fs.ErrExist) {
		return "", fail("ALREADY_EXISTS", "目标文件已存在：%s", abs)
	} else if err != nil {
		return "", err
	}
	return abs, nil
}

func writeSnapshot(s snapshot, destination string) (string, error) {
	return newFile(destination, false, func(staged string) (err error) {
		file, err := os.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, file.Close()) }()
		if err := json.NewEncoder(file).Encode(s); err != nil {
			return err
		}
		return file.Sync()
	})
}

func copyDatabase(source, destination string) (string, error) {
	return newFile(destination, true, func(staged string) (err error) {
		db, err := connect(source, "ro")
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, db.Close()) }()
		if err := verifyDatabase(db); err != nil {
			return err
		}
		// VACUUM INTO takes a consistent SQLite snapshot, including committed WAL rows.
		if _, err := db.Exec("VACUUM INTO ?", staged); err != nil {
			return err
		}
		copyDB, err := connect(staged, "ro")
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, copyDB.Close()) }()
		if err := verifyDatabase(copyDB); err != nil {
			return err
		}
		var integrity string
		if err := copyDB.QueryRow("PRAGMA quick_check").Scan(&integrity); err != nil {
			return err
		}
		if integrity != "ok" {
			return fail("DB_FORMAT", "快照未通过 SQLite 完整性检查：%s", integrity)
		}
		var foreignKeyIssues int
		if err := copyDB.QueryRow("SELECT count(*) FROM pragma_foreign_key_check()").Scan(&foreignKeyIssues); err != nil {
			return err
		}
		if foreignKeyIssues != 0 {
			return fail("DB_FORMAT", "快照未通过 SQLite 外键检查")
		}
		file, err := os.OpenFile(staged, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, file.Close()) }()
		return file.Sync()
	})
}
