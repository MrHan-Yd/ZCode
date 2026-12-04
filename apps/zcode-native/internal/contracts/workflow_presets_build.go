package contracts

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

func buildArtifactChart(spec json.RawMessage, items []WorkflowRunArtifactDataItem) (*ArtifactChartModel, error) {
	var wire chartSpecWire
	if err := json.Unmarshal(spec, &wire); err != nil {
		return nil, fmt.Errorf("chart spec 无效")
	}
	x, ok := parseArtifactField(wire.X)
	if !ok {
		return nil, fmt.Errorf("chart spec 缺少 x 字段")
	}
	yRaw := strings.TrimSpace(string(wire.Y))
	if yRaw == "" || yRaw == "null" {
		return nil, fmt.Errorf("chart spec 缺少 y 字段")
	}
	var yFields []ArtifactFieldModel
	if strings.HasPrefix(yRaw, "[") {
		fields, err := parseArtifactFieldList(wire.Y)
		if err != nil {
			return nil, err
		}
		yFields = fields
	} else {
		field, ok := parseArtifactField(wire.Y)
		if !ok {
			return nil, fmt.Errorf("chart spec 的 y 字段非法")
		}
		yFields = []ArtifactFieldModel{field}
	}
	if len(yFields) == 0 {
		return nil, fmt.Errorf("chart spec 缺少 y 字段")
	}
	if len(yFields) > WorkflowArtifactChartMaxSeries {
		yFields = yFields[:WorkflowArtifactChartMaxSeries]
	}
	chartType := wire.Type
	if chartType != "bar" && chartType != "scatter" {
		chartType = "line"
	}
	scale := wire.Scale
	if scale != "log" {
		scale = "linear"
	}
	chart := &ArtifactChartModel{Type: chartType, Scale: scale, X: x, XNumeric: true}
	for _, field := range yFields {
		chart.Series = append(chart.Series, ArtifactChartSeries{Field: field})
	}
	if baseline, ok := parseArtifactField(wire.Baseline); ok {
		chart.Baseline = &baseline
	}
	type point struct {
		sequence int64
		x        float64
		label    string
		values   []float64
		present  []bool
	}
	points := make([]point, 0, len(items))
	for _, item := range items {
		value, ok := artifactFieldValue(item.Item, x.Field)
		if !ok {
			continue
		}
		xValue, numeric := artifactNumber(value)
		if !numeric {
			chart.XNumeric = false
		}
		values := make([]float64, len(yFields))
		present := make([]bool, len(yFields))
		for index, field := range yFields {
			raw, ok := artifactFieldValue(item.Item, field.Field)
			if !ok {
				continue
			}
			number, isNumber := artifactNumber(raw)
			if !isNumber || (scale == "log" && number <= 0) {
				continue
			}
			values[index], present[index] = number, true
		}
		label := artifactFormatValue(value)
		if numeric {
			label = ""
		}
		points = append(points, point{sequence: item.Sequence, x: xValue, label: label, values: values, present: present})
	}
	if chart.XNumeric {
		sort.SliceStable(points, func(i, j int) bool { return points[i].x < points[j].x })
	}
	if len(points) > WorkflowArtifactChartMaxPoints {
		points = points[:WorkflowArtifactChartMaxPoints]
	}
	if len(points) > 0 && chart.XNumeric {
		chart.DomainMin, chart.DomainMax = points[0].x, points[0].x
		chart.HasDomain = true
		for _, p := range points[1:] {
			if p.x < chart.DomainMin {
				chart.DomainMin = p.x
			}
			if p.x > chart.DomainMax {
				chart.DomainMax = p.x
			}
		}
	}
	for index := range chart.Series {
		for _, p := range points {
			if p.present[index] {
				chart.Series[index].Last = p.values[index]
				chart.Series[index].HasLast = true
			}
		}
	}
	for _, p := range points {
		out := ArtifactChartPoint{Sequence: p.sequence, X: p.x, Label: p.label,
			Series: append([]float64(nil), p.values...), Present: append([]bool(nil), p.present...)}
		chart.Points = append(chart.Points, out)
	}
	if chart.Baseline != nil {
		for _, item := range items {
			if raw, ok := artifactFieldValue(item.Item, chart.Baseline.Field); ok {
				if number, isNumber := artifactNumber(raw); isNumber {
					chart.BaselineVal, chart.HasBaseline = number, true
					break
				}
			}
		}
	}
	return chart, nil
}

type tableSpecWire struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Columns     []json.RawMessage `json:"columns"`
	Key         string            `json:"key"`
}

func buildArtifactTable(spec json.RawMessage, items []WorkflowRunArtifactDataItem) (*ArtifactTableModel, error) {
	var wire tableSpecWire
	if err := json.Unmarshal(spec, &wire); err != nil || len(wire.Columns) == 0 {
		return nil, fmt.Errorf("table spec 无效")
	}
	fields, err := parseArtifactFieldList(mustJSON(wire.Columns))
	if err != nil {
		return nil, err
	}
	table := &ArtifactTableModel{}
	for _, field := range fields {
		table.Columns = append(table.Columns, ArtifactTableColumn{Field: field})
	}
	rowIndex := map[string]int{}
	for _, item := range items {
		values := make(map[string]any, len(fields))
		for _, field := range fields {
			if value, ok := artifactFieldValue(item.Item, field.Field); ok {
				values[field.Field] = value
			}
		}
		key := ""
		if wire.Key != "" {
			key = artifactFormatValue(values[wire.Key])
		}
		if key == "" {
			key = item.SiteID + "@" + strconv.FormatInt(item.Ordinal, 10)
		}
		cells := make([]string, len(fields))
		for index, field := range fields {
			cells[index] = artifactFormatValue(values[field.Field])
		}
		if existing, ok := rowIndex[key]; ok {
			table.Rows[existing].Cells = cells
			continue
		}
		rowIndex[key] = len(table.Rows)
		table.Total++
		if len(table.Rows) < WorkflowArtifactTableMaxRows {
			table.Rows = append(table.Rows, ArtifactTableRow{Key: key, Cells: cells})
		} else {
			table.Truncated = true
		}
	}
	return table, nil
}

