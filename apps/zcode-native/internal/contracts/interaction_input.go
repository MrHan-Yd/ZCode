package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// 本文件解码 userInput/elicitation 载荷，并构造 resolveInteraction 应答与
// elicitation 提交内容；外壳与 permission 见 interaction.go。

// UserInputOption 是 elicitation 单个问题的选项。
type UserInputOption struct {
	Value       string
	Label       string
	Description string
	Preview     string
}

// UserInputQuestion 是 elicitation/AskUserQuestion 的一题。
type UserInputQuestion struct {
	Question    string
	Header      string
	Options     []UserInputOption
	MultiSelect bool
}

// SimpleUserInputOption 是简单 userInput 的选项。
type SimpleUserInputOption struct {
	OptionID string
	Label    string
}

// UserInputRequest 是 type=userInput 的载荷。
type UserInputRequest struct {
	Kind                 string
	Prompt               string
	FreeText             bool
	Options              []SimpleUserInputOption
	Sensitive            bool
	ToolName             string
	ToolCallID           string
	TraceID              string
	Input                json.RawMessage
	Schema               json.RawMessage
	Questions            []UserInputQuestion
	CurrentQuestionIndex int
	AnswerDrafts         map[string][]string
	Origin               *InteractionOrigin
}

// HasQuestions 判断是否走 elicitation 多题路径。
func (r UserInputRequest) HasQuestions() bool { return len(r.Questions) > 0 }

// IsPlanApproval 判断是否为 Plan 审批。
func (r UserInputRequest) IsPlanApproval() bool {
	return strings.EqualFold(strings.TrimSpace(r.ToolName), "ExitPlanMode")
}

// IsAskUserQuestion 判断是否为 AskUserQuestion；自动结束只作用于它。
func (r UserInputRequest) IsAskUserQuestion() bool {
	return strings.EqualFold(strings.TrimSpace(r.ToolName), "AskUserQuestion")
}

type simpleUserInputOptionWire struct {
	OptionID string `json:"optionId"`
	Label    string `json:"label"`
}

type userInputOptionWire struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Preview     string `json:"preview"`
}

type userInputQuestionWire struct {
	Question    string                `json:"question"`
	Header      string                `json:"header"`
	Options     []userInputOptionWire `json:"options"`
	MultiSelect bool                  `json:"multiSelect"`
}

type userInputRequestWire struct {
	Kind                 string                      `json:"kind"`
	Prompt               string                      `json:"prompt"`
	FreeText             bool                        `json:"freeText"`
	Options              []simpleUserInputOptionWire `json:"options"`
	Sensitive            bool                        `json:"sensitive"`
	ToolName             string                      `json:"toolName"`
	ToolCallID           string                      `json:"toolCallId"`
	TraceID              string                      `json:"traceId"`
	Input                json.RawMessage             `json:"input"`
	Schema               json.RawMessage             `json:"schema"`
	Questions            []userInputQuestionWire     `json:"questions"`
	CurrentQuestionIndex *int                        `json:"currentQuestionIndex"`
	AnswerDrafts         map[string][]string         `json:"answerDrafts"`
	Origin               *interactionOriginWire      `json:"origin"`
}

func parseUserInputPayload(raw []byte) (*UserInputRequest, error) {
	var wire userInputRequestWire
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil, fmt.Errorf("解析问答载荷失败: %w", err)
	}
	request := &UserInputRequest{
		Kind:         wire.Kind,
		Prompt:       wire.Prompt,
		FreeText:     wire.FreeText,
		Sensitive:    wire.Sensitive,
		ToolName:     wire.ToolName,
		ToolCallID:   wire.ToolCallID,
		TraceID:      wire.TraceID,
		Input:        wire.Input,
		Schema:       wire.Schema,
		AnswerDrafts: wire.AnswerDrafts,
		Origin:       originOf(wire.Origin),
	}
	for _, option := range wire.Options {
		request.Options = append(request.Options, SimpleUserInputOption{OptionID: option.OptionID, Label: option.Label})
	}
	for _, question := range wire.Questions {
		converted := UserInputQuestion{
			Question: question.Question, Header: question.Header, MultiSelect: question.MultiSelect,
		}
		for _, option := range question.Options {
			converted.Options = append(converted.Options, UserInputOption{
				Value: option.Value, Label: option.Label, Description: option.Description, Preview: option.Preview,
			})
		}
		request.Questions = append(request.Questions, converted)
	}
	if wire.CurrentQuestionIndex != nil {
		request.CurrentQuestionIndex = *wire.CurrentQuestionIndex
	}
	if request.CurrentQuestionIndex < 0 || request.CurrentQuestionIndex >= len(request.Questions) {
		request.CurrentQuestionIndex = 0
	}
	return request, nil
}

