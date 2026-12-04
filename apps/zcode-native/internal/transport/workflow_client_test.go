package transport

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"zcode-native/internal/contracts"
)

func TestWorkflowClientQueries(t *testing.T) {
	conn := &fakeCommandConn{}
	client, err := NewWorkflowClient(conn)
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	target := contracts.AttachmentTarget{WorkspacePath: "/w", WorkspaceIdentity: "id", RemoteSessionID: "remote"}
	limit := 200
	after := int64(10)
	next := int64(5)
	readData := base64.StdEncoding.EncodeToString([]byte("hello"))

	cases := []struct {
		method string
		call   func() error
		raw    string
		checks []string
	}{
		{"conversationWorkflowRunEventsV4", func() error {
			_, err := client.WorkflowRunEvents(context.Background(), target, contracts.WorkflowRunEventsParams{
				SessionID: "s", RunID: "r", AfterSequence: &after, Limit: &limit,
			})
			return err
		}, `{"events":[{"sequence":11,"type":"node-settled","payload":{}}],"hasMore":false}`,
			[]string{`"sessionId":"s"`, `"runId":"r"`, `"afterSequence":10`, `"limit":200`}},
		{"conversationWorkflowRunsV4", func() error {
			_, err := client.WorkflowRunsQuery(context.Background(), target, contracts.WorkflowRunsQueryParams{SessionID: "s"})
			return err
		}, `{"runs":[{"runId":"r","status":"running","resumable":false}]}`,
			[]string{`"sessionId":"s"`}},
		{"conversationWorkflowRunArtifactsV4", func() error {
			_, err := client.WorkflowRunArtifacts(context.Background(), target,
				contracts.WorkflowRunArtifactsParams{SessionID: "s", RunID: "r"})
			return err
		}, `{"artifacts":[]}`, []string{`"runId":"r"`}},
		{"conversationWorkflowRunArtifactDataV4", func() error {
			_, err := client.WorkflowRunArtifactData(context.Background(), target,
				contracts.WorkflowRunArtifactDataParams{SessionID: "s", RunID: "r", ArtifactID: "a", Limit: &limit})
			return err
		}, `{"items":[],"hasMore":false}`, []string{`"artifactId":"a"`, `"limit":200`}},
		{"conversationWorkflowRunArtifactReadV4", func() error {
			_, err := client.WorkflowRunArtifactRead(context.Background(), target, contracts.WorkflowRunArtifactReadParams{
				SessionID: "s", RunID: "r", ArtifactID: "a", Version: 2, Offset: 0, Limit: 1024,
			})
			return err
		}, `{"dataBase64":"` + readData + `","mediaType":"text/plain","totalBytes":5,"nextOffset":5}`,
			[]string{`"version":2`, `"limit":1024`}},
		{"conversationWorkflowRunWorkspaceV4", func() error {
			_, err := client.WorkflowRunWorkspace(context.Background(), target,
				contracts.WorkflowRunWorkspaceParams{SessionID: "s", RunID: "r"})
			return err
		}, `{"nodes":[]}`, []string{`"runId":"r"`}},
		{"conversationWorkflowRunNodeResultV4", func() error {
			_, err := client.WorkflowRunNodeResult(context.Background(), target, contracts.WorkflowRunNodeResultParams{
				SessionID: "s", RunID: "r", SiteID: "read#1", Ordinal: 2,
			})
			return err
		}, `{"status":"completed","result":"ok","truncated":false,"totalBytes":2}`,
			[]string{`"siteId":"read#1"`, `"ordinal":2`}},
	}
	for _, item := range cases {
		conn.calls = nil
		conn.response = json.RawMessage(item.raw)
		conn.err = nil
		if err := item.call(); err != nil {
			t.Fatalf("%s 调用失败: %v", item.method, err)
		}
		if len(conn.calls) != 1 || conn.calls[0].method != item.method {
			t.Fatalf("%s 方法名错误: %+v", item.method, conn.calls)
		}
		args := marshalArgs(t, conn.calls[0].args)
		for _, want := range append([]string{`"workspacePath":"/w"`, `"workspaceIdentity":"id"`, `"remoteSessionId":"remote"`}, item.checks...) {
			if !strings.Contains(args, want) {
				t.Fatalf("%s 参数缺少 %s: %s", item.method, want, args)
			}
		}
	}
	_ = next
}

func TestWorkflowClientCapabilityError(t *testing.T) {
	conn := &fakeCommandConn{err: &contracts.BridgeError{Code: contracts.ProtocolErrorMethodNotFound, Message: "no method"}}
	client, _ := NewWorkflowClient(conn)
	_, err := client.WorkflowRunsQuery(context.Background(), contracts.AttachmentTarget{},
		contracts.WorkflowRunsQueryParams{SessionID: "s"})
	if err == nil {
		t.Fatal("方法缺席应返回错误")
	}
}
