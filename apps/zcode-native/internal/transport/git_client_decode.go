package transport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"zcode-native/internal/contracts"
)

// Go 零值不能区分缺字段与 false/0，指针也不能区分缺字段与显式 null。
// 先按共享 wire schema 校验存在性/类型，再投影到 contracts；不能用损坏 DTO 伪造空事实。
type gitWireRule struct {
	kind        string
	optional    bool
	nullable    bool
	nonempty    bool
	nonnegative bool
	fields      map[string]gitWireRule
	element     *gitWireRule
	enum        []string
	allowExtra  bool
}

func gitWireObject(fields map[string]gitWireRule) gitWireRule {
	return gitWireRule{kind: "object", fields: fields}
}

func gitWireArray(element gitWireRule) gitWireRule {
	return gitWireRule{kind: "array", element: &element}
}

func gitWireEnum(values ...string) gitWireRule {
	return gitWireRule{kind: "string", enum: values}
}

func gitWireOptional(rule gitWireRule) gitWireRule { rule.optional = true; return rule }
func gitWireNullable(rule gitWireRule) gitWireRule { rule.nullable = true; return rule }

var (
	gitWireString     = gitWireRule{kind: "string"}
	gitWireName       = gitWireRule{kind: "string", nonempty: true}
	gitWireBool       = gitWireRule{kind: "boolean"}
	gitWireCount      = gitWireRule{kind: "integer", nonnegative: true}
	gitWireTime       = gitWireNullable(gitWireRule{kind: "integer"})
	gitWireNullString = gitWireNullable(gitWireString)
)

func gitDecode[T any](raw json.RawMessage, rule gitWireRule) (T, error) {
	var result T
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return result, fmt.Errorf("%w: 解析 Git DTO 失败: %v", contracts.ErrProtocol, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return result, fmt.Errorf("%w: Git DTO 包含尾随数据", contracts.ErrProtocol)
	}
	if err := rule.validate(value, "$", true); err != nil {
		return result, fmt.Errorf("%w: %v", contracts.ErrProtocol, err)
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		var zero T
		return zero, fmt.Errorf("%w: 投影 Git DTO 失败: %v", contracts.ErrProtocol, err)
	}
	return result, nil
}

func (rule gitWireRule) validate(value any, path string, present bool) error {
	if !present {
		if rule.optional {
			return nil
		}
		return fmt.Errorf("Git DTO 缺少 %s", path)
	}
	if value == nil {
		if rule.nullable {
			return nil
		}
		return fmt.Errorf("Git DTO %s 不允许 null", path)
	}
	switch rule.kind {
	case "object":
		object, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("Git DTO %s 必须是对象", path)
		}
		for field, child := range rule.fields {
			item, exists := object[field]
			if err := child.validate(item, path+"."+field, exists); err != nil {
				return err
			}
		}
		if !rule.allowExtra {
			for field := range object {
				if _, exists := rule.fields[field]; !exists {
					return fmt.Errorf("Git DTO %s 包含未知字段", path)
				}
			}
		}
	case "array":
		items, ok := value.([]any)
		if !ok {
			return fmt.Errorf("Git DTO %s 必须是数组", path)
		}
		for i, item := range items {
			if err := rule.element.validate(item, fmt.Sprintf("%s[%d]", path, i), true); err != nil {
				return err
			}
		}
	case "string":
		text, ok := value.(string)
		if !ok || (rule.nonempty && strings.TrimSpace(text) == "") {
			return fmt.Errorf("Git DTO %s 字符串无效", path)
		}
		if len(rule.enum) > 0 {
			for _, allowed := range rule.enum {
				if text == allowed {
					return nil
				}
			}
			return fmt.Errorf("Git DTO %s 枚举无效", path)
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("Git DTO %s 必须是布尔值", path)
		}
	case "integer":
		number, ok := value.(json.Number)
		if !ok {
			return fmt.Errorf("Git DTO %s 必须是数字", path)
		}
		parsed, err := strconv.ParseFloat(string(number), 64)
		if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || math.Trunc(parsed) != parsed || math.Abs(parsed) > 9007199254740991 || (rule.nonnegative && parsed < 0) {
			return fmt.Errorf("Git DTO %s 必须是有限%s整数", path, map[bool]string{true: "非负", false: ""}[rule.nonnegative])
		}
	default:
		return fmt.Errorf("未知 Git wire schema 类型")
	}
	return nil
}

func gitValidateChanges(changes []contracts.GitFileChange, source contracts.GitSourceID) error {
	for _, change := range changes {
		if err := change.Validate(); err != nil {
			return err
		}
		if change.IsStaged != (change.Section == "staged") || change.IsUntracked != (change.Section == "untracked") || change.IsConflicted != (change.Section == "conflicted") {
			return fmt.Errorf("Git 文件变更标记与 section 不一致")
		}
		valid := false
		switch source {
		case contracts.GitSourceStaged:
			valid = change.Section == "staged"
		case contracts.GitSourceUnstaged:
			valid = change.Section == "unstaged" || change.Section == "untracked" || change.Section == "conflicted"
		case contracts.GitSourceBranch:
			valid = change.Section == "branch"
		case contracts.GitSourceLastTurn:
			valid = change.Section == "last-turn"
		}
		if !valid {
			return fmt.Errorf("Git 文件变更不属于请求 source")
		}
	}
	return nil
}
