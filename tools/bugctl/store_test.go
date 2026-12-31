package main

import (
	"database/sql"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func requireCode(t *testing.T, err error, expected string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s, got success", expected)
	}
	if actual, _ := displayError(err); actual.Code != expected {
		t.Fatalf("expected %s, got %s: %v", expected, actual.Code, err)
	}
}

func call(t *testing.T, input string, args ...string) any {
	t.Helper()
	result, err := run(args, strings.NewReader(input))
	if err != nil {
		t.Fatalf("run %v: %v", args, err)
	}
	return result
}

func TestLifecycleAndSnapshots(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "中文 查验#.db")
	t.Setenv("BUGCTL_DB", db)
	call(t, "", "project", "add", "--code", "DEMO", "--name", "Demo")
	call(t, "", "project", "add", "--code", "APP", "--name", "SampleApp")
	payload := "\ufeff" + `{"title":"线程上下文","type":"concurrency","escape_reason":"missing_test","detected_stage":"acceptance"}`
	created := call(t, payload, "create", "--project", "DEMO", "--request-key", "repro-1").(map[string]any)
	if created["id"] != "DEMO-0001" || created["version"] != int64(1) {
		t.Fatal(created)
	}
	other := call(t, `{"title":"隔离"}`, "create", "--project", "APP").(map[string]any)
	if other["id"] != "APP-0001" {
		t.Fatal(other)
	}
	call(t, "", "start", "DEMO-0001", "--version", "1", "--actor", "研发")
	call(t, `{"fix_commit":"synthetic-1","regression_case":"首次回归"}`, "resolve", "DEMO-0001", "--version", "2", "--input", "-")
	call(t, `{"verification_detail":"复验失败"}`, "reopen", "DEMO-0001", "--version", "3", "--input", "-")
	call(t, `{"fix_commit":"synthetic-2","regression_case":"二次回归"}`, "resolve", "DEMO-0001", "--version", "4", "--input", "-")
	call(t, `{"verified_by":"测试","verification_detail":"复验通过"}`, "close", "DEMO-0001", "--version", "5", "--input", "-")
	replayed := call(t, payload, "create", "--project", "DEMO", "--request-key", "repro-1").(map[string]any)
	if replayed["id"] != created["id"] || replayed["replayed"] != true || replayed["version"] != int64(6) {
		t.Fatal(replayed)
	}
	_, err := run([]string{"update", "DEMO-0001", "--version", "1"}, strings.NewReader(`{"title":"过期覆盖"}`))
	requireCode(t, err, "VERSION_CONFLICT")
	_, err = run([]string{"show", "DEMO-0001", "--project", "APP"}, strings.NewReader(""))
	requireCode(t, err, "PROJECT_MISMATCH")
	call(t, `{"title":"同一问题"}`, "create", "--project", "DEMO")
	call(t, `{"title":"无效问题"}`, "create", "--project", "DEMO")
	call(t, "", "duplicate", "DEMO-0002", "--target", "DEMO-0001", "--version", "1")
	dup := call(t, "", "duplicate", "DEMO-0002", "--target", "DEMO-0001", "--version", "2").(map[string]any)
	if dup["replayed"] != true || dup["version"] != int64(2) {
		t.Fatal(dup)
	}
	call(t, "", "reject", "DEMO-0003", "--version", "1")
	call(t, "", "link", "DEMO-0001", "--target", "APP-0001", "--relation", "same_origin", "--version", "6")
	link := call(t, "", "link", "APP-0001", "--target", "DEMO-0001", "--relation", "same_origin", "--version", "1").(map[string]any)
	if link["replayed"] != true || link["version"] != int64(1) {
		t.Fatal(link)
	}
	call(t, "", "link", "DEMO-0001", "--target", "DEMO-0002", "--relation", "recurrence", "--version", "7")
	result := call(t, "", "search", "--keyword", "线程", "--project", "DEMO", "--fields", "id,title").([]map[string]any)
	if len(result) != 1 || !maps.Equal(result[0], map[string]any{"id": "DEMO-0001", "title": "线程上下文"}) {
		t.Fatal(result)
	}
	stats := call(t, "", "stats", "--all-projects", "--days", "30", "--group-by", "type").(map[string]any)
	if stats["total"] != int64(2) || !slices.Equal(stats["groups"].([]countItem), []countItem{{"concurrency", 1}, {"unknown", 1}}) {
		t.Fatal(stats)
	}
	exportPath := filepath.Join(dir, "data.json")
	call(t, "", "export", "--all-projects", "--out", exportPath)
	importPath := filepath.Join(dir, "imported.db")
	call(t, "", "import", "--db", importPath, "--input", exportPath)
	_, err = run([]string{"import", "--db", importPath, "--input", exportPath}, strings.NewReader(""))
	requireCode(t, err, "ALREADY_EXISTS")
	imported := call(t, payload, "create", "--db", importPath, "--project", "DEMO", "--request-key", "repro-1").(map[string]any)
	if imported["replayed"] != true || imported["version"] != int64(8) {
		t.Fatal(imported)
	}
	backupPath := filepath.Join(dir, "backup.db")
	copyPath := filepath.Join(dir, "restored.db")
	call(t, "", "backup", "--all-projects", "--out", backupPath)
	call(t, "", "restore", "--db", copyPath, "--input", backupPath)
	for _, path := range []string{importPath, copyPath} {
		info := call(t, "", "show", "DEMO-0001", "--db", path).(map[string]any)
		history := info["history"].([]event)
		if len(history) != 8 || history[3].Action != "reopen" || *history[2].Changes["fix_commit"] != "synthetic-1" || info["fix_commit"] != "synthetic-2" || info["status"] != "closed" || len(info["relations"].([]relation)) != 3 {
			t.Fatal(info)
		}
	}
}

