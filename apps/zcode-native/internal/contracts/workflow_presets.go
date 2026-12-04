package contracts

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ND30 预置看板投影：chart/table/metrics/board 的 spec 解析与条目折叠。
// 规则对应 packages/ui/src/app-shell/workflow-artifacts/presets/{spec,apply}.ts。
// 看板是 journal 条目的纯函数投影，不读取产物字节，也不在协议层解释 spec。

const (
	WorkflowArtifactChartMaxSeries = 6
	WorkflowArtifactChartMaxPoints = 2000
	WorkflowArtifactTableMaxRows   = 200
	WorkflowArtifactBoardMaxCards  = 1000
	WorkflowArtifactValueMaxChars  = 160
)

// ArtifactFieldModel 是 spec 的一个字段引用。
type ArtifactFieldModel struct {
	Field string `json:"field"`
	Label string `json:"label,omitempty"`
	Unit  string `json:"unit,omitempty"`
}

func (f ArtifactFieldModel) Heading() string {
	if f.Unit != "" {
		return f.Label + " (" + f.Unit + ")"
	}
	return f.Label
}

// ArtifactChartSeries 是一条 y 序列。
type ArtifactChartSeries struct {
	Field   ArtifactFieldModel `json:"field"`
	Last    float64            `json:"last"`
	HasLast bool               `json:"hasLast"`
}

// ArtifactChartPoint 是图上的一个点；缺失维度为 NaN 且 Present=false。
type ArtifactChartPoint struct {
	Sequence int64     `json:"sequence"`
	X        float64   `json:"x"`
	Label    string    `json:"label,omitempty"`
	Series   []float64 `json:"series"`
	Present  []bool    `json:"present"`
}

// ArtifactChartModel 是 chart 看板的完整视图模型。
type ArtifactChartModel struct {
	Type        string                `json:"type"`
	Scale       string                `json:"scale"`
	X           ArtifactFieldModel    `json:"x"`
	Series      []ArtifactChartSeries `json:"series"`
	Points      []ArtifactChartPoint  `json:"points"`
	XNumeric    bool                  `json:"xNumeric"`
	Baseline    *ArtifactFieldModel   `json:"baseline,omitempty"`
	BaselineVal float64               `json:"baselineValue"`
	HasBaseline bool                  `json:"hasBaseline"`
	DomainMin   float64               `json:"domainMin"`
	DomainMax   float64               `json:"domainMax"`
	HasDomain   bool                  `json:"hasDomain"`
}

// ArtifactTableColumn 是表格的一列。
type ArtifactTableColumn struct {
	Field ArtifactFieldModel `json:"field"`
}

// ArtifactTableRow 是一行单元格。
type ArtifactTableRow struct {
	Key   string   `json:"key"`
	Cells []string `json:"cells"`
}

// ArtifactTableModel 是 table 看板的视图模型。
type ArtifactTableModel struct {
	Columns   []ArtifactTableColumn `json:"columns"`
	Rows      []ArtifactTableRow    `json:"rows"`
	Total     int                   `json:"total"`
	Truncated bool                  `json:"truncated"`
}

// ArtifactMetricTile 是一个指标块。
type ArtifactMetricTile struct {
	Field    ArtifactFieldModel `json:"field"`
	Value    string             `json:"value"`
	HasValue bool               `json:"hasValue"`
	Sequence int64              `json:"sequence"`
}

// ArtifactMetricsModel 是 metrics 看板。
type ArtifactMetricsModel struct {
	Metrics []ArtifactMetricTile `json:"metrics"`
}

// ArtifactBoardCard 是看板的一张卡。
type ArtifactBoardCard struct {
	Key    string               `json:"key"`
	Title  string               `json:"title"`
	Cells  []string             `json:"cells"`
	Fields []ArtifactFieldModel `json:"fields"`
}

// ArtifactBoardColumn 是看板的一列。
type ArtifactBoardColumn struct {
	Status string              `json:"status"`
	Label  string              `json:"label"`
	Cards  []ArtifactBoardCard `json:"cards"`
}

