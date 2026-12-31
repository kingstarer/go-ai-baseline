package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const timeLayout = "2006-01-02T15:04:05.000000000Z"

var statuses = strings.Fields("open in_progress resolved closed rejected duplicate")
var relationKinds = strings.Fields("duplicate same_origin recurrence")
var readOnly = []fieldSpec{
	{"id", "完整缺陷编号", nil},
	{"project", "项目短码", nil},
	{"status", "由命令流转", statuses},
	{"version", "记录版本，每次变更递增", nil},
	{"created_at", "UTC 登记时间", nil},
	{"updated_at", "UTC 最后变更时间", nil},
}

type appError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *appError) Error() string { return e.Message }

func fail(code, format string, args ...any) error {
	return &appError{Code: code, Message: fmt.Sprintf(format, args...)}
}

type fieldSpec struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Values      []string `json:"values,omitempty"`
}

var fields = []fieldSpec{
	{"title", "标题，创建必填", nil},
	{"description", "缺陷描述与复现信息", nil},
	{"expected", "预期结果", nil},
	{"actual", "实际结果", nil},
	{"module", "业务模块", nil},
	{"severity", "严重度", strings.Fields("critical high medium low unknown")},
	{"type", "缺陷类型", strings.Fields("logic boundary null_handling concurrency transaction resource permission contract database compatibility performance ui configuration other unknown")},
	{"detected_stage", "发现阶段", strings.Fields("requirement development review unit_test integration_test system_test acceptance production other unknown")},
	{"detected_by", "发现者", nil},
	{"detected_environment", "发现时环境", nil},
	{"detected_version", "发现时版本", nil},
	{"detected_commit", "发现时提交", nil},
	{"detected_at", "发现时间，RFC3339", nil},
	{"root_cause", "根因分类", strings.Fields("implementation design requirement interface data configuration environment process other unknown")},
	{"root_cause_detail", "根因说明", nil},
	{"escape_reason", "漏检原因", strings.Fields("missing_rule missing_test weak_assertion check_skipped review_missed environment_gap requirement_gap unknown")},
	{"escape_detail", "漏检说明", nil},
	{"prevention_type", "防复发方式", strings.Fields("automated_test static_check review_rule monitoring documentation design_change other unknown")},
	{"prevention_action", "防复发措施", nil},
	{"fixed_by", "修复人", nil},
	{"fix_commit", "修复提交", nil},
	{"regression_case", "回归用例", nil},
	{"verified_by", "验证者", nil},
	{"verification_detail", "验证结果与证据", nil},
}

var fieldIndex = func() map[string]fieldSpec {
	index := make(map[string]fieldSpec, len(fields))
	for _, f := range fields {
		index[f.Name] = f
	}
	return index
}()

type project struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	Path         string `json:"path,omitempty"`
	GitCommonDir string `json:"git_common_dir,omitempty"`
}

type bug struct {
	ID          string            `json:"id"`
	Project     string            `json:"project"`
	Number      int64             `json:"number"`
	Status      string            `json:"status"`
	Version     int64             `json:"version"`
	CreatedAt   string            `json:"created_at"`
	UpdatedAt   string            `json:"updated_at"`
	Fields      map[string]string `json:"fields"`
	RequestKey  string            `json:"request_key,omitempty"`
	RequestHash string            `json:"request_hash,omitempty"`
}

type patch map[string]*string

type event struct {
	BugID      string `json:"bug_id"`
	Version    int64  `json:"version"`
	Action     string `json:"action"`
	FromStatus string `json:"from_status,omitempty"`
	ToStatus   string `json:"to_status"`
	At         string `json:"at"`
	Actor      string `json:"actor,omitempty"`
	Note       string `json:"note,omitempty"`
	Changes    patch  `json:"changes,omitempty"`
	Target     string `json:"target,omitempty"`
	Relation   string `json:"relation,omitempty"`
}

type relation struct {
	Source    string `json:"source"`
	Target    string `json:"target"`
	Kind      string `json:"kind"`
	CreatedAt string `json:"created_at"`
}

func decodeJSON(data []byte, target any) error {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(data) {
		return fail("INVALID_INPUT", "JSON 必须采用 UTF-8 编码")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fail("INVALID_INPUT", "JSON 读取失败：%v", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return fail("INVALID_INPUT", "输入必须只包含一个 JSON 值")
	}
	return nil
}

func validatePatch(changes patch) error {
	for name, value := range changes {
		spec, ok := fieldIndex[name]
		if !ok {
			return fail("INVALID_INPUT", "未知缺陷字段 %q，可用 schema 查询", name)
		}
		if name == "title" && (value == nil || strings.TrimSpace(*value) == "") {
			return fail("INVALID_INPUT", "title 不能为空")
		}
		if value == nil {
			continue
		}
		if len(spec.Values) > 0 && !slices.Contains(spec.Values, *value) {
			return fail("INVALID_INPUT", "%s=%q 超出 schema 枚举", name, *value)
		}
		if name == "detected_at" {
			if _, err := time.Parse(time.RFC3339Nano, *value); err != nil {
				return fail("INVALID_INPUT", "detected_at 必须为 RFC3339 时间")
			}
		}
	}
	return nil
}

func applyPatch(values map[string]string, changes patch) {
	for name, value := range changes {
		if value == nil {
			delete(values, name)
		} else {
			values[name] = *value
		}
	}
}

func (b bug) view() map[string]any {
	result := make(map[string]any, len(b.Fields)+6)
	for name, value := range b.Fields {
		result[name] = value
	}
	result["id"] = b.ID
	result["project"] = b.Project
	result["status"] = b.Status
	result["version"] = b.Version
	result["created_at"] = b.CreatedAt
	result["updated_at"] = b.UpdatedAt
	return result
}

func nextStatus(action, status string) (string, bool) {
	active := status == "open" || status == "in_progress"
	switch action {
	case "update", "link":
		return status, slices.Contains(statuses, status)
	case "start":
		return "in_progress", status == "open"
	case "resolve":
		return "resolved", active
	case "close":
		return "closed", status == "resolved"
	case "reopen":
		return "open", status == "resolved" || status == "closed"
	case "reject":
		return "rejected", active || status == "resolved"
	case "duplicate":
		return "duplicate", active || status == "resolved"
	}
	return "", false
}

func utcNow() string { return time.Now().UTC().Format(timeLayout) }

func formatID(code string, number int64) string { return fmt.Sprintf("%s-%04d", code, number) }
