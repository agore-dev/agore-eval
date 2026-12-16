package core

type ExpectedToolCall struct {
	Tool string         `json:"tool" yaml:"tool"`
	Args map[string]any `json:"args,omitempty" yaml:"args,omitempty"`
}
type Trajectory struct { Steps []Step `json:"steps,omitempty"` }
type StepKind string

const (
	StepToolCall   StepKind = "tool.call"
	StepToolResult StepKind = "tool.result"
	StepMessage    StepKind = "agent.message"
)

type Step struct {
	Kind   StepKind       `json:"kind"`
	Turn   int            `json:"turn,omitempty"`
	Name   string         `json:"name,omitempty"`
	CallID string         `json:"call_id,omitempty"`
	Args   map[string]any `json:"args,omitempty"`
	Result map[string]any `json:"result,omitempty"`
	Status string         `json:"status,omitempty"`
	Seq    uint64         `json:"seq,omitempty"`
}
type ToolCall struct {
	ID      string         `json:"id,omitempty"`
	Name    string         `json:"name"`
	Args    map[string]any `json:"args,omitempty"`
	Result  map[string]any `json:"result,omitempty"`
	Status  string         `json:"status,omitempty"`
	Turn    int            `json:"turn,omitempty"`
	CallSeq uint64         `json:"call_seq,omitempty"`
}
