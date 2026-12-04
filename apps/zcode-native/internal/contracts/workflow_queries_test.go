package contracts

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func TestWorkflowQueryParamsValidate(t *testing.T) {
	limit500, limit0 := 500, 0
	cases := []struct {
		name    string
		err     error
		wantErr bool
	}{
		{"events ok", WorkflowRunEventsParams{SessionID: "s", RunID: "r", Limit: &limit500}.Validate(), false},
		{"events limit", WorkflowRunEventsParams{SessionID: "s", RunID: "r", Limit: &limit0}.Validate(), true},
		{"events missing run", WorkflowRunEventsParams{SessionID: "s"}.Validate(), true},
		{"runs limit", WorkflowRunsQueryParams{SessionID: "s", Limit: wfIntPtr(65)}.Validate(), true},
		{"artifacts ok", WorkflowRunArtifactsParams{SessionID: "s", RunID: "r"}.Validate(), false},
		{"data bad artifact", WorkflowRunArtifactDataParamsSession("s", "r", ""), true},
		{"read bad version", WorkflowRunArtifactReadParams{SessionID: "s", RunID: "r", ArtifactID: "a",
			Version: 0, Limit: 1}.Validate(), true},
		{"read too big chunk", WorkflowRunArtifactReadParams{SessionID: "s", RunID: "r", ArtifactID: "a",
			Version: 1, Limit: WorkflowArtifactMaxReadChunk + 1}.Validate(), true},
		{"node bad site", WorkflowRunNodeResultParams{SessionID: "s", RunID: "r", SiteID: ""}.Validate(), true},
	}
	for _, item := range cases {
		if got := item.err != nil; got != item.wantErr {
			t.Fatalf("%s: wantErr=%v err=%v", item.name, item.wantErr, item.err)
		}
	}
}

func WorkflowRunArtifactDataParamsSession(session, run, artifact string) error {
	params := WorkflowRunArtifactDataParams{SessionID: session, RunID: run, ArtifactID: artifact}
	return params.Validate()
}

func wfIntPtr(value int) *int { return &value }

func TestParseWorkflowRunEventsResultRejectsDuplicates(t *testing.T) {
	raw := []byte(`{"events":[{"sequence":1,"type":"run-started","payload":{"a":1}},
		{"sequence":1,"type":"node-settled","payload":{}}],"hasMore":true}`)
	if _, err := ParseWorkflowRunEventsResult(raw); err == nil {
		t.Fatal("重复 sequence 应拒绝")
	}
	raw = []byte(`{"events":[{"sequence":2,"type":"run-started","payload":{}}],"hasMore":false}`)
	result, err := ParseWorkflowRunEventsResult(raw)
	if err != nil || len(result.Events) != 1 || result.Events[0].Type != "run-started" {
		t.Fatalf("事件解析错误: %+v %v", result, err)
	}
}

func TestParseWorkflowRunsQueryResult(t *testing.T) {
	raw := []byte(`{"runs":[{"runId":"r1","toolCallId":"t1","label":"研究","status":"running","resumable":false}]}`)
	result, err := ParseWorkflowRunsQueryResult(raw)
	if err != nil || len(result.Runs) != 1 || result.Runs[0].Label != "研究" {
		t.Fatalf("目录解析错误: %+v %v", result, err)
	}
	raw = []byte(`{"runs":[{"runId":"r1","status":"unknown","resumable":true}]}`)
	if _, err := ParseWorkflowRunsQueryResult(raw); err == nil {
		t.Fatal("未知状态应拒绝")
	}
}

func TestParseWorkflowRunArtifactsResult(t *testing.T) {
	raw := []byte(`{"artifacts":[{"id":"a1","kind":"chart","version":2,"itemCount":3,
		"versions":[
			{"version":1,"publishedAt":1},
			{"version":2,"title":"趋势","contentType":"application/json","publishedAt":2,"spec":{"type":"line"}}
		]}]}`)
	result, err := ParseWorkflowRunArtifactsResult(raw)
	if err != nil || len(result.Artifacts) != 1 || result.Artifacts[0].Versions[1].Title != "趋势" {
		t.Fatalf("产物解析错误: %+v %v", result, err)
	}
	raw = []byte(`{"artifacts":[{"id":"a1","kind":"chart","version":3,"itemCount":0,
		"versions":[{"version":1,"publishedAt":1},{"version":2,"publishedAt":2}]}]}`)
	if _, err := ParseWorkflowRunArtifactsResult(raw); err == nil {
		t.Fatal("最新版号与版本表不一致应拒绝")
	}
	raw = []byte(`{"artifacts":[{"id":"a1","kind":"chart","version":2,"itemCount":0,
		"versions":[{"version":2,"publishedAt":2},{"version":1,"publishedAt":1}]}]}`)
	if _, err := ParseWorkflowRunArtifactsResult(raw); err == nil {
		t.Fatal("版本表未升序应拒绝")
	}
}

