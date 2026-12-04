package workbench

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"

	"zcode-native/internal/contracts"
	"zcode-native/internal/ui/controls"
	"zcode-native/internal/ui/theme"
	"zcode-native/internal/ui/tokens"
)

// ND30 预置看板渲染：chart/table/metrics/board。
//
// 条目与模型由 contracts 纯函数投影；这里只负责绘制与“加载更多”，
// 不重新计算字段语义，也不读取产物字节。

func (v *View) workflowArtifactBoard(c *ui.Context, palette theme.Palette, tab contracts.SidePaneTab,
	sessionID string, artifact contracts.WorkflowRunArtifact, version contracts.WorkflowRunArtifactVersion) {
	if v.deps.Workflow == nil {
		v.hint(c, palette, "看板数据读取能力不可用。")
		return
	}
	target, ok := v.workflowTarget(sessionID)
	if !ok {
		v.hint(c, palette, "找不到该看板的 workspace。")
		return
	}
	key := tab.ID + ":data"
	trigger := fmt.Sprintf("%s:%d", artifact.ID, version.Version)
	if v.state.workflow.triggers[key] != trigger {
		v.state.workflow.triggers[key] = trigger
		v.deps.Workflow.LoadArtifactData(target, tab.RunID, artifact.ID, artifact.Kind, version.Spec)
	}
	if len(version.Spec) == 0 {
		v.hint(c, palette, "看板 spec 尚未就绪。")
		return
	}
	view := v.deps.Workflow.ArtifactDataView(sessionID, tab.RunID, artifact.ID)
	switch {
	case view.Loading && !view.Loaded:
		v.hint(c, palette, "正在读取看板数据…")
	case view.Unavailable:
		v.hint(c, palette, "看板数据查询能力不可用。")
	case view.Error != "":
		v.hint(c, palette, "读取看板数据失败："+view.Error)
		return
	case view.Model.Err != "":
		v.hint(c, palette, "看板 spec 无效："+view.Model.Err)
		return
	}
	if view.Loaded {
		v.renderArtifactPreset(c, palette, view.Model)
	}
	if view.HasMore || view.Truncated {
		if controls.Button(c, controls.ButtonOptions{
			Label: "加载更多", Name: "加载更多看板数据", Disabled: !view.HasMore,
			ParentRadius: tokens.RadiusLG, Palette: &palette,
		}) {
			v.deps.Workflow.LoadMoreArtifactData(target, tab.RunID, artifact.ID, artifact.Kind, version.Spec)
		}
		if view.Truncated {
			v.hint(c, palette, fmt.Sprintf("已加载 %d 条，超出上限后停止。", len(view.Items)))
		}
	}
	if view.Model.Empty && view.Loaded {
		v.hint(c, palette, "该看板还没有数据。")
	}
}

func (v *View) renderArtifactPreset(c *ui.Context, palette theme.Palette, model contracts.ArtifactPresetModel) {
	switch model.Kind {
	case contracts.WorkflowArtifactChart:
		v.renderArtifactChart(c, palette, model.Chart)
	case contracts.WorkflowArtifactTable:
		v.renderArtifactTable(c, palette, model.Table)
	case contracts.WorkflowArtifactMetrics:
		v.renderArtifactMetrics(c, palette, model.Metrics)
	case contracts.WorkflowArtifactBoard:
		v.renderArtifactBoard(c, palette, model.Board)
	}
}

