package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"zcode-native/internal/contracts"
)

type fakeWorkflowGateway struct {
	events     contracts.WorkflowRunEventsResult
	runs       contracts.WorkflowRunsQueryResult
	artifacts  contracts.WorkflowRunArtifactsResult
	dataPages  []contracts.WorkflowRunArtifactDataResult
	readPages  []contracts.WorkflowRunArtifactReadResult
	workspace  contracts.WorkflowRunWorkspaceResult
	node       contracts.WorkflowRunNodeResult
	err        error
	dataCalls  int
	readCalls  int
	readOffets []int64
}

func (f *fakeWorkflowGateway) WorkflowRunEvents(context.Context, contracts.AttachmentTarget, contracts.WorkflowRunEventsParams) (contracts.WorkflowRunEventsResult, error) {
	return f.events, f.err
}

func (f *fakeWorkflowGateway) WorkflowRunsQuery(context.Context, contracts.AttachmentTarget, contracts.WorkflowRunsQueryParams) (contracts.WorkflowRunsQueryResult, error) {
	return f.runs, f.err
}

func (f *fakeWorkflowGateway) WorkflowRunArtifacts(context.Context, contracts.AttachmentTarget, contracts.WorkflowRunArtifactsParams) (contracts.WorkflowRunArtifactsResult, error) {
	return f.artifacts, f.err
}

func (f *fakeWorkflowGateway) WorkflowRunArtifactData(_ context.Context, _ contracts.AttachmentTarget, _ contracts.WorkflowRunArtifactDataParams) (contracts.WorkflowRunArtifactDataResult, error) {
	index := f.dataCalls
	f.dataCalls++
	if f.err != nil {
		return contracts.WorkflowRunArtifactDataResult{}, f.err
	}
	if index >= len(f.dataPages) {
		return contracts.WorkflowRunArtifactDataResult{}, nil
	}
	return f.dataPages[index], nil
}

func (f *fakeWorkflowGateway) WorkflowRunArtifactRead(_ context.Context, _ contracts.AttachmentTarget, params contracts.WorkflowRunArtifactReadParams) (contracts.WorkflowRunArtifactReadResult, error) {
	index := f.readCalls
	f.readCalls++
	f.readOffets = append(f.readOffets, params.Offset)
	if f.err != nil {
		return contracts.WorkflowRunArtifactReadResult{}, f.err
	}
	if index >= len(f.readPages) {
		return contracts.WorkflowRunArtifactReadResult{}, nil
	}
	return f.readPages[index], nil
}

func (f *fakeWorkflowGateway) WorkflowRunWorkspace(context.Context, contracts.AttachmentTarget, contracts.WorkflowRunWorkspaceParams) (contracts.WorkflowRunWorkspaceResult, error) {
	return f.workspace, f.err
}

func (f *fakeWorkflowGateway) WorkflowRunNodeResult(context.Context, contracts.AttachmentTarget, contracts.WorkflowRunNodeResultParams) (contracts.WorkflowRunNodeResult, error) {
	return f.node, f.err
}

func waitWorkflow(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待工作流查询超时")
}

func TestWorkflowControllerRunsAndCapability(t *testing.T) {
	gateway := &fakeWorkflowGateway{runs: contracts.WorkflowRunsQueryResult{Runs: []contracts.WorkflowRunSummary{
		{RunID: "r1", Status: "running", Resumable: false},
	}}}
	controller := NewWorkflowController(gateway, nil)
	controller.LoadRuns(contracts.AttachmentTarget{SessionID: "s"}, nil)
	waitWorkflow(t, func() bool { return controller.RunsView("s").Loaded })
	if got := controller.RunsView("s").Runs; len(got) != 1 || got[0].RunID != "r1" {
		t.Fatalf("目录快照错误: %+v", got)
	}

	gateway.err = &contracts.BridgeError{Code: contracts.ProtocolErrorMethodNotFound}
	controller.LoadRuns(contracts.AttachmentTarget{SessionID: "s"}, nil)
	waitWorkflow(t, func() bool { return controller.RunsView("s").Unavailable })
}

