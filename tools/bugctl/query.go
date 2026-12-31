package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const projectColumns = "code, name, path, git_common_dir"

func scanProject(row rowScanner) (p project, err error) {
	err = row.Scan(&p.Code, &p.Name, &p.Path, &p.GitCommonDir)
	return
}

func collect[T any](r reader, query string, scan func(rowScanner) (T, error), args ...any) ([]T, error) {
	rows, err := r.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close() // rows.Err reports errors on exhaustion, early returns preserve the scan error.
	items := make([]T, 0)
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func projects(r reader) ([]project, error) {
	return collect(r, "SELECT "+projectColumns+" FROM projects ORDER BY code", scanProject)
}

func canonicalPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func gitCommonDir(path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "-C", path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	// Resolve the repository at path even when the caller has a Git override.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		return strings.HasPrefix(strings.ToUpper(entry), "GIT_")
	})
	out, err := cmd.Output()
	if err != nil {
		// Git is optional. An ordinary directory is matched by its registered path.
		return ""
	}
	commonDir, err := canonicalPath(strings.TrimRight(string(out), "\r\n"))
	if err != nil {
		return "" // A missing Git directory cannot be used for worktree matching.
	}
	return commonDir
}

func equalPath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func underPath(base, path string) bool {
	rel, err := filepath.Rel(base, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func addProject(db *sql.DB, p project) (project, error) {
	if !projectCode.MatchString(p.Code) || strings.TrimSpace(p.Name) == "" {
		return p, fail("INVALID_INPUT", "项目短码须为 1 至 12 位大写字母或数字，以字母开头，并提供非空名称")
	}
	if p.Path != "" {
		path, err := canonicalPath(p.Path)
		if err != nil {
			return p, fail("INVALID_INPUT", "登记路径不可读：%v", err)
		}
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			return p, fail("INVALID_INPUT", "登记路径须为已存在的目录")
		}
		p.Path, p.GitCommonDir = path, gitCommonDir(path)
	}
	result, err := db.Exec("INSERT INTO projects ("+projectColumns+") VALUES (?,?,?,?) ON CONFLICT(code) DO NOTHING",
		p.Code, p.Name, p.Path, p.GitCommonDir)
	if err != nil {
		return p, err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		err = fail("ALREADY_EXISTS", "项目 %s 已登记", p.Code)
	}
	return p, err
}

func selectProject(db *sql.DB, explicit string) (string, error) {
	if explicit != "" {
		if !projectCode.MatchString(explicit) {
			return "", fail("INVALID_INPUT", "无效项目短码 %q", explicit)
		}
		_, err := scanProject(db.QueryRow("SELECT "+projectColumns+" FROM projects WHERE code=?", explicit))
		if errors.Is(err, sql.ErrNoRows) {
			return "", fail("NOT_FOUND", "项目 %s 尚未登记，可用 project add 登记", explicit)
		}
		return explicit, err
	}
	pList, err := projects(db)
	if err != nil {
		return "", err
	}
	cwd, err := canonicalPath(".")
	if err != nil {
		return "", err
	}
	gitDir := gitCommonDir(cwd)
	var matches []string
	for _, p := range pList {
		if p.Path != "" && underPath(p.Path, cwd) || gitDir != "" && equalPath(p.GitCommonDir, gitDir) {
			matches = append(matches, p.Code)
		}
	}
	switch len(matches) {
	case 0:
		return "", fail("PROJECT_REQUIRED", "当前目录无法识别项目，请指定 --project 或登记路径")
	case 1:
		return matches[0], nil
	default:
		return "", fail("AMBIGUOUS_PROJECT", "当前目录匹配多个项目（%s），请指定 --project", strings.Join(matches, ", "))
	}
}

func scanEvent(row rowScanner) (e event, err error) {
	var data string
	if err = row.Scan(&data); err == nil {
		err = json.Unmarshal([]byte(data), &e)
	}
	return
}

func scanRelation(row rowScanner) (r relation, err error) {
	err = row.Scan(&r.Source, &r.Target, &r.Kind, &r.CreatedAt)
	return
}

func readTransaction(db *sql.DB) (*sql.Tx, error) {
	return db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
}

func showBug(db *sql.DB, id string, historyOnly bool) (any, error) {
	tx, err := readTransaction(db)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // Read-only snapshot, no changes to roll back.
	b, err := getBug(tx, id)
	if err != nil {
		return nil, err
	}
	events, err := collect(tx, "SELECT payload FROM bug_events WHERE bug_id=? ORDER BY version", scanEvent, id)
	if err != nil {
		return nil, err
	}
	if historyOnly {
		return events, nil
	}
	relations, err := collect(tx, "SELECT source, target, kind, created_at FROM bug_relations WHERE source=? OR target=? ORDER BY kind, source, target", scanRelation, id, id)
	if err != nil {
		return nil, err
	}
	view := b.view()
	view["history"], view["relations"] = events, relations
	return view, nil
}

var filterFields = []string{"status", "module", "severity", "type", "detected_stage", "root_cause", "escape_reason", "prevention_type"}

func fieldSQL(field string) string {
	if field == "project" || field == "status" {
		return field
	}
	return "json_extract(fields, '$." + field + "')"
}

type filters struct {
	project string
	values  map[string]*string
	keyword string
	days    int
}

func (f filters) sql(effectiveOnly bool) (string, []any, error) {
	var conditions []string
	var args []any
	if f.project != "" {
		conditions = append(conditions, "project=?")
		args = append(args, f.project)
	}
	if effectiveOnly {
		conditions = append(conditions, "status NOT IN ('rejected','duplicate')")
	}
	for _, name := range filterFields {
		value := *f.values[name]
		if value == "" {
			continue
		}
		choices := fieldIndex[name].Values
		if name == "status" {
			choices = statuses
		}
		if len(choices) > 0 && !slices.Contains(choices, value) {
			return "", nil, fail("INVALID_INPUT", "%s=%q 超出 schema 枚举", name, value)
		}
		expr := fieldSQL(name)
		if value == "unknown" && len(choices) > 0 {
			expr = "COALESCE(" + expr + ",'unknown')"
		}
		conditions = append(conditions, expr+"=?")
		args = append(args, value)
	}
	if f.days < 0 || f.days > 36500 {
		return "", nil, fail("INVALID_INPUT", "--days 范围为 0 至 36500")
	}
	if f.days != 0 {
		conditions = append(conditions, "created_at>=?")
		args = append(args, time.Now().UTC().AddDate(0, 0, -f.days).Format(timeLayout))
	}
	if f.keyword != "" {
		conditions = append(conditions, "(instr(lower(id),lower(?))>0 OR EXISTS (SELECT 1 FROM json_each(bugs.fields) WHERE instr(lower(value),lower(?))>0))")
		args = append(args, f.keyword, f.keyword)
	}
	if len(conditions) == 0 {
		return "", args, nil
	}
	return " WHERE " + strings.Join(conditions, " AND "), args, nil
}

func listBugs(db *sql.DB, f filters, names []string, limit, offset int) (any, error) {
	for _, name := range names {
		if _, ok := fieldIndex[name]; !ok && !slices.ContainsFunc(readOnly, func(spec fieldSpec) bool { return name == spec.Name }) {
			return nil, fail("INVALID_INPUT", "未知输出字段 %q", name)
		}
	}
	if limit < 1 || limit > 1000 || offset < 0 {
		return nil, fail("INVALID_INPUT", "--limit 范围为 1 至 1000，--offset 必须非负")
	}
	where, args, err := f.sql(false)
	if err != nil {
		return nil, err
	}
	bugs, err := collect(db, "SELECT "+bugColumns+" FROM bugs"+where+" ORDER BY created_at DESC, project, number DESC LIMIT ? OFFSET ?", scanBug, append(args, limit, offset)...)
	if err != nil {
		return nil, err
	}
	result := make([]map[string]any, 0, len(bugs))
	for _, b := range bugs {
		view := b.view()
		item := make(map[string]any, len(names))
		for _, name := range names {
			item[name] = view[name]
		}
		result = append(result, item)
	}
	return result, nil
}

type countItem struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

func stats(db *sql.DB, f filters, group string) (any, error) {
	result := map[string]any{"excludes": []string{"rejected", "duplicate"}, "time_basis": "created_at"}
	where, args, err := f.sql(true)
	if err != nil {
		return nil, err
	}
	var total int64
	if group == "" {
		if err := db.QueryRow("SELECT COUNT(*) FROM bugs"+where, args...).Scan(&total); err != nil {
			return nil, err
		}
	} else {
		if group != "project" && !slices.Contains(filterFields, group) {
			return nil, fail("INVALID_INPUT", "不支持按 %q 分组", group)
		}
		expr := "COALESCE(NULLIF(" + fieldSQL(group) + ",''),'unknown')"
		items, err := collect(db, "SELECT "+expr+" AS bucket, COUNT(*) FROM bugs"+where+" GROUP BY bucket ORDER BY COUNT(*) DESC, bucket",
			func(row rowScanner) (item countItem, err error) {
				err = row.Scan(&item.Value, &item.Count)
				return
			}, args...)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			total += item.Count
		}
		result["group_by"], result["groups"] = group, items
	}
	result["total"] = total
	return result, nil
}
