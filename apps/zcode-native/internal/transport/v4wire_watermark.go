package transport

import (
	"fmt"

	"zcode-native/internal/contracts"
)

// V4 订阅水位：判定一帧相对当前投影应 Apply / Ignore / Resync。
//
// 帧区间为 (fromSeq, toSeq]；snapshot 的 fromSeq 固定为 0。
// logEpoch 或 runtime generation 变化都会使旧水位失效，必须重新 snapshot。

// Watermark 是一段已确认投影的水位。
type Watermark struct {
	LogEpoch   string
	Seq        int64
	Generation int64
}

// FrameDecision 是一帧相对当前水位的处理结论。
type FrameDecision string

const (
	FrameApply  FrameDecision = "apply"
	FrameIgnore FrameDecision = "ignore"
	FrameResync FrameDecision = "resync"
)

// FrameEvaluation 是判定结果：结论、更新后的水位与原因。
type FrameEvaluation struct {
	Decision  FrameDecision
	Watermark Watermark
	Reason    string
}

// EvaluateFrame 判定一帧 (fromSeq, toSeq] 在当前水位下如何处理。
//
// 返回 error 仅用于非法区间（toSeq<fromSeq 或负数）；业务上的"过期/缺口/换代"
// 通过 FrameIgnore / FrameResync 表达，不视为错误。
func EvaluateFrame(current Watermark, epoch string, generation, fromSeq, toSeq int64) (FrameEvaluation, error) {
	if fromSeq < 0 || toSeq < 0 {
		return FrameEvaluation{}, fmt.Errorf("%w: negative seq range (%d,%d]", contracts.ErrProtocol, fromSeq, toSeq)
	}
	if toSeq < fromSeq {
		return FrameEvaluation{}, fmt.Errorf("%w: inverted seq range (%d,%d]", contracts.ErrProtocol, fromSeq, toSeq)
	}

	// 换代/换纪元：旧水位不可信，必须重新 snapshot。
	if current.LogEpoch != epoch || current.Generation != generation {
		return FrameEvaluation{Decision: FrameResync, Watermark: current, Reason: "epoch/generation changed"}, nil
	}

	// snapshot 帧（fromSeq 固定 0）覆盖整段。
	if fromSeq == 0 {
		return FrameEvaluation{
			Decision:  FrameApply,
			Watermark: Watermark{LogEpoch: epoch, Seq: toSeq, Generation: generation},
			Reason:    "snapshot",
		}, nil
	}

	switch {
	case toSeq <= current.Seq:
		return FrameEvaluation{Decision: FrameIgnore, Watermark: current, Reason: "duplicate/old"}, nil
	case fromSeq == current.Seq:
		return FrameEvaluation{
			Decision:  FrameApply,
			Watermark: Watermark{LogEpoch: epoch, Seq: toSeq, Generation: generation},
			Reason:    "contiguous",
		}, nil
	case fromSeq > current.Seq:
		return FrameEvaluation{Decision: FrameResync, Watermark: current, Reason: "gap"}, nil
	default: // fromSeq < current.Seq < toSeq：与已确认区间部分重叠，不可信。
		return FrameEvaluation{Decision: FrameResync, Watermark: current, Reason: "overlap"}, nil
	}
}
