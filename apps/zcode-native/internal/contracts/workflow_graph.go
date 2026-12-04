package contracts

import (
	"encoding/json"
	"strings"
)

// WorkflowNamePattern 是运行时名字的静态形状（head/tail 只搬数据）。
type WorkflowNamePattern struct {
	Head string `json:"head,omitempty"`
	Tail string `json:"tail,omitempty"`
}

// WorkflowGraphStep 是因果图的一个 ask/world-read 站点。
type WorkflowGraphStep struct {
	ID           string               `json:"id"`
	Kind         string               `json:"kind"`
	Label        string               `json:"label"`
	LabelPattern *WorkflowNamePattern `json:"labelPattern,omitempty"`
	Line         int64                `json:"line,omitempty"`
	Column       int64                `json:"column,omitempty"`
	Lane         string               `json:"lane"`
	Lanes        []string             `json:"lanes,omitempty"`
	Source       string               `json:"source,omitempty"`
	Phase        string               `json:"phase,omitempty"`
	Repeat       string               `json:"repeat,omitempty"`
}

// WorkflowGraphLane 是一条车道。
type WorkflowGraphLane struct {
	ID          string               `json:"id"`
	Name        string               `json:"name,omitempty"`
	NamePattern *WorkflowNamePattern `json:"namePattern,omitempty"`
	Line        int64                `json:"line,omitempty"`
	Column      int64                `json:"column,omitempty"`
}

// WorkflowGraphMember 是 fan-out 展开后的成员位置。
type WorkflowGraphMember struct {
	Index int64 `json:"index"`
	Of    int64 `json:"of"`
}

// WorkflowGraphParticipant 是每阶段一张子代理卡。
type WorkflowGraphParticipant struct {
	ID     string               `json:"id"`
	Phase  string               `json:"phase"`
	Lane   string               `json:"lane"`
	Steps  []string             `json:"steps"`
	Member *WorkflowGraphMember `json:"member,omitempty"`
	Many   bool                 `json:"many,omitempty"`
}

// WorkflowGraphEdge 是 runs-after 边（back 只标回边）。
type WorkflowGraphEdge struct {
	From  string   `json:"from"`
	To    string   `json:"to"`
	Back  bool     `json:"back,omitempty"`
	Types []string `json:"types,omitempty"`
}

// WorkflowGraphPhase 是作者施加的阶段模块。
type WorkflowGraphPhase struct {
	ID        string   `json:"id"`
	Name      string   `json:"name,omitempty"`
	Line      int64    `json:"line,omitempty"`
	Column    int64    `json:"column,omitempty"`
	Alongside []string `json:"alongside,omitempty"`
}

// WorkflowCausalityGraph 是 CreateWorkflow 的有界因果图。
type WorkflowCausalityGraph struct {
	Steps        []WorkflowGraphStep        `json:"steps"`
	Lanes        []WorkflowGraphLane        `json:"lanes"`
	Participants []WorkflowGraphParticipant `json:"participants"`
	Handoffs     []WorkflowGraphEdge        `json:"handoffs"`
	Phases       []WorkflowGraphPhase       `json:"phases,omitempty"`
	PhaseEdges   []WorkflowGraphEdge        `json:"phaseEdges,omitempty"`
	Exits        []string                   `json:"exits,omitempty"`
	Sink         []string                   `json:"sink,omitempty"`
	Truncated    bool                       `json:"truncated,omitempty"`
}

// ParseWorkflowCausalityGraph 解析有界因果图；任何结构错误返回 nil。
func ParseWorkflowCausalityGraph(raw json.RawMessage) *WorkflowCausalityGraph {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var wire struct {
		Steps        []WorkflowGraphStep        `json:"steps"`
		Lanes        []WorkflowGraphLane        `json:"lanes"`
		Participants []WorkflowGraphParticipant `json:"participants"`
		Handoffs     []WorkflowGraphEdge        `json:"handoffs"`
		Phases       []WorkflowGraphPhase       `json:"phases"`
		PhaseEdges   []WorkflowGraphEdge        `json:"phaseEdges"`
		Exits        []string                   `json:"exits"`
		Sink         []string                   `json:"sink"`
		Truncated    bool                       `json:"truncated"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		return nil
	}
	if len(wire.Steps) > 64 || len(wire.Lanes) > 32 || len(wire.Participants) > 64 ||
		len(wire.Handoffs) > 256 || len(wire.Phases) > 32 || len(wire.PhaseEdges) > 128 {
		return nil
	}
	for _, step := range wire.Steps {
		if strings.TrimSpace(step.ID) == "" || len(step.ID) > 64 ||
			(step.Kind != "ask" && step.Kind != "world-read") ||
			strings.TrimSpace(step.Label) == "" || len(step.Label) > 128 ||
			strings.TrimSpace(step.Lane) == "" || len(step.Lane) > 64 {
			return nil
		}
	}
	graph := &WorkflowCausalityGraph{
		Steps: wire.Steps, Lanes: wire.Lanes, Participants: wire.Participants,
		Handoffs: wire.Handoffs, Phases: wire.Phases, PhaseEdges: wire.PhaseEdges,
		Exits: wire.Exits, Sink: wire.Sink, Truncated: wire.Truncated,
	}
	return graph
}

// WorkflowGraphPhaseNames 返回图声明的阶段显示名（无名字时用 id）。
func (g *WorkflowCausalityGraph) WorkflowGraphPhaseNames() []string {
	if g == nil {
		return nil
	}
	names := make([]string, 0, len(g.Phases))
	for _, phase := range g.Phases {
		name := phase.Name
		if name == "" {
			name = phase.ID
		}
		names = append(names, name)
	}
	return names
}