// ArtifactBoardModel 是 board 看板。
type ArtifactBoardModel struct {
	Columns   []ArtifactBoardColumn `json:"columns"`
	CardCount int                   `json:"cardCount"`
	Truncated bool                  `json:"truncated"`
}

// ArtifactPresetModel 是四种预置看板的判别模型。
type ArtifactPresetModel struct {
	Kind    WorkflowRunArtifactKind `json:"kind"`
	Chart   *ArtifactChartModel     `json:"chart,omitempty"`
	Table   *ArtifactTableModel     `json:"table,omitempty"`
	Metrics *ArtifactMetricsModel   `json:"metrics,omitempty"`
	Board   *ArtifactBoardModel     `json:"board,omitempty"`
	Empty   bool                    `json:"empty"`
	Err     string                  `json:"error,omitempty"`
}

// BuildArtifactPreset 根据产物种类与 spec 折叠条目；spec 无效时返回 Err。
func BuildArtifactPreset(kind string, spec json.RawMessage, items []WorkflowRunArtifactDataItem) ArtifactPresetModel {
	model := ArtifactPresetModel{Kind: WorkflowRunArtifactKind(kind)}
	if !IsWorkflowArtifactPresetKind(kind) {
		model.Err = "该产物不是预置看板"
		return model
	}
	if len(spec) == 0 {
		model.Err = "看板 spec 缺失"
		return model
	}
	switch WorkflowRunArtifactKind(kind) {
	case WorkflowArtifactChart:
		chart, err := buildArtifactChart(spec, items)
		if err != nil {
			model.Err = err.Error()
			return model
		}
		model.Chart = chart
		model.Empty = len(chart.Points) == 0 || len(chart.Series) == 0
	case WorkflowArtifactTable:
		table, err := buildArtifactTable(spec, items)
		if err != nil {
			model.Err = err.Error()
			return model
		}
		model.Table = table
		model.Empty = len(table.Rows) == 0
	case WorkflowArtifactMetrics:
		metrics, err := buildArtifactMetrics(spec, items)
		if err != nil {
			model.Err = err.Error()
			return model
		}
		model.Metrics = metrics
		model.Empty = true
		for _, tile := range metrics.Metrics {
			if tile.HasValue {
				model.Empty = false
				break
			}
		}
	case WorkflowArtifactBoard:
		board, err := buildArtifactBoard(spec, items)
		if err != nil {
			model.Err = err.Error()
			return model
		}
		model.Board = board
		model.Empty = board.CardCount == 0
	}
	return model
}

type artifactFieldWire struct {
	Field string `json:"field"`
	Label string `json:"label"`
	Unit  string `json:"unit"`
}

func parseArtifactField(raw json.RawMessage) (ArtifactFieldModel, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return ArtifactFieldModel{}, false
	}
	if strings.HasPrefix(trimmed, "\"") {
		var field string
		if json.Unmarshal(raw, &field) != nil || strings.TrimSpace(field) == "" {
			return ArtifactFieldModel{}, false
		}
		return ArtifactFieldModel{Field: field, Label: field}, true
	}
	var wire artifactFieldWire
	if json.Unmarshal(raw, &wire) != nil || strings.TrimSpace(wire.Field) == "" {
		return ArtifactFieldModel{}, false
	}
	model := ArtifactFieldModel{Field: wire.Field, Label: wire.Label, Unit: wire.Unit}
	if model.Label == "" {
		model.Label = model.Field
	}
	return model, true
}

func parseArtifactFieldList(raw json.RawMessage) ([]ArtifactFieldModel, error) {
	var list []json.RawMessage
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("看板字段表必须是数组")
	}
	fields := make([]ArtifactFieldModel, 0, len(list))
	for _, item := range list {
		field, ok := parseArtifactField(item)
		if !ok {
			return nil, fmt.Errorf("看板字段表包含非法字段")
		}
		fields = append(fields, field)
	}
	return fields, nil
}

type chartSpecWire struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Type        string          `json:"type"`
	X           json.RawMessage `json:"x"`
	Y           json.RawMessage `json:"y"`
	Scale       string          `json:"scale"`
	Baseline    json.RawMessage `json:"baseline"`
}