type metricsSpecWire struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Metrics     []json.RawMessage `json:"metrics"`
}

func buildArtifactMetrics(spec json.RawMessage, items []WorkflowRunArtifactDataItem) (*ArtifactMetricsModel, error) {
	var wire metricsSpecWire
	if err := json.Unmarshal(spec, &wire); err != nil || len(wire.Metrics) == 0 {
		return nil, fmt.Errorf("metrics spec 无效")
	}
	fields, err := parseArtifactFieldList(mustJSON(wire.Metrics))
	if err != nil {
		return nil, err
	}
	model := &ArtifactMetricsModel{}
	for _, field := range fields {
		tile := ArtifactMetricTile{Field: field}
		for _, item := range items {
			if value, ok := artifactFieldValue(item.Item, field.Field); ok {
				tile.Value, tile.HasValue, tile.Sequence = artifactFormatValue(value), true, item.Sequence
			}
		}
		model.Metrics = append(model.Metrics, tile)
	}
	return model, nil
}

type boardSpecWire struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Key         string            `json:"key"`
	Status      string            `json:"status"`
	Columns     []string          `json:"columns"`
	CardTitle   string            `json:"cardTitle"`
	Detail      []json.RawMessage `json:"detail"`
}

func buildArtifactBoard(spec json.RawMessage, items []WorkflowRunArtifactDataItem) (*ArtifactBoardModel, error) {
	var wire boardSpecWire
	if err := json.Unmarshal(spec, &wire); err != nil || strings.TrimSpace(wire.Key) == "" ||
		strings.TrimSpace(wire.Status) == "" || len(wire.Columns) == 0 {
		return nil, fmt.Errorf("board spec 无效")
	}
	var detail []ArtifactFieldModel
	if len(wire.Detail) > 0 {
		fields, err := parseArtifactFieldList(mustJSON(wire.Detail))
		if err != nil {
			return nil, err
		}
		detail = fields
	}
	model := &ArtifactBoardModel{}
	columnIndex := map[string]int{}
	for _, status := range wire.Columns {
		columnIndex[status] = len(model.Columns)
		model.Columns = append(model.Columns, ArtifactBoardColumn{Status: status, Label: status})
	}
	cards := map[string]map[string]int{}
	for _, item := range items {
		keyValue, ok := artifactFieldValue(item.Item, wire.Key)
		if !ok {
			continue
		}
		key := artifactFormatValue(keyValue)
		if key == "" {
			continue
		}
		statusValue, ok := artifactFieldValue(item.Item, wire.Status)
		if !ok {
			continue
		}
		status := artifactFormatValue(statusValue)
		index, known := columnIndex[status]
		if !known {
			if _, exists := columnIndex["__other__"]; !exists {
				columnIndex["__other__"] = len(model.Columns)
				model.Columns = append(model.Columns, ArtifactBoardColumn{Status: "__other__", Label: "其他"})
			}
			index = columnIndex["__other__"]
		}
		if cards[status] == nil {
			cards[status] = map[string]int{}
		}
		card := ArtifactBoardCard{Key: key, Title: key, Fields: detail}
		if wire.CardTitle != "" {
			if value, ok := artifactFieldValue(item.Item, wire.CardTitle); ok {
				if title := artifactFormatValue(value); title != "" {
					card.Title = title
				}
			}
		}
		for _, field := range detail {
			value, _ := artifactFieldValue(item.Item, field.Field)
			card.Cells = append(card.Cells, artifactFormatValue(value))
		}
		column := &model.Columns[index]
		if existing, ok := cards[status][key]; ok {
			column.Cards[existing] = card
			continue
		}
		if model.CardCount >= WorkflowArtifactBoardMaxCards {
			model.Truncated = true
			continue
		}
		cards[status][key] = len(column.Cards)
		column.Cards = append(column.Cards, card)
		model.CardCount++
	}
	return model, nil
}

func mustJSON(values []json.RawMessage) json.RawMessage {
	data, _ := json.Marshal(values)
	return data
}

// artifactFieldValue 按点路径从条目读取字段。
func artifactFieldValue(item json.RawMessage, path string) (any, bool) {
	var value any
	if err := json.Unmarshal(item, &value); err != nil {
		return nil, false
	}
	current := value
	for _, segment := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[segment]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func artifactNumber(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return 0, false
		}
		return typed, true
	case json.Number:
		number, err := typed.Float64()
		if err != nil {
			return 0, false
		}
		return number, true
	default:
		return 0, false
	}
}

// artifactFormatValue 把任意条目值压成有界展示文本。
func artifactFormatValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return truncateRunesValue(typed, WorkflowArtifactValueMaxChars)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case json.Number:
		return typed.String()
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return truncateRunesValue(string(encoded), WorkflowArtifactValueMaxChars)
	}
}

func truncateRunesValue(value string, limit int) string {
	if limit <= 0 || len([]rune(value)) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit]) + "…"
}