func (v *View) renderArtifactChart(c *ui.Context, palette theme.Palette, chart *contracts.ArtifactChartModel) {
	if chart == nil || len(chart.Points) == 0 || len(chart.Series) == 0 {
		return
	}
	minY, maxY, hasValue := math.Inf(1), math.Inf(-1), false
	for _, point := range chart.Points {
		for index, value := range point.Series {
			if index >= len(point.Present) || !point.Present[index] {
				continue
			}
			if value < minY {
				minY = value
			}
			if value > maxY {
				maxY = value
			}
			hasValue = true
		}
	}
	if !hasValue {
		return
	}
	if minY == maxY {
		minY -= 1
		maxY += 1
	}
	colors := workflowChartColors(palette)
	ui.Box(c).FillWidth().Height(180).
		Draw(func(p *ui.Painter, r ui.Rect) {
			plot := ui.Rect{X: r.X + 6, Y: r.Y + 6, W: r.W - 12, H: r.H - 12}
			grid := palette.MustColor(tokens.ColorBorder)
			for step := 0; step <= 4; step++ {
				y := plot.Y + plot.H*float32(step)/4
				p.Line(plot.X, y, plot.X+plot.W, y, 1, grid)
			}
			xSpan := math.Max(1, float64(len(chart.Points)-1))
			toY := func(value float64) float32 {
				return plot.Y + plot.H*(1-float32((value-minY)/(maxY-minY)))
			}
			toX := func(index int) float32 {
				if chart.XNumeric && chart.HasDomain && chart.DomainMax > chart.DomainMin {
					return plot.X + plot.W*float32((chart.Points[index].X-chart.DomainMin)/(chart.DomainMax-chart.DomainMin))
				}
				return plot.X + plot.W*float32(float64(index)/xSpan)
			}
			if chart.HasBaseline {
				y := toY(chart.BaselineVal)
				p.Line(plot.X, y, plot.X+plot.W, y, 1, palette.MustColor(tokens.ColorForegroundSubtle))
			}
			for seriesIndex := range chart.Series {
				color := colors[seriesIndex%len(colors)]
				if chart.Type == "bar" && len(chart.Points) <= 60 {
					zeroValue := 0.0
					if minY > 0 {
						zeroValue = minY
					} else if maxY < 0 {
						zeroValue = maxY
					}
					width := plot.W / float32(len(chart.Points)*len(chart.Series)+1)
					for pointIndex, point := range chart.Points {
						if seriesIndex >= len(point.Present) || !point.Present[seriesIndex] {
							continue
						}
						x := toX(pointIndex) + float32(seriesIndex)*width
						y := toY(point.Series[seriesIndex])
						zero := toY(zeroValue)
						top := float32(math.Min(float64(y), float64(zero)))
						height := float32(math.Abs(float64(y - zero)))
						if height < 1 {
							height = 1
						}
						p.Fill(ui.Rect{X: x, Y: top, W: width * 0.8, H: height}, color, 1)
					}
					continue
				}
				points := make([][2]float32, 0, len(chart.Points))
				for pointIndex, point := range chart.Points {
					if seriesIndex >= len(point.Present) || !point.Present[seriesIndex] {
						if len(points) > 1 {
							p.StrokePolyline(points, 1.6, color)
						}
						points = points[:0]
						continue
					}
					points = append(points, [2]float32{toX(pointIndex), toY(point.Series[seriesIndex])})
				}
				if len(points) > 1 {
					p.StrokePolyline(points, 1.6, color)
				}
				if len(chart.Points) <= 60 {
					for pointIndex, point := range chart.Points {
						if seriesIndex >= len(point.Present) || !point.Present[seriesIndex] {
							continue
						}
						x, y := toX(pointIndex), toY(point.Series[seriesIndex])
						p.Fill(ui.Rect{X: x - 2, Y: y - 2, W: 4, H: 4}, color, 2)
					}
				}
			}
		})
	ui.Row(c).FillWidth().Wrap().Gap(float32(tokens.Space2)).Children(func() {
		for index, series := range chart.Series {
			ui.Row(c).Gap(float32(tokens.Space1)).Children(func() {
				ui.Column(c).Width(8).Height(8).Radius(2).
					Background(workflowChartColors(palette)[index%6])
				ui.Text(c, series.Field.Label).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
			})
		}
	})
	if chart.XNumeric && chart.HasDomain {
		v.hint(c, palette, fmt.Sprintf("%s %.4g – %.4g · %d 个点",
			chart.X.Label, chart.DomainMin, chart.DomainMax, len(chart.Points)))
	} else {
		v.hint(c, palette, fmt.Sprintf("%d 个点", len(chart.Points)))
	}
}

