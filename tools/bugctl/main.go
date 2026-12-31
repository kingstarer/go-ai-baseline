package main

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
)

var projectCode = regexp.MustCompile("^[A-Z][A-Z0-9]{0,11}$")
var idPattern = regexp.MustCompile("^[A-Z][A-Z0-9]{0,11}-[0-9]{4,}$")

const helpText = `bugctl 1 · 本机多项目缺陷登记（JSON）
通用参数 --db PATH（优先于 BUGCTL_DB、程序目录/data/bugs.db）
  schema [--field NAME]
  project add --code DEMO --name Demo [--path DIR] | project list
  create [--project DEMO] --input FILE|- [--request-key KEY]
  list | search --keyword TEXT | stats [--group-by FIELD] [--days N]
    作用域 --project DEMO 或当前目录自动识别，全局须显式 --all-projects
    过滤 --status --module --severity --type --detected-stage --root-cause --escape-reason --prevention-type
    list/search 可用 --fields id,title,status,version --limit 20 --offset 0
  show ID | history ID（完整编号如 DEMO-0001，可附 --project DEMO 校验）
  update ID --version N --input FILE|-
  start|resolve|close|reopen|reject ID --version N [--input FILE|-]
  duplicate ID --target ID --version N
  link ID --relation same_origin|recurrence --target ID --version N
    创建和修改可附 --actor NAME --note TEXT，输入为 UTF-8 JSON 对象
  export --all-projects --out FILE | import --input FILE|-
  backup --all-projects --out FILE | restore --input FILE --db NEW_PATH
详见 README.md。错误以 JSON 输出至 stderr，退出码非零。`

