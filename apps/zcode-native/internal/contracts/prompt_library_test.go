package contracts

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func promptFloat(value float64) *float64 { return &value }
func promptString(value string) *string  { return &value }

func promptSummaryFixture() PromptTemplateSummary {
	return PromptTemplateSummary{
		ID:             "pl_1",
		Title:          "Fix login",
		ContentPreview: "Please fix the login flow",
		Tags:           []string{"bug", "auth"},
		Alias:          promptString("login"),
		Pinned:         true,
		LastUsedAt:     promptFloat(1700000000000),
		CreatedAt:      1690000000000,
		UpdatedAt:      1695000000000,
	}
}

func TestPromptLibraryListResultDecodeAndValidate(t *testing.T) {
	raw := `{
	  "items": [{
	    "id": "pl_1", "title": "Fix login", "contentPreview": "Please fix",
	    "tags": ["bug"], "alias": "login", "pinned": true,
	    "lastUsedAt": 1700000000000, "createdAt": 1690000000000, "updatedAt": 1695000000000
	  }],
	  "warning": {"code": "corrupt-recovered", "message": "restored"},
	  "readOnly": false
	}`
	var result PromptLibraryListResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	if err := result.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 1 || result.Items[0].Alias == nil || *result.Items[0].Alias != "login" {
		t.Fatalf("摘要解码错误: %+v", result)
	}
	if result.Warning == nil || result.Warning.Code != PromptWarningCorruptRecovered {
		t.Fatalf("警告解码错误: %+v", result.Warning)
	}
}

func TestPromptLibraryWarningValidation(t *testing.T) {
	if err := (PromptLibraryWarning{Code: PromptWarningUnsupportedVersion, Message: "newer"}).Validate(); err == nil {
		t.Fatal("unsupported-version 警告缺少 version 应被拒绝")
	}
	if err := (PromptLibraryWarning{Code: PromptWarningUnsupportedVersion, Message: "newer", Version: promptInt(2)}).Validate(); err != nil {
		t.Fatalf("合法警告被拒绝: %v", err)
	}
	if err := (PromptLibraryWarning{Code: "bogus", Message: "x"}).Validate(); err == nil {
		t.Fatal("未知警告码应被拒绝")
	}
}

func promptInt(value int) *int { return &value }

func TestPromptLibraryMutationResultValidateUnion(t *testing.T) {
	item := PromptTemplate{
		ID: "pl_1", Title: "Fix login", Content: "Please fix", Tags: []string{"bug"},
		Alias: promptString("login"), CreatedAt: 1, UpdatedAt: 2,
	}
	if err := (PromptLibraryMutationResult{Ok: true, Item: &item}).Validate(); err != nil {
		t.Fatalf("合法成功结果被拒绝: %v", err)
	}
	if err := (PromptLibraryMutationResult{Ok: true}).Validate(); err == nil {
		t.Fatal("成功结果缺少 item 应被拒绝")
	}
	if err := (PromptLibraryMutationResult{Ok: true}).ValidateWithoutItem(); err != nil {
		t.Fatalf("remove/reset 成功结果允许不带 item: %v", err)
	}
	if err := (PromptLibraryMutationResult{Ok: true, Item: &item, Reason: PromptFailureConflict}).Validate(); err == nil {
		t.Fatal("成功结果携带 reason 应被拒绝")
	}
	if err := (PromptLibraryMutationResult{Ok: false, Reason: PromptFailureAliasConflict}).Validate(); err != nil {
		t.Fatalf("已知失败 reason 被拒绝: %v", err)
	}
	if err := (PromptLibraryMutationResult{Ok: false, Reason: "bogus"}).Validate(); err == nil {
		t.Fatal("未知 reason 应被拒绝")
	}
	current := promptSummaryFixture()
	if err := (PromptLibraryMutationResult{Ok: false, Reason: PromptFailureConflict, Current: &current}).Validate(); err != nil {
		t.Fatalf("冲突 current 被拒绝: %v", err)
	}
}

func TestPromptTemplateValidationTimestampsAndAlias(t *testing.T) {
	base := PromptTemplate{ID: "pl_1", Title: "T", Content: "C", Tags: []string{}, CreatedAt: 1, UpdatedAt: 2}
	if err := base.Validate(); err != nil {
		t.Fatalf("合法模板被拒绝: %v", err)
	}
	zero := base
	zero.CreatedAt = 0
	if err := zero.Validate(); err == nil {
		t.Fatal("createdAt 为 0 应被拒绝")
	}
	negative := base
	negative.LastUsedAt = promptFloat(-1)
	if err := negative.Validate(); err == nil {
		t.Fatal("负 lastUsedAt 应被拒绝")
	}
	upperAlias := base
	upperAlias.Alias = promptString("Login")
	if err := upperAlias.Validate(); err == nil {
		t.Fatal("大写别名应被拒绝")
	}
	invalidAlias := base
	invalidAlias.Alias = promptString("bad alias")
	if err := invalidAlias.Validate(); err == nil {
		t.Fatal("含空格别名应被拒绝")
	}
}