func TestInvalidInputsAndImportRollback(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "fixture.db")
	t.Setenv("BUGCTL_DB", dbPath)
	for _, input := range []string{"null", "[]", "{}", `{"title":"safe","status":"closed"}`, `{"title":"safe","type":"bogus"}`, `{"title":"safe"} {}`, "\xff"} {
		_, err := run([]string{"create", "--project", "DEMO"}, strings.NewReader(input))
		requireCode(t, err, "INVALID_INPUT")
	}
	if _, err := os.Stat(dbPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid inputs must be rejected before opening the DB: %v", err)
	}
	db, err := openStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := utcNow()
	title := "合成"
	e := event{BugID: "DEMO-0001", Version: 1, Action: "create", ToStatus: "open", At: now, Changes: patch{"title": &title}}
	hash, err := createHash(e)
	if err != nil {
		t.Fatal(err)
	}
	b := bug{ID: e.BugID, Project: "DEMO", Number: 1, Status: "open", Version: 1, CreatedAt: now, UpdatedAt: now, Fields: map[string]string{"title": title}, RequestKey: "same-key", RequestHash: hash}
	b2, e2 := b, e
	b2.Number, b2.ID, e2.BugID = 2, "DEMO-0002", "DEMO-0002"
	s := snapshot{snapshotFormat, 1, []project{{Code: "DEMO", Name: "合成"}}, []bug{b, b2}, []event{e, e2}, []relation{}}
	if err := s.validate(); err != nil {
		t.Fatal(err)
	}
	if err := importSnapshot(db, s); err == nil {
		t.Fatal("import should fail on request key collision")
	}
	if pp, err := projects(db); err != nil || len(pp) != 0 {
		t.Fatalf("import did not roll back: %v %v", pp, err)
	}
	s.Bugs[1].RequestKey = "other-key"
	if err := importSnapshot(db, s); err != nil {
		t.Fatal(err)
	}
	_, err = getBug(db, "DEMO-0003")
	requireCode(t, err, "NOT_FOUND")
}

func TestOnlineBackupReadsCommittedWAL(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "live.db")
	destination := filepath.Join(dir, "snapshot.db")
	db, err := openStore(source)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := addProject(db, project{Code: "DEMO", Name: "合成"}); err != nil {
		t.Fatal(err)
	}
	title := "已提交的 WAL 缺陷"
	if _, _, err := createBug(db, "DEMO", "", event{Changes: patch{"title": &title}}); err != nil {
		t.Fatal(err)
	}
	if wal, err := os.Stat(source + "-wal"); err != nil || wal.Size() == 0 {
		t.Fatalf("live WAL missing: %v", err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("INSERT INTO projects VALUES ('APP','未提交','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := copyDatabase(source, destination); err != nil {
		t.Fatal(err)
	}
	copy, err := openStore(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer copy.Close()
	if b, err := getBug(copy, "DEMO-0001"); err != nil || b.Fields["title"] != title {
		t.Fatalf("committed defect missing: %v %v", b, err)
	}
	if _, err := scanProject(copy.QueryRow("SELECT " + projectColumns + " FROM projects WHERE code='APP'")); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("uncommitted data leaked: %v", err)
	}
	_, err = copyDatabase(source, destination)
	requireCode(t, err, "ALREADY_EXISTS")
}