func main() {
	result, err := run(os.Args[1:], os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	if err == nil {
		err = enc.Encode(result)
	}
	if err != nil {
		app, code := displayError(err)
		// stderr is the last diagnostic channel. Preserve the exit code if it is closed.
		_ = json.NewEncoder(os.Stderr).Encode(map[string]any{"error": app})
		os.Exit(code)
	}
}

func run(args []string, stdin io.Reader) (result any, err error) {
	if len(args) == 0 {
		return help(), nil
	}
	// Accept --db before or after the command.
	if args[0] == "--db" && len(args) >= 3 {
		args = append(slices.Clone(args[2:]), args[0], args[1])
	}
	if isHelp(args[0]) || len(args) > 1 && isHelp(args[1]) {
		return help(), nil
	}
	cmd, args := args[0], args[1:]
	if cmd == "project" && len(args) > 0 {
		cmd, args = "project "+args[0], args[1:]
	}
	var id string
	isChange := slices.Contains(strings.Fields("update start resolve close reopen reject duplicate link"), cmd)
	byID := cmd == "show" || cmd == "history" || isChange
	if byID {
		if len(args) == 0 || !idPattern.MatchString(args[0]) {
			return nil, fail("USAGE", "%s 后须提供完整缺陷编号，例如 DEMO-0001", cmd)
		}
		id, args = args[0], args[1:]
	}
	flags := flag.NewFlagSet(cmd, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var dbFile, explicit, field, input, out, key, group, names string
	var all bool
	var limit, offset int
	var expected int64
	var p project
	var e event
	var f filters
	isQuery := cmd == "list" || cmd == "search" || cmd == "stats"
	flags.StringVar(&dbFile, "db", "", "database")
	if isQuery || cmd == "create" || byID {
		flags.StringVar(&explicit, "project", "", "project code")
	}
	if isQuery || cmd == "export" || cmd == "backup" {
		flags.BoolVar(&all, "all-projects", false, "global scope")
	}
	if cmd == "create" || isChange {
		flags.StringVar(&e.Actor, "actor", "", "operator")
		flags.StringVar(&e.Note, "note", "", "event note")
	}
	if cmd == "create" || cmd == "import" || cmd == "restore" || isChange && cmd != "link" && cmd != "duplicate" {
		flags.StringVar(&input, "input", "-", "JSON file or stdin")
	}
	if isChange {
		flags.Int64Var(&expected, "version", 0, "expected version")
	}
	if isQuery {
		f.values = make(map[string]*string)
		for _, name := range filterFields {
			f.values[name] = flags.String(strings.ReplaceAll(name, "_", "-"), "", "exact match")
		}
		flags.IntVar(&f.days, "days", 0, "recent days")
		flags.StringVar(&f.keyword, "keyword", "", "substring")
	}
	switch cmd {
	case "schema":
		flags.StringVar(&field, "field", "", "field name")
	case "project add":
		flags.StringVar(&p.Code, "code", "", "project code")
		flags.StringVar(&p.Name, "name", "", "display name")
		flags.StringVar(&p.Path, "path", "", "directory")
	case "project list", "show", "history", "import", "restore":
	case "create":
		flags.StringVar(&key, "request-key", "", "idempotency key")
	case "list", "search":
		flags.StringVar(&names, "fields", "id,title,status,version", "columns")
		flags.IntVar(&limit, "limit", 20, "page size")
		flags.IntVar(&offset, "offset", 0, "rows to skip")
	case "stats":
		flags.StringVar(&group, "group-by", "", "dimension")
	case "duplicate", "link":
		flags.StringVar(&e.Target, "target", "", "related bug")
		if cmd == "link" {
			flags.StringVar(&e.Relation, "relation", "", "relation kind")
		} else {
			e.Relation = "duplicate"
		}
	case "export", "backup":
		flags.StringVar(&out, "out", "", "new file")
	default:
		if !isChange {
			return nil, fail("USAGE", "未知命令 %q，请查阅 --help", cmd)
		}
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return help(), nil
		}
		return nil, fail("USAGE", "%v", err)
	}
	if flags.NArg() > 0 {
		return nil, fail("USAGE", "多余参数 %q", flags.Arg(0))
	}
	if cmd == "schema" {
		if field == "" {
			names := make([]string, 0, len(readOnly))
			for _, spec := range readOnly {
				names = append(names, spec.Name)
			}
			return map[string]any{"version": 1, "required": []string{"title"}, "fields": fields, "statuses": statuses,
				"relations": relationKinds, "readonly": names, "filters": filterFields}, nil
		}
		if spec, ok := fieldIndex[field]; ok {
			return spec, nil
		}
		for _, spec := range readOnly {
			if spec.Name == field {
				return spec, nil
			}
		}
		return nil, fail("INVALID_INPUT", "未知字段 %q", field)
	}
	if dbFile == "" && flagsProvided(flags, "db") || explicit == "" && flagsProvided(flags, "project") {
		return nil, fail("USAGE", "--project 与 --db 指定时须提供值")
	}
	if all && explicit != "" {
		return nil, fail("USAGE", "--all-projects 与 --project 互斥")
	}
	if byID && explicit != "" && !strings.HasPrefix(id, explicit+"-") {
		return nil, fail("PROJECT_MISMATCH", "%s 不属于项目 %s", id, explicit)
	}
	if isChange && expected < 1 {
		return nil, fail("USAGE", "请用 show 读取缺陷后提供 --version N")
	}
	if cmd == "link" || cmd == "duplicate" {
		if !idPattern.MatchString(e.Target) || e.Target == id || cmd == "link" && e.Relation != "same_origin" && e.Relation != "recurrence" {
			return nil, fail("INVALID_INPUT", "需要不同的有效 --target 编号，link 还须指定 --relation same_origin 或 recurrence")
		}
	}
	if cmd == "search" && strings.TrimSpace(f.keyword) == "" {
		return nil, fail("USAGE", "search 需要 --keyword")
	}
	if cmd == "export" || cmd == "backup" {
		if !all || strings.TrimSpace(out) == "" {
			return nil, fail("USAGE", "%s 需要 --all-projects 和 --out 新文件", cmd)
		}
	}
	if cmd == "restore" {
		if dbFile == "" || input == "-" || input == "" {
			return nil, fail("USAGE", "restore 需要 --input 已有快照 和 --db 新库路径")
		}
		path, err := copyDatabase(input, dbFile)
		return map[string]any{"restored": path}, err
	}
	if cmd == "create" && flagsProvided(flags, "request-key") && (strings.TrimSpace(key) == "" || len(key) > 256) {
		return nil, fail("INVALID_INPUT", "请求键须非空且不超过 256 字节")
	}
	var s snapshot
	if cmd == "import" || cmd == "create" || cmd == "update" || flagsProvided(flags, "input") {
		data, err := readInput(input, stdin)
		if err != nil {
			return nil, err
		}
		if cmd == "import" {
			if err := decodeJSON(data, &s); err != nil {
				return nil, err
			}
		} else {
			if err := decodeJSON(data, &e.Changes); err != nil {
				return nil, err
			}
			if len(e.Changes) == 0 || cmd == "create" && e.Changes["title"] == nil {
				return nil, fail("INVALID_INPUT", "需要非空字段对象，创建时须提供 title")
			}
			if err := validatePatch(e.Changes); err != nil {
				return nil, err
			}
		}
	}
	path, err := dbPath(dbFile)
	if err != nil {
		return nil, err
	}
	if cmd == "backup" {
		file, err := copyDatabase(path, out)
		return map[string]any{"backup": file}, err
	}
	db, err := openStore(path)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	if (cmd == "create" || isQuery) && !all {
		f.project, err = selectProject(db, explicit)
		if err != nil {
			return nil, err
		}
	}
	switch cmd {
	case "project add":
		return addProject(db, p)
	case "project list":
		return projects(db)
	case "create":
		b, replayed, err := createBug(db, f.project, key, e)
		return summary(b, replayed), err
	case "list", "search":
		columns := strings.Split(names, ",")
		for i, name := range columns {
			columns[i] = strings.TrimSpace(name)
		}
		return listBugs(db, f, columns, limit, offset)
	case "stats":
		return stats(db, f, group)
	case "show", "history":
		return showBug(db, id, cmd == "history")
	case "export":
		s, err := exportSnapshot(db)
		if err != nil {
			return nil, err
		}
		file, err := writeSnapshot(s, out)
		return snapshotSummary(s, file), err
	case "import":
		return snapshotSummary(s, path), importSnapshot(db, s)
	default:
		e.BugID, e.Action = id, cmd
		b, replayed, err := changeBug(db, e, expected)
		return summary(b, replayed), err
	}
}

func snapshotSummary(s snapshot, path string) map[string]any {
	return map[string]any{"file": path, "version": s.Version, "projects": len(s.Projects), "bugs": len(s.Bugs), "events": len(s.Events), "relations": len(s.Relations)}
}

func isHelp(arg string) bool { return arg == "--help" || arg == "-h" || arg == "help" }

func help() map[string]any {
	return map[string]any{"help": strings.Split(helpText, "\n"), "version": 1}
}

func flagsProvided(flags *flag.FlagSet, name string) bool {
	var found bool
	flags.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}

func readInput(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

func summary(b bug, replayed bool) map[string]any {
	result := map[string]any{"id": b.ID, "version": b.Version, "status": b.Status, "title": b.Fields["title"]}
	if replayed {
		result["replayed"] = true
	}
	return result
}
