package app

import (
	"context"
	"testing"
	"time"
)

func TestLaneForChannel(t *testing.T) {
	if LaneForChannel("plugin") != LaneControl {
		t.Fatal("plugin 应归控制面")
	}
	if LaneForChannel("mcp-status") != LaneControl {
		t.Fatal("mcp-status 应归控制面")
	}
	if LaneForChannel("zcode-agent") != LaneInteractive {
		t.Fatal("zcode-agent 应归交互面")
	}
}

func TestLaneGateSlowControlDoesNotBlockInteractive(t *testing.T) {
	gate := NewLaneGate(2, 1)
	// 占满控制面额度，模拟慢控制请求。
	releaseControl, err := gate.acquire(context.Background(), LaneControl)
	if err != nil {
		t.Fatalf("控制面获取失败: %v", err)
	}

	// 第二个控制面请求应被挡住。
	controlCtx, cancelControl := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancelControl()
	if _, err := gate.acquire(controlCtx, LaneControl); err == nil {
		t.Fatal("控制面额度已满时不应再获取")
	}

	// 交互面使用独立额度，可立即获取。
	interactiveCtx, cancelInteractive := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancelInteractive()
	releaseInteractive, err := gate.acquire(interactiveCtx, LaneInteractive)
	if err != nil {
		t.Fatalf("控制面被占时交互面不应被阻塞: %v", err)
	}

	releaseInteractive()
	releaseInteractive() // 幂等释放
	releaseControl()
}