func TestParseWorkflowRunArtifactDataResult(t *testing.T) {
	raw := []byte(`{"items":[{"sequence":5,"siteId":"report","ordinal":0,"item":{"latency":12}},
		{"sequence":6,"siteId":"report","ordinal":1,"item":{"latency":18}}],"hasMore":true}`)
	result, err := ParseWorkflowRunArtifactDataResult(raw)
	if err != nil || len(result.Items) != 2 || !result.HasMore {
		t.Fatalf("看板数据解析错误: %+v %v", result, err)
	}
	raw = []byte(`{"items":[{"sequence":5,"siteId":"","ordinal":0,"item":{}}],"hasMore":false}`)
	if _, err := ParseWorkflowRunArtifactDataResult(raw); err == nil {
		t.Fatal("缺少 siteId 应拒绝")
	}
}

func TestParseWorkflowRunArtifactReadResult(t *testing.T) {
	data := []byte("hello")
	next := int64(5)
	raw, _ := json.Marshal(map[string]any{
		"dataBase64": base64.StdEncoding.EncodeToString(data), "mediaType": "text/plain",
		"totalBytes": 5, "nextOffset": next,
	})
	result, err := ParseWorkflowRunArtifactReadResult(raw)
	if err != nil || string(result.Data) != "hello" || result.NextOffset == nil || *result.NextOffset != 5 {
		t.Fatalf("字节解析错误: %+v %v", result, err)
	}
	raw = []byte(`{"dataBase64":"","mediaType":"text/plain","totalBytes":0,"nextOffset":1}`)
	if _, err := ParseWorkflowRunArtifactReadResult(raw); err == nil {
		t.Fatal("nextOffset 超过 totalBytes 应拒绝")
	}
}

func TestParseWorkflowRunWorkspaceResult(t *testing.T) {
	raw := []byte(`{"nodes":[{"siteId":"read#1","ordinal":0,"kind":"world-read","op":"read",
		"args":["src/a.ts"],"status":"completed","summary":{"resultBytes":3,"resultCount":1},
		"createdAt":10,"updatedAt":20}]}`)
	result, err := ParseWorkflowRunWorkspaceResult(raw)
	if err != nil || len(result.Nodes) != 1 || result.Nodes[0].Op != "read" {
		t.Fatalf("workspace 解析错误: %+v %v", result, err)
	}
	raw = []byte(`{"nodes":[{"siteId":"read#1","ordinal":0,"kind":"world-read","status":"completed",
		"createdAt":20,"updatedAt":10}]}`)
	if _, err := ParseWorkflowRunWorkspaceResult(raw); err == nil {
		t.Fatal("updatedAt 早于 createdAt 应拒绝")
	}
}

func TestParseWorkflowRunNodeResult(t *testing.T) {
	result, err := ParseWorkflowRunNodeResult([]byte(`{"status":"completed","result":{"stdout":"ok"},
		"truncated":true,"totalBytes":200}`))
	if err != nil || !result.Truncated || len(result.Result) == 0 {
		t.Fatalf("节点正文解析错误: %+v %v", result, err)
	}
	result, err = ParseWorkflowRunNodeResult([]byte(`{"status":"failed","result":null,"truncated":false,"totalBytes":0}`))
	if err != nil || result.Result != nil {
		t.Fatalf("null result 应视为缺席: %+v %v", result, err)
	}
}

func TestWorkflowLaunchInConversationRow(t *testing.T) {
	raw := json.RawMessage(`{"rowId":7,"turnId":"t1","kind":"turnHeader","origin":"workflowLaunch",
		"state":"completedSuccess","workflowLaunch":{"runId":"r1","toolCallId":"t1","name":"调研",
		"scope":"project","args":{"topic":"x"},"display":{"kind":"create_workflow","ok":true,"errorCount":0,
		"causalityGraph":{"steps":[{"id":"s1","kind":"ask","label":"分析","lane":"agent"}],"lanes":[],"participants":[],"handoffs":[]}}}}`)
	row, err := DecodeConversationRow(raw)
	if err != nil {
		t.Fatalf("行解码失败: %v", err)
	}
	if row.WorkflowLaunch == nil || row.WorkflowLaunch.Name != "调研" {
		t.Fatalf("workflowLaunch 未解析: %+v", row.WorkflowLaunch)
	}
	if row.WorkflowLaunch.Display == nil || row.WorkflowLaunch.Display.Graph == nil {
		t.Fatal("因果图未解析")
	}
}

func TestWorkflowLaunchRejectsOversizedArgs(t *testing.T) {
	var builder strings.Builder
	builder.WriteString(`{"runId":"r1","toolCallId":"t1","args":{"big":"`)
	builder.WriteString(strings.Repeat("x", 5000))
	builder.WriteString(`"}}`)
	if meta := ParseWorkflowLaunch(json.RawMessage(builder.String())); meta != nil {
		t.Fatal("超过 4KB 的 args 应丢弃元数据")
	}
}
