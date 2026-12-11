package app

import (
	"fmt"
	"strings"

	"zcode-native/internal/contracts"
)

// Prompt 写操作 kind；Busy 形如 prompt:<kind>[:<id>]。
const (
	promptOpCreate = "create"
	promptOpUpdate = "update"
	promptOpRemove = "remove"
	promptOpPin    = "pin"
	promptOpReset  = "reset"
)

// Create 新建提示词；先做与服务端一致的客户端校验。
func (c *PromptLibraryController) Create(input contracts.PromptTemplateInput) {
	if c == nil {
		return
	}
	existing := c.Snapshot().Items
	normalized, err := contracts.ValidatePromptTemplateInput(input, existing, "")
	if err != nil {
		c.rejectClientValidation(promptOpCreate, "", err)
		return
	}
	c.runMutation(promptOpCreate, "", true, func() (contracts.PromptLibraryMutationResult, error) {
		return c.gateway.Create(c.ctx, normalized)
	})
}

// Update 更新提示词；expectedUpdatedAt 用于 Host 冲突检测。
func (c *PromptLibraryController) Update(id string, input contracts.PromptTemplateInput, expectedUpdatedAt *float64) {
	if c == nil {
		return
	}
	trimmedID := strings.TrimSpace(id)
	if trimmedID == "" {
		c.rejectClientValidation(promptOpUpdate, "", fmt.Errorf("缺少提示词 id。"))
		return
	}
	existing := c.Snapshot().Items
	normalized, err := contracts.ValidatePromptTemplateInput(input, existing, trimmedID)
	if err != nil {
		c.rejectClientValidation(promptOpUpdate, trimmedID, err)
		return
	}
	c.runMutation(promptOpUpdate, trimmedID, true, func() (contracts.PromptLibraryMutationResult, error) {
		return c.gateway.Update(c.ctx, trimmedID, normalized, expectedUpdatedAt)
	})
}

// Remove 删除提示词；Host 幂等，未知 id 也视为成功。
func (c *PromptLibraryController) Remove(id string) {
	if c == nil {
		return
	}
	trimmedID := strings.TrimSpace(id)
	if trimmedID == "" {
		c.rejectClientValidation(promptOpRemove, "", fmt.Errorf("缺少提示词 id。"))
		return
	}
	c.runMutation(promptOpRemove, trimmedID, false, func() (contracts.PromptLibraryMutationResult, error) {
		return c.gateway.Remove(c.ctx, trimmedID)
	})
}

// SetPinned 设置置顶；成功后才以重读结果更新列表，不做乐观翻转。
func (c *PromptLibraryController) SetPinned(id string, pinned bool) {
	if c == nil {
		return
	}
	trimmedID := strings.TrimSpace(id)
	if trimmedID == "" {
		c.rejectClientValidation(promptOpPin, "", fmt.Errorf("缺少提示词 id。"))
		return
	}
	c.runMutation(promptOpPin, trimmedID, true, func() (contracts.PromptLibraryMutationResult, error) {
		return c.gateway.SetPinned(c.ctx, trimmedID, pinned)
	})
}

// Reset 先备份再写空 v1；损坏隔离（corrupt-*）时仍允许，readOnly 不是拒绝理由。
func (c *PromptLibraryController) Reset() {
	if c == nil {
		return
	}
	c.runMutation(promptOpReset, "", false, func() (contracts.PromptLibraryMutationResult, error) {
		return c.gateway.Reset(c.ctx)
	})
}