func workflowChartColors(palette theme.Palette) []ui.Color {
	return []ui.Color{
		palette.MustColor(tokens.ColorPrimary),
		palette.MustColor(tokens.ColorSuccess),
		palette.MustColor(tokens.ColorWarning),
		palette.MustColor(tokens.ColorDestructive),
		palette.MustColor(tokens.ColorDiffAdded),
		palette.MustColor(tokens.ColorForegroundSubtle),
	}
}

func (v *View) renderArtifactTable(c *ui.Context, palette theme.Palette, table *contracts.ArtifactTableModel) {
	if table == nil {
		return
	}
	ui.ScrollBoth(c).MaxHeight(240).Children(func() {
		ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
			for _, column := range table.Columns {
				ui.Text(c, column.Field.Heading()).Bold().
					Width(120).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
			}
		})
		for _, row := range table.Rows {
			ui.Row(c).FillWidth().Gap(float32(tokens.Space2)).Children(func() {
				for _, cell := range row.Cells {
					ui.Text(c, cell).
						Width(120).
						FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
						TextColor(palette.MustColor(tokens.ColorForeground))
				}
			})
		}
	})
	v.hint(c, palette, fmt.Sprintf("%d 行", table.Total))
	if table.Truncated {
		v.hint(c, palette, "仅显示前 200 行。")
	}
}

func (v *View) renderArtifactMetrics(c *ui.Context, palette theme.Palette, metrics *contracts.ArtifactMetricsModel) {
	if metrics == nil {
		return
	}
	ui.Row(c).FillWidth().Wrap().Gap(float32(tokens.Space2)).Children(func() {
		for _, tile := range metrics.Metrics {
			value := tile.Value
			if !tile.HasValue {
				value = "—"
			}
			ui.Column(c).Width(120).Gap(float32(tokens.Space1)).
				Padding(float32(tokens.Space2)).Radius(float32(tokens.RadiusMD)).
				Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
				ui.Text(c, tile.Field.Heading()).
					FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
				ui.Text(c, value).Bold().
					FontSize(float32(tokens.UIFontSize(tokens.UIFontLG, tokens.DefaultUIFontSize))).
					TextColor(palette.MustColor(tokens.ColorForeground))
			})
		}
	})
}

func (v *View) renderArtifactBoard(c *ui.Context, palette theme.Palette, board *contracts.ArtifactBoardModel) {
	if board == nil {
		return
	}
	ui.ScrollBoth(c).MaxHeight(300).Children(func() {
		ui.Row(c).Gap(float32(tokens.Space2)).Children(func() {
			for _, column := range board.Columns {
				ui.Column(c).Width(160).Gap(float32(tokens.Space1)).Children(func() {
					ui.Text(c, fmt.Sprintf("%s · %d", column.Label, len(column.Cards))).Bold().
						FontSize(float32(tokens.UIFontSize(tokens.UIFontXS, tokens.DefaultUIFontSize))).
						TextColor(palette.MustColor(tokens.ColorForegroundSubtle))
					for _, card := range column.Cards {
						ui.Column(c).FillWidth().Gap(float32(tokens.Space1)).
							Padding(float32(tokens.Space2)).Radius(float32(tokens.RadiusMD)).
							Background(palette.MustColor(tokens.ColorSurface)).Children(func() {
							ui.Text(c, card.Title).
								FontSize(float32(tokens.UIFontSize(tokens.UIFontBase, tokens.DefaultUIFontSize))).
								TextColor(palette.MustColor(tokens.ColorForeground))
							for index, cell := range card.Cells {
								label := "字段"
								if index < len(card.Fields) {
									label = card.Fields[index].Label
								}
								v.hint(c, palette, label+"："+cell)
							}
						})
					}
				})
			}
		})
	})
	v.hint(c, palette, fmt.Sprintf("%d 张卡片", board.CardCount))
	if board.Truncated {
		v.hint(c, palette, "看板条目超过上限，仅显示前 1000 张卡片。")
	}
}
