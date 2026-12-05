package core

// ExpectedToolCall is one tool call in a reference trajectory.
type ExpectedToolCall struct {
	Tool string         `json:"tool" yaml:"tool"`
	Args map[string]any `json:"args,omitempty" yaml:"args,omitempty"`
}

// Trajectory is the observable execution path of one result. It is derived
// from session records; it is not persisted as a second copy.
type Trajectory struct {
	Steps []Step `json:"steps,omitempty"`
}

// StepKind classifies one observable trajectory step.
type StepKind string

const (
	StepToolCall   StepKind = "tool.call"
	StepToolResult StepKind = "tool.result"
	StepMessage    StepKind = "agent.message"
)

// Step is one normalized event in a trajectory.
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

// ToolCall is a tool.call paired with its optional tool.result.
type ToolCall struct {
	ID      string         `json:"id,omitempty"`
	Name    string         `json:"name"`
	Args    map[string]any `json:"args,omitempty"`
	Result  map[string]any `json:"result,omitempty"`
	Status  string         `json:"status,omitempty"`
	Turn    int            `json:"turn,omitempty"`
	CallSeq uint64         `json:"call_seq,omitempty"`
}