// 交互应答动作。
const (
	InteractionActionAccept  = "accept"
	InteractionActionDecline = "decline"
	InteractionActionCancel  = "cancel"
)

// InteractionAnswer 是 resolveInteraction 的 answer 联合。
type InteractionAnswer struct {
	OptionID string         `json:"optionId,omitempty"`
	FreeText string         `json:"freeText,omitempty"`
	Action   string         `json:"action,omitempty"`
	Content  map[string]any `json:"content,omitempty"`
}

// Validate 校验至少有一个有效字段与合法 action。
func (a InteractionAnswer) Validate() error {
	if a.Action != "" {
		switch a.Action {
		case InteractionActionAccept, InteractionActionDecline, InteractionActionCancel:
		default:
			return fmt.Errorf("交互动作非法 %q", a.Action)
		}
	}
	if strings.TrimSpace(a.OptionID) == "" && strings.TrimSpace(a.FreeText) == "" && a.Action == "" {
		return fmt.Errorf("交互应答不能为空")
	}
	if a.Content != nil && a.Action == "" {
		return fmt.Errorf("交互 content 必须与 action 同时出现")
	}
	return nil
}

// ResolveInteractionPayload 是 resolveInteraction 的 payload。
type ResolveInteractionPayload struct {
	InteractionID string            `json:"interactionId"`
	Answer        InteractionAnswer `json:"answer"`
}

// Validate 校验 interactionId 与 answer。
func (p ResolveInteractionPayload) Validate() error {
	if strings.TrimSpace(p.InteractionID) == "" {
		return fmt.Errorf("resolveInteraction 缺少 interactionId")
	}
	return p.Answer.Validate()
}

// SnoozeInteractionAutoResolutionPayload 暂停 AskUserQuestion 的自动结束。
type SnoozeInteractionAutoResolutionPayload struct {
	InteractionID string `json:"interactionId"`
}

// ElicitationDraft 是单题的本地草稿。
type ElicitationDraft struct {
	SelectedValues []string
	CustomAnswer   string
}

// Answers 返回该题的真实答案：选中项 + 非空自定义答案。
func (d ElicitationDraft) Answers() []string {
	answers := make([]string, 0, len(d.SelectedValues)+1)
	for _, value := range d.SelectedValues {
		if strings.TrimSpace(value) != "" {
			answers = append(answers, value)
		}
	}
	if custom := strings.TrimSpace(d.CustomAnswer); custom != "" {
		answers = append(answers, custom)
	}
	return answers
}

// BuildElicitationContent 复刻 ElicitationDialog 的提交形状：
// answers 按题面聚合，answer_i 保留单题类型，单题再写 answer 兼容旧 Agent。
func BuildElicitationContent(questions []UserInputQuestion, drafts map[string]ElicitationDraft) map[string]any {
	answers := make(map[string]any, len(questions))
	content := map[string]any{"answers": answers}
	for index, question := range questions {
		questionAnswers := drafts[question.Question].Answers()
		if len(questionAnswers) == 0 {
			continue
		}
		answers[question.Question] = strings.Join(questionAnswers, ", ")
		if question.MultiSelect {
			content[fmt.Sprintf("answer_%d", index)] = questionAnswers
		} else {
			content[fmt.Sprintf("answer_%d", index)] = questionAnswers[0]
		}
	}
	if len(questions) == 1 {
		if questionAnswers := drafts[questions[0].Question].Answers(); len(questionAnswers) > 0 {
			if questions[0].MultiSelect {
				content["answer"] = questionAnswers
			} else {
				content["answer"] = questionAnswers[0]
			}
		}
	}
	return content
}