func TestNormalizePromptTemplateInput(t *testing.T) {
	input := PromptTemplateInput{
		Title:   "  Fix login  ",
		Content: "line1\r\nline2\n",
		Tags:    []string{" bug ", "Bug", "auth"},
		Alias:   "  Fix_One  ",
	}
	normalized, err := NormalizePromptTemplateInput(input)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Title != "Fix login" {
		t.Fatalf("title 未去首尾空白: %q", normalized.Title)
	}
	if normalized.Content != "line1\nline2\n" {
		t.Fatalf("CRLF 未归一: %q", normalized.Content)
	}
	if len(normalized.Tags) != 2 || normalized.Tags[0] != "bug" || normalized.Tags[1] != "auth" {
		t.Fatalf("标签归一错误: %#v", normalized.Tags)
	}
	if normalized.Alias != "fix_one" {
		t.Fatalf("别名未小写: %q", normalized.Alias)
	}

	cleared, err := NormalizePromptTemplateInput(PromptTemplateInput{Title: "T", Content: "C", Alias: "   "})
	if err != nil || cleared.Alias != "" {
		t.Fatalf("空别名应清除: %q %v", cleared.Alias, err)
	}
	if cleared.Tags == nil {
		t.Fatal("空标签应归一为空切片而非 nil")
	}
}

func TestNormalizePromptTemplateInputRejectsInvalidValues(t *testing.T) {
	cases := []struct {
		name  string
		input PromptTemplateInput
		want  string
	}{
		{"空标题", PromptTemplateInput{Title: "   ", Content: "C"}, PromptFailureInvalidTitle},
		{"标题超长", PromptTemplateInput{Title: strings.Repeat("a", 61), Content: "C"}, PromptFailureInvalidTitle},
		{"空正文", PromptTemplateInput{Title: "T", Content: " \n\t "}, PromptFailureInvalidContent},
		{"正文超长", PromptTemplateInput{Title: "T", Content: strings.Repeat("a", 8001)}, PromptFailureInvalidContent},
		{"控制字符", PromptTemplateInput{Title: "T", Content: "a\x07b"}, PromptFailureInvalidContent},
		{"标签过多", PromptTemplateInput{Title: "T", Content: "C", Tags: []string{"1", "2", "3", "4", "5", "6"}}, PromptFailureInvalidTags},
		{"空标签", PromptTemplateInput{Title: "T", Content: "C", Tags: []string{"ok", "  "}}, PromptFailureInvalidTags},
		{"标签超长", PromptTemplateInput{Title: "T", Content: "C", Tags: []string{strings.Repeat("a", 21)}}, PromptFailureInvalidTags},
		{"别名非法", PromptTemplateInput{Title: "T", Content: "C", Alias: "bad alias"}, PromptFailureInvalidAlias},
		{"别名超长", PromptTemplateInput{Title: "T", Content: "C", Alias: strings.Repeat("a", 25)}, PromptFailureInvalidAlias},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NormalizePromptTemplateInput(testCase.input)
			if err == nil {
				t.Fatalf("应拒绝: %+v", testCase.input)
			}
			if got := PromptLibraryErrorReason(err); got != testCase.want {
				t.Fatalf("reason = %q, want %q (err=%v)", got, testCase.want, err)
			}
			var validation *PromptLibraryValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("错误类型错误: %T", err)
			}
		})
	}
	// 换行与制表符是允许的控制字符。
	if _, err := NormalizePromptTemplateInput(PromptTemplateInput{Title: "T", Content: "a\n\tb"}); err != nil {
		t.Fatalf("换行/制表符不应被拒绝: %v", err)
	}
}

func TestValidatePromptTemplateInputAliasConflict(t *testing.T) {
	existing := []PromptTemplateSummary{
		{ID: "pl_1", Alias: promptString("login")},
		{ID: "pl_2", Alias: promptString("deploy")},
	}
	if _, err := ValidatePromptTemplateInput(PromptTemplateInput{Title: "T", Content: "C", Alias: "LOGIN"}, existing, ""); PromptLibraryErrorReason(err) != PromptFailureAliasConflict {
		t.Fatalf("大小写不同别名应冲突: %v", err)
	}
	if _, err := ValidatePromptTemplateInput(PromptTemplateInput{Title: "T", Content: "C", Alias: "login"}, existing, "pl_1"); err != nil {
		t.Fatalf("编辑自身别名不应冲突: %v", err)
	}
	if _, err := ValidatePromptTemplateInput(PromptTemplateInput{Title: "T", Content: "C", Alias: "other"}, existing, ""); err != nil {
		t.Fatalf("唯一别名应通过: %v", err)
	}

	full := make([]PromptTemplateSummary, 0, PromptLibraryMaxItems)
	for index := 0; index < PromptLibraryMaxItems; index++ {
		full = append(full, PromptTemplateSummary{ID: "pl_" + string(rune('a'+index%26))})
	}
	if _, err := ValidatePromptTemplateInput(PromptTemplateInput{Title: "T", Content: "C"}, full, ""); PromptLibraryErrorReason(err) != PromptFailureTooManyItems {
		t.Fatalf("满库新建应触发 too-many-items: %v", err)
	}
	if _, err := ValidatePromptTemplateInput(PromptTemplateInput{Title: "T", Content: "C"}, full, "pl_1"); err != nil {
		t.Fatalf("编辑不应受条目上限影响: %v", err)
	}
}