// RecordUsage 先本地更新 lastUsedAt 并重排，再 best-effort 记录到 Host。
//
// RPC 失败只忽略；成功触发 changeHook 让 composer 候选按新顺序复算。
func (c *PromptLibraryController) RecordUsage(id string) {
	if c == nil {
		return
	}
	trimmedID := strings.TrimSpace(id)
	if trimmedID == "" {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	used := float64(c.clock().UnixMilli())
	for index := range c.snapshot.Items {
		if c.snapshot.Items[index].ID != trimmedID {
			continue
		}
		if previous := c.snapshot.Items[index].LastUsedAt; previous != nil && *previous >= used {
			used = *previous + 1
		}
		c.snapshot.Items[index].LastUsedAt = &used
		break
	}
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go func() {
		defer c.workers.Done()
		gateway := c.gateway
		if gateway == nil {
			return
		}
		if err := gateway.RecordUsage(c.ctx, trimmedID); err != nil {
			// best-effort：失败不影响插入与本地排序。
			return
		}
		c.fireChange()
	}()
}

// Fetch 异步读取单条正文；purpose 区分编辑器（detail）与 composer 插入（insert）。
//
// not-found 时写 FetchError 并强制重读列表；新的 Fetch/Close 会丢弃旧结果。
func (c *PromptLibraryController) Fetch(id, purpose string) {
	if c == nil {
		return
	}
	trimmedID := strings.TrimSpace(id)
	if trimmedID == "" {
		return
	}
	if purpose != contracts.PromptFetchDetail && purpose != contracts.PromptFetchInsert {
		c.mu.Lock()
		c.snapshot.FetchError = "未知的正文获取用途。"
		c.mu.Unlock()
		c.fire()
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.fetchSeq++
	seq := c.fetchSeq
	c.snapshot.Fetching = true
	c.snapshot.FetchedID = trimmedID
	c.snapshot.FetchPurpose = purpose
	c.snapshot.FetchError = ""
	c.snapshot.Fetched = nil
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go func() {
		defer c.workers.Done()
		var (
			result contracts.PromptLibraryMutationResult
			err    error
		)
		if c.gateway == nil {
			err = errPromptLibraryUnavailable
		} else {
			result, err = c.gateway.Get(c.ctx, trimmedID)
		}
		c.mu.Lock()
		if c.closed || c.fetchSeq != seq {
			c.mu.Unlock()
			return
		}
		c.snapshot.Fetching = false
		reload := false
		switch {
		case err != nil:
			c.snapshot.FetchError = err.Error()
		case !result.Ok:
			c.snapshot.FetchError = promptFailureText(result)
			reload = result.Reason == contracts.PromptFailureNotFound
		default:
			if validation := result.ValidateWithItem(); validation != nil {
				c.snapshot.FetchError = validation.Error()
			} else {
				c.snapshot.Fetched = clonePromptTemplate(result.Item)
			}
		}
		c.mu.Unlock()
		c.fire()
		if reload {
			c.EnsureLoaded(true)
		}
	}()
}

// runMutation 执行单飞写操作；readOnly 时本地拒绝，reset 例外。
func (c *PromptLibraryController) runMutation(kind, id string, requireItem bool, run func() (contracts.PromptLibraryMutationResult, error)) {
	c.mu.Lock()
	if c.closed || c.snapshot.Busy != "" {
		c.mu.Unlock()
		return
	}
	if c.gateway == nil {
		c.mu.Unlock()
		c.rejectUnavailable(kind, id)
		return
	}
	if c.snapshot.ReadOnly && kind != promptOpReset {
		c.opSeq++
		reason := contracts.PromptFailureCorrupt
		if c.snapshot.Warning != nil && c.snapshot.Warning.Code == contracts.PromptWarningUnsupportedVersion {
			reason = contracts.PromptFailureUnsupportedVersion
		}
		c.snapshot.OpSeq = c.opSeq
		c.snapshot.LastOp = PromptLibraryLastOp{Kind: kind, ID: id, OK: false, Reason: reason,
			Message: "提示词库当前只读，无法修改；可先重建以恢复可写。"}
		c.snapshot.OperationError = "提示词库当前只读，无法修改；可先重建以恢复可写。"
		c.snapshot.Notice = ""
		c.mu.Unlock()
		c.fire()
		return
	}
	busy := "prompt:" + kind
	if id != "" {
		busy += ":" + id
	}
	c.snapshot.Busy = busy
	c.snapshot.OperationError = ""
	c.snapshot.Notice = ""
	c.opSeq++
	seq := c.opSeq
	c.snapshot.OpSeq = seq
	c.workers.Add(1)
	c.mu.Unlock()
	c.fire()
	go func() {
		defer c.workers.Done()
		result, err := run()
		c.finishMutation(seq, kind, id, requireItem, result, err)
	}()
}

func (c *PromptLibraryController) finishMutation(seq uint64, kind, id string, requireItem bool, result contracts.PromptLibraryMutationResult, err error) {
	c.mu.Lock()
	if c.closed || c.opSeq != seq {
		c.mu.Unlock()
		return
	}
	c.snapshot.Busy = ""
	op := PromptLibraryLastOp{Kind: kind, ID: id}
	reload := false
	switch {
	case err != nil:
		op.Message = err.Error()
		c.snapshot.OperationError = err.Error()
		c.snapshot.Notice = ""
	case !result.Ok:
		op.Reason = result.Reason
		op.Message = result.Message
		op.Current = clonePromptSummaryPointer(result.Current)
		c.snapshot.OperationError = promptFailureText(result)
		c.snapshot.Notice = ""
	default:
		validation := result.Validate
		if !requireItem {
			validation = result.ValidateWithoutItem
		}
		if validationErr := validation(); validationErr != nil {
			op.Message = validationErr.Error()
			c.snapshot.OperationError = validationErr.Error()
			c.snapshot.Notice = ""
			break
		}
		op.OK = true
		if kind == promptOpReset {
			c.snapshot.Warning = nil
			c.snapshot.ReadOnly = false
		}
		c.snapshot.OperationError = ""
		c.snapshot.Notice = promptNoticeFor(kind)
		reload = true
	}
	c.snapshot.LastOp = op
	c.mu.Unlock()
	c.fire()
	if reload {
		c.EnsureLoaded(true)
	}
}

func (c *PromptLibraryController) rejectClientValidation(kind, id string, err error) {
	reason := contracts.PromptLibraryErrorReason(err)
	c.mu.Lock()
	c.opSeq++
	c.snapshot.OpSeq = c.opSeq
	c.snapshot.LastOp = PromptLibraryLastOp{Kind: kind, ID: id, OK: false, Reason: reason, Message: err.Error()}
	c.snapshot.OperationError = err.Error()
	c.snapshot.Notice = ""
	c.mu.Unlock()
	c.fire()
}

func (c *PromptLibraryController) rejectUnavailable(kind, id string) {
	c.mu.Lock()
	c.opSeq++
	c.snapshot.OpSeq = c.opSeq
	c.snapshot.LastOp = PromptLibraryLastOp{Kind: kind, ID: id, OK: false, Message: errPromptLibraryUnavailable.Error()}
	c.snapshot.OperationError = errPromptLibraryUnavailable.Error()
	c.snapshot.Notice = ""
	c.mu.Unlock()
	c.fire()
}

// promptFailureText 把 Host reason 映射为可读中文；未知 reason 回退 message。
func promptFailureText(result contracts.PromptLibraryMutationResult) string {
	switch result.Reason {
	case contracts.PromptFailureInvalidTitle:
		return "标题不能为空且不超过 60 字。"
	case contracts.PromptFailureInvalidContent:
		return "正文不能为空且不超过 8000 字。"
	case contracts.PromptFailureInvalidTags:
		return "标签最多 5 个，每个 1–20 字。"
	case contracts.PromptFailureInvalidAlias:
		return "别名只能包含小写字母、数字、下划线和短横线（1–24 位）。"
	case contracts.PromptFailureAliasConflict:
		return "该别名已被其他提示词使用。"
	case contracts.PromptFailureTooManyItems:
		return "提示词数量已达上限（500 条）。"
	case contracts.PromptFailureNotFound:
		return "提示词不存在或已被删除。"
	case contracts.PromptFailureConflict:
		return "提示词已被其他窗口修改，请刷新后重试。"
	case contracts.PromptFailureUnsupportedVersion:
		return "提示词库文件版本高于当前版本，无法修改。"
	case contracts.PromptFailureCorrupt:
		return "提示词库已损坏，需重建后才能修改。"
	case contracts.PromptFailureIOError:
		return "读写提示词库失败，请稍后重试。"
	default:
		if strings.TrimSpace(result.Message) != "" {
			return result.Message
		}
		return "提示词操作失败。"
	}
}

func promptNoticeFor(kind string) string {
	switch kind {
	case promptOpCreate:
		return "已创建提示词。"
	case promptOpUpdate:
		return "已保存提示词。"
	case promptOpRemove:
		return "已删除提示词。"
	case promptOpPin:
		return "已更新置顶状态。"
	case promptOpReset:
		return "已重建提示词库。"
	default:
		return "已保存。"
	}
}