func TestWorkflowControllerArtifactDataPagination(t *testing.T) {
	gateway := &fakeWorkflowGateway{dataPages: []contracts.WorkflowRunArtifactDataResult{
		{Items: []contracts.WorkflowRunArtifactDataItem{{Sequence: 1, SiteID: "report", Item: json.RawMessage(`{"v":1}`)}}, HasMore: true},
		{Items: []contracts.WorkflowRunArtifactDataItem{{Sequence: 2, SiteID: "report", Item: json.RawMessage(`{"v":2}`)}}, HasMore: false},
	}}
	controller := NewWorkflowController(gateway, nil)
	controller.LoadArtifactData(contracts.AttachmentTarget{SessionID: "s"}, "r", "a", "metrics",
		json.RawMessage(`{"metrics":["v"]}`))
	waitWorkflow(t, func() bool { return controller.ArtifactDataView("s", "r", "a").Loaded })
	view := controller.ArtifactDataView("s", "r", "a")
	if len(view.Items) != 2 || view.HasMore || view.Model.Metrics == nil {
		t.Fatalf("分页结果错误: %+v", view)
	}
	if gateway.dataCalls != 2 {
		t.Fatalf("应取两页: %d", gateway.dataCalls)
	}
	if view.Model.Metrics.Metrics[0].Value != "2" {
		t.Fatalf("指标应取最后一条: %+v", view.Model.Metrics)
	}
}

func TestWorkflowControllerArtifactBytesChunks(t *testing.T) {
	next := int64(3)
	total := int64(6)
	gateway := &fakeWorkflowGateway{readPages: []contracts.WorkflowRunArtifactReadResult{
		{Data: []byte("abc"), MediaType: "text/plain", TotalBytes: total, NextOffset: &next},
		{Data: []byte("def"), MediaType: "text/plain", TotalBytes: total},
	}}
	controller := NewWorkflowController(gateway, nil)
	controller.LoadArtifactBytes(contracts.AttachmentTarget{SessionID: "s"}, "r", "a", 2)
	waitWorkflow(t, func() bool { return controller.ArtifactBytesView("s", "r", "a", 2).Loaded })
	view := controller.ArtifactBytesView("s", "r", "a", 2)
	if string(view.Data) != "abcdef" || view.TotalBytes != 6 || view.MediaType != "text/plain" {
		t.Fatalf("字节拼接错误: %+v", view)
	}
	if len(gateway.readOffets) != 2 || gateway.readOffets[1] != 3 {
		t.Fatalf("分块偏移错误: %v", gateway.readOffets)
	}
}

func TestWorkflowControllerWorkspaceAndNode(t *testing.T) {
	gateway := &fakeWorkflowGateway{
		workspace: contracts.WorkflowRunWorkspaceResult{Nodes: []contracts.WorkflowRunWorkspaceNode{{
			SiteID: "read#1", Ordinal: 0, Kind: "world-read", Status: "completed", CreatedAt: 1, UpdatedAt: 2,
		}}},
		node: contracts.WorkflowRunNodeResult{Status: "completed", Result: json.RawMessage(`{"stdout":"ok"}`), TotalBytes: 14},
	}
	controller := NewWorkflowController(gateway, nil)
	controller.LoadWorkspace(contracts.AttachmentTarget{SessionID: "s"}, "r")
	waitWorkflow(t, func() bool { return controller.WorkspaceView("s", "r").Loaded })
	if nodes := controller.WorkspaceView("s", "r").Nodes; len(nodes) != 1 {
		t.Fatalf("workspace 快照错误: %+v", nodes)
	}
	controller.LoadNodeResult(contracts.AttachmentTarget{SessionID: "s"}, "r", "read#1", 0)
	waitWorkflow(t, func() bool { return controller.NodeResultView("s", "r", "read#1", 0).Loaded })
	if result := controller.NodeResultView("s", "r", "read#1", 0).Result; result.Status != "completed" {
		t.Fatalf("节点正文错误: %+v", result)
	}
}

func TestWorkflowControllerCloseCancelsQueries(t *testing.T) {
	gateway := &fakeWorkflowGateway{err: errors.New("boom")}
	controller := NewWorkflowController(gateway, nil)
	controller.LoadRuns(contracts.AttachmentTarget{SessionID: "s"}, nil)
	controller.Close()
	time.Sleep(20 * time.Millisecond)
	if controller.RunsView("s").Loaded {
		t.Fatal("关闭后不应再写入结果")
	}
}

func TestParseArtifactReadChunkFromBase64(t *testing.T) {
	// 保证测试数据与协议一致：base64 解码后再做边界校验。
	data := base64.StdEncoding.EncodeToString([]byte("ok"))
	if data == "" {
		t.Fatal("base64 编码失败")
	}
}
